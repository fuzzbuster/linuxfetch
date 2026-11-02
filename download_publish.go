package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"os"
	"path/filepath"
)

// copyWithContext keeps both large-file assembly and verification cancellable.
func copyWithContext(ctx context.Context, out io.Writer, in io.Reader) (int64, error) {
	buf := make([]byte, 256<<10)
	var total int64
	for {
		if err := ctx.Err(); err != nil {
			return total, err
		}
		n, err := in.Read(buf)
		if n > 0 {
			written, werr := out.Write(buf[:n])
			total += int64(written)
			if werr != nil {
				return total, werr
			}
			if written != n {
				return total, io.ErrShortWrite
			}
		}
		if err == io.EOF {
			return total, nil
		}
		if err != nil {
			return total, err
		}
	}
}

// stage assembles on the destination volume. Sources survive every failure;
// the existing target is touched only after assembly and verification succeed.
func (s *downloadStorage) stage(ctx context.Context) (string, error) {
	done, err := s.progress()
	if err != nil {
		return "", err
	}
	if s.meta.Total > 0 && done != s.meta.Total {
		return "", errors.New("cache is incomplete")
	}
	if err := s.removeStaging(); err != nil {
		return "", err
	}
	if err := ctx.Err(); err != nil {
		return "", err
	}
	f, err := os.CreateTemp(filepath.Dir(s.meta.Destination), ".linuxfetch-"+filepath.Base(s.metaFile)+"-")
	if err != nil {
		return "", err
	}
	path := f.Name()
	s.meta.Staging = path
	defer func() {
		f.Close()
		if err != nil {
			os.Remove(path)
		}
	}()
	if err = s.save(); err != nil {
		return "", err
	}
	paths := []string{s.part}
	if len(s.meta.Segments) > 0 {
		paths = nil
		for i := range s.meta.Segments {
			paths = append(paths, s.chunkPath(i))
		}
	}
	for _, p := range paths {
		in, openErr := os.Open(p)
		if openErr != nil {
			err = openErr
			return "", err
		}
		_, err = copyWithContext(ctx, f, in)
		closeErr := in.Close()
		if err == nil {
			err = closeErr
		}
		if err != nil {
			return "", err
		}
	}
	if err = f.Chmod(0o644); err == nil {
		err = f.Sync()
	}
	if closeErr := f.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return "", err
	}
	return path, nil
}

func (d *Download) finalize() { d.finalizeContext(context.Background()) }

func (d *Download) finalizeContext(ctx context.Context) {
	d.mu.Lock()
	if ctx.Err() != nil || d.status == DLPaused || d.status == DLCancelled {
		d.mu.Unlock()
		return
	}
	d.status = DLVerifying
	d.storage.meta.Destination, d.storage.meta.Total = d.Dest, d.Total
	d.mu.Unlock()
	d.svc.Invalidate()
	path, err := d.storage.stage(ctx)
	if err != nil {
		d.fail("dl.err.write", err.Error())
		return
	}
	defer os.Remove(path)
	var verified *bool
	if d.SHA != "" {
		ok, err := verifySHA256Context(ctx, path, d.SHA)
		if err != nil {
			d.fail("dl.err.verify", err.Error())
			return
		}
		verified = &ok
		if !ok {
			// Only proven corrupt cache data is discarded. The previous ISO
			// has not been replaced and remains intact.
			if err := d.storage.discard(); err != nil {
				d.fail("dl.err.cache", err.Error())
				return
			}
			d.mu.Lock()
			d.Done, d.Total = 0, 0
			d.storage.meta.Done, d.storage.meta.Total = 0, 0
			d.storage.meta.Segments = nil
			d.verified = verified
			d.mu.Unlock()
			d.fail("dl.err.checksum")
			return
		}
	}
	// Serialize the publication decision with Pause/Cancel. A successful
	// rename replaces the target without first deleting the previous file.
	d.mu.Lock()
	if ctx.Err() != nil || d.status != DLVerifying {
		d.mu.Unlock()
		return
	}
	err = os.Rename(path, d.Dest)
	if err == nil {
		d.verified = verified
		d.status = DLDone
	}
	d.mu.Unlock()
	if err != nil {
		d.fail("dl.err.rename", err.Error())
		return
	}
	if err := d.storage.discard(); err != nil {
		d.fail("dl.err.cache", err.Error())
		return
	}
	d.svc.Invalidate()
}

func verifySHA256(path, want string) (bool, error) {
	return verifySHA256Context(context.Background(), path, want)
}

func verifySHA256Context(ctx context.Context, path, want string) (bool, error) {
	f, err := os.Open(path)
	if err != nil {
		return false, err
	}
	defer f.Close()
	h := sha256.New()
	if _, err := copyWithContext(ctx, h, f); err != nil {
		return false, err
	}
	return hex.EncodeToString(h.Sum(nil)) == want, nil
}
