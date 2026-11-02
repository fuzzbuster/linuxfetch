package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
	"time"
)

// resumeMeta is the sidecar JSON stored next to a .part file. It records
// enough to resume a download after the app restarts. The .part itself lives
// in the per-user cache dir (not the user's save dir) so a crash never leaves
// a stray partial file cluttering the Downloads folder.
type resumeMeta struct {
	Version       int               `json:"version,omitempty"`
	CacheID       string            `json:"cacheID,omitempty"`
	Destination   string            `json:"destination,omitempty"`
	Segments      []downloadSegment `json:"segments,omitempty"`
	Staging       string            `json:"staging,omitempty"`
	URL           string            `json:"url"`
	Total         int64             `json:"total"`
	Done          int64             `json:"done"`
	SHA256        string            `json:"sha256"`
	DistroID      string            `json:"distroID"`
	Filename      string            `json:"filename"`
	StartedAt     time.Time         `json:"startedAt"`
	LastHeartbeat time.Time         `json:"lastHeartbeat"`
	// Kept marks an entry whose source URL changed and the user chose to keep
	// the stale partial on disk (rather than discard it). scanResumables
	// skips these so they never re-prompt or auto-attach; the settings page's
	// "clear cache" button is the way to remove them.
	Kept bool `json:"kept,omitempty"`
}

// resumeEntry is one resumable download discovered on disk.
type resumeEntry struct {
	Meta     resumeMeta
	PartPath string // <cacheRoot>/<distro>/<filename>.part
	MetaPath string // <cacheRoot>/<distro>/<filename>.json
	Problem  string // i18n key when the payload cannot be resumed safely
}

// cacheDirOverride redirects the cache root (tests set it to t.TempDir()).
var cacheDirOverride string

// cacheDir returns the per-user cache root for partial downloads:
// ~/Library/Caches/LinuxFetch on macOS, ~/.cache/LinuxFetch on Linux,
// %LOCALAPPDATA%\LinuxFetch on Windows.
func cacheDir() (string, error) {
	if cacheDirOverride != "" {
		return cacheDirOverride, nil
	}
	dir, err := os.UserCacheDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "LinuxFetch"), nil
}

func partPath(distroID, filename string) string {
	root, _ := cacheDir()
	return filepath.Join(root, distroID, filename+".part")
}

func metaPath(distroID, filename string) string {
	root, _ := cacheDir()
	return filepath.Join(root, distroID, filename+".json")
}

func saveMeta(m *resumeMeta) error {
	name := m.Filename
	if m.CacheID != "" {
		name = m.CacheID
	}
	return writeMeta(metaPath(m.DistroID, name), m)
}

func writeMeta(p string, m *resumeMeta) error {
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		return err
	}
	b, err := json.MarshalIndent(m, "", "  ")
	if err != nil {
		return err
	}
	f, err := os.CreateTemp(filepath.Dir(p), ".checkpoint-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	if _, err = f.Write(b); err == nil {
		err = f.Sync()
	}
	closeErr := f.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	return os.Rename(f.Name(), p)
}

func loadMeta(p string) (*resumeMeta, error) {
	b, err := os.ReadFile(p)
	if err != nil {
		return nil, err
	}
	m := &resumeMeta{}
	if err := json.Unmarshal(b, m); err != nil {
		return nil, err
	}
	return m, nil
}

// scanResumables discovers both single-file and segmented payloads. Progress
// comes from disk; a heartbeat's byte count is never a resume offset.
func scanResumables() ([]resumeEntry, error) {
	root, err := cacheDir()
	if err != nil {
		return nil, err
	}
	out := []resumeEntry{}
	distDirs, err := os.ReadDir(root)
	if err != nil {
		if os.IsNotExist(err) {
			return out, nil
		}
		return out, err
	}
	for _, dd := range distDirs {
		if !dd.IsDir() {
			continue
		}
		files, err := os.ReadDir(filepath.Join(root, dd.Name()))
		if err != nil {
			continue
		}
		for _, f := range files {
			if f.IsDir() || filepath.Ext(f.Name()) != ".json" {
				continue
			}
			p := filepath.Join(root, dd.Name(), f.Name())
			m, err := loadMeta(p)
			if err != nil || m.Kept {
				continue
			}
			part := p[:len(p)-len(".json")] + ".part"
			store := storageFromEntry(resumeEntry{Meta: *m, PartPath: part, MetaPath: p})
			if !store.hasPayload() {
				continue // orphan sidecar
			}
			done, err := store.progress()
			problem := ""
			if err != nil {
				problem = "dl.cacheUnsafe"
			} else {
				m.Done = done
			}
			out = append(out, resumeEntry{Meta: *m, PartPath: part, MetaPath: p, Problem: problem})
		}
	}
	sort.SliceStable(out, func(i, j int) bool {
		return out[i].Meta.LastHeartbeat.After(out[j].Meta.LastHeartbeat)
	})
	return out, nil
}

// clearCache removes the entire cache root, returning the bytes freed and the
// number of sidecar (.json) entries deleted.
func clearCache() (int64, int, error) {
	root, err := cacheDir()
	if err != nil {
		return 0, 0, err
	}
	bytes, count, err := cacheStats()
	if err != nil {
		return 0, 0, err
	}
	err = filepath.Walk(root, func(path string, info os.FileInfo, err error) error {
		if os.IsNotExist(err) {
			return nil
		}
		if err != nil {
			return err
		}
		if !info.IsDir() && filepath.Ext(path) == ".json" {
			if m, err := loadMeta(path); err == nil {
				s := storageFromEntry(resumeEntry{Meta: *m, MetaPath: path})
				return s.removeStaging()
			}
		}
		return nil
	})
	if err != nil {
		return 0, 0, err
	}
	err = os.RemoveAll(root)
	return bytes, count, err
}

// cacheSize returns the total bytes under the cache root (0 when absent).
func cacheSize() (int64, error) {
	bytes, _, err := cacheStats()
	return bytes, err
}

// cacheStats includes retained records, legacy chunks, and tracked staging
// files, even when they are not eligible for automatic resumption.
func cacheStats() (int64, int, error) {
	root, err := cacheDir()
	if err != nil {
		return 0, 0, err
	}
	var bytes int64
	count := 0
	err = filepath.Walk(root, func(path string, info os.FileInfo, err error) error {
		if os.IsNotExist(err) {
			return nil
		}
		if err != nil {
			return err
		}
		if info.IsDir() {
			return nil
		}
		bytes += info.Size()
		if filepath.Ext(path) == ".json" {
			count++
			if m, err := loadMeta(path); err == nil {
				s := storageFromEntry(resumeEntry{Meta: *m, MetaPath: path})
				if s.validStaging() {
					if st, err := os.Stat(m.Staging); err == nil {
						bytes += st.Size()
					}
				}
			}
		}
		return nil
	})
	return bytes, count, err
}
