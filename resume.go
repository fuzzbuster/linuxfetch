package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"time"
)

// resumeMeta is the sidecar JSON stored next to a .part file. It records
// enough to resume a download after the app restarts. The .part itself lives
// in the per-user cache dir (not the user's save dir) so a crash never leaves
// a stray partial file cluttering the Downloads folder.
type resumeMeta struct {
	URL           string    `json:"url"`
	Total         int64     `json:"total"`
	Done          int64     `json:"done"`
	SHA256        string    `json:"sha256"`
	DistroID      string    `json:"distroID"`
	Filename      string    `json:"filename"`
	StartedAt     time.Time `json:"startedAt"`
	LastHeartbeat time.Time `json:"lastHeartbeat"`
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
	p := metaPath(m.DistroID, m.Filename)
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		return err
	}
	b, err := json.MarshalIndent(m, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(p, b, 0o644)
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

// scanResumables walks the cache root and returns every sidecar that still
// has a matching .part file. Sidecars marked Kept (user chose to keep a
// stale entry) are skipped, as are orphan sidecars with no .part next to
// them. A missing cache root yields an empty list, not an error.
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
			if _, err := os.Stat(part); err != nil {
				continue // orphan sidecar
			}
			out = append(out, resumeEntry{Meta: *m, PartPath: part, MetaPath: p})
		}
	}
	return out, nil
}

// clearCache removes the entire cache root, returning the bytes freed and the
// number of sidecar (.json) entries deleted.
func clearCache() (int64, int, error) {
	root, err := cacheDir()
	if err != nil {
		return 0, 0, err
	}
	var bytes int64
	count := 0
	_ = filepath.Walk(root, func(path string, info os.FileInfo, err error) error {
		if err != nil || info.IsDir() {
			return nil
		}
		bytes += info.Size()
		if filepath.Ext(path) == ".json" {
			count++
		}
		return nil
	})
	err = os.RemoveAll(root)
	return bytes, count, err
}

// cacheSize returns the total bytes under the cache root (0 when absent).
func cacheSize() (int64, error) {
	root, err := cacheDir()
	if err != nil {
		return 0, err
	}
	var bytes int64
	_ = filepath.Walk(root, func(path string, info os.FileInfo, err error) error {
		if err != nil || info.IsDir() {
			return nil
		}
		bytes += info.Size()
		return nil
	})
	return bytes, nil
}
