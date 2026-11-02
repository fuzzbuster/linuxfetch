package main

import (
	"crypto/rand"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// downloadSegment is a fixed, inclusive byte interval. Connection limits may
// change between runs; the intervals associated with existing bytes may not.
type downloadSegment struct {
	Start int64 `json:"start"`
	End   int64 `json:"end"`
}

// downloadStorage owns one cache record and its payload. Calls are serialized
// by Download, except for workers writing separate segment files.
type downloadStorage struct {
	meta     resumeMeta
	part     string
	metaFile string
}

func newDownloadStorage(distroID, name, url, sha, dest string, total int64) *downloadStorage {
	id := rand.Text()
	now := time.Now()
	return &downloadStorage{
		meta: resumeMeta{
			Version: 1, CacheID: id, DistroID: distroID, Filename: name,
			URL: url, SHA256: sha, Destination: dest, Total: total,
			StartedAt: now, LastHeartbeat: now,
		},
		part: partPath(distroID, id), metaFile: metaPath(distroID, id),
	}
}

func storageFromEntry(e resumeEntry) *downloadStorage {
	return &downloadStorage{meta: e.Meta, part: e.PartPath, metaFile: e.MetaPath}
}

func (s *downloadStorage) save() error {
	s.meta.LastHeartbeat = time.Now()
	return writeMeta(s.metaFile, &s.meta)
}

func (s *downloadStorage) chunkPath(i int) string {
	return fmt.Sprintf("%s.%d", s.part, i)
}

func (s *downloadStorage) payloadPaths() ([]string, error) {
	out := []string{s.part}
	files, err := os.ReadDir(filepath.Dir(s.part))
	if os.IsNotExist(err) {
		return out, nil
	}
	if err != nil {
		return nil, err
	}
	prefix := filepath.Base(s.part) + "."
	for _, f := range files {
		if !f.IsDir() && strings.HasPrefix(f.Name(), prefix) {
			if n, err := strconv.Atoi(strings.TrimPrefix(f.Name(), prefix)); err == nil && n >= 0 {
				out = append(out, filepath.Join(filepath.Dir(s.part), f.Name()))
			}
		}
	}
	return out, nil
}

func (s *downloadStorage) hasPayload() bool {
	paths, err := s.payloadPaths()
	if err != nil {
		return false
	}
	for _, p := range paths {
		if _, err := os.Stat(p); err == nil {
			return true
		}
	}
	return false
}

func payloadSize(path string) (int64, error) {
	st, err := os.Stat(path)
	if os.IsNotExist(err) {
		return 0, nil
	}
	if err != nil {
		return 0, err
	}
	if !st.Mode().IsRegular() {
		return 0, errors.New("cache payload is not a regular file")
	}
	return st.Size(), nil
}

func (s *downloadStorage) progress() (int64, error) {
	if s.meta.Version > 1 {
		return 0, errors.New("unsupported cache version")
	}
	paths, err := s.payloadPaths()
	if err != nil {
		return 0, err
	}
	if len(s.meta.Segments) == 0 {
		if len(paths) > 1 {
			return 0, errors.New("segment boundaries are unknown")
		}
		n, err := payloadSize(s.part)
		if err == nil && s.meta.Total > 0 && n > s.meta.Total {
			err = errors.New("partial file exceeds expected size")
		}
		return n, err
	}
	if s.meta.Version != 1 || s.meta.Total <= 0 {
		return 0, errors.New("invalid segmented cache")
	}
	allowed := map[string]bool{}
	for i := range s.meta.Segments {
		allowed[s.chunkPath(i)] = true
	}
	for _, p := range paths {
		if p == s.part {
			if n, err := payloadSize(p); err != nil || n != 0 {
				return 0, errors.New("single payload conflicts with segmented layout")
			}
		} else if !allowed[p] {
			return 0, errors.New("chunk is not part of the recorded layout")
		}
	}
	var done, next int64
	for i, seg := range s.meta.Segments {
		if seg.Start != next || seg.End < seg.Start || seg.End >= s.meta.Total {
			return 0, errors.New("invalid segment boundaries")
		}
		n, err := payloadSize(s.chunkPath(i))
		if err != nil {
			return 0, err
		}
		if n > seg.End-seg.Start+1 {
			return 0, errors.New("segment exceeds its boundary")
		}
		done += n
		next = seg.End + 1
	}
	if next != s.meta.Total {
		return 0, errors.New("segments do not cover the image")
	}
	return done, nil
}

func (s *downloadStorage) setSegments(total int64, threads int) {
	for threads > 1 && total/int64(threads) < 1<<20 {
		threads--
	}
	base := total / int64(threads)
	s.meta.Segments = make([]downloadSegment, threads)
	for i := range s.meta.Segments {
		s.meta.Segments[i] = downloadSegment{Start: int64(i) * base, End: int64(i+1)*base - 1}
	}
	s.meta.Segments[threads-1].End = total - 1
}

func removeIfPresent(path string) error {
	err := os.Remove(path)
	if os.IsNotExist(err) {
		return nil
	}
	return err
}

func (s *downloadStorage) keep() error {
	s.meta.Kept = true
	return s.save()
}

func (s *downloadStorage) discard() error {
	paths, err := s.payloadPaths()
	if err != nil {
		return err
	}
	for _, p := range paths {
		if err := removeIfPresent(p); err != nil {
			return err
		}
	}
	if err := s.removeStaging(); err != nil {
		return err
	}
	return removeIfPresent(s.metaFile)
}

func (s *downloadStorage) validStaging() bool {
	p := s.meta.Staging
	return p != "" && s.meta.Destination != "" &&
		filepath.Dir(p) == filepath.Dir(s.meta.Destination) &&
		strings.HasPrefix(filepath.Base(p), ".linuxfetch-"+filepath.Base(s.metaFile)+"-")
}

func (s *downloadStorage) removeStaging() error {
	if s.validStaging() {
		return removeIfPresent(s.meta.Staging)
	}
	return nil
}
