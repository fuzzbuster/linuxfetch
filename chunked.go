package main

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"os"
	"sync"
)

// ---------------------------------------------------------------------------
// Concurrent chunked download (N-way Range).
// ---------------------------------------------------------------------------

// serverSupportsRanges probes whether the server advertises byte-range
// support via a HEAD request. Used to decide between the chunked multi-
// connection path and the single-connection fallback.
func serverSupportsRanges(ctx context.Context, client *http.Client, url string) (bool, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodHead, url, nil)
	if err != nil {
		return false, err
	}
	req.Header.Set("User-Agent", "LinuxFetch/1.0")
	resp, err := client.Do(req)
	if err != nil {
		return false, err
	}
	defer resp.Body.Close()
	return resp.Header.Get("Accept-Ranges") == "bytes", nil
}

// chunkPath returns the partial-file path for segment i: <part>.i.
func (d *Download) chunkPath(i int) string {
	return fmt.Sprintf("%s.%d", d.Part, i)
}

// runChunked downloads total bytes using up to d.threads parallel Range
// connections, each writing its own .part.N file. Each segment resumes from
// its existing on-disk size, so a pause/cancel/restart continues from where
// the bytes landed rather than restarting the whole file.
func (d *Download) runChunked(ctx context.Context, client *http.Client, total int64) {
	n := d.threads
	// Keep each segment at least 1 MiB; shrink the fan-out for small files.
	for n > 1 && total/int64(n) < 1<<20 {
		n--
	}
	type seg struct{ start, end int64 }
	segs := make([]seg, n)
	base := total / int64(n)
	for i := 0; i < n; i++ {
		segs[i].start = int64(i) * base
		segs[i].end = segs[i].start + base - 1
	}
	segs[n-1].end = total - 1

	// Seed the progress bar from existing chunk bytes (resume after restart).
	var seed int64
	for i := range segs {
		if st, err := os.Stat(d.chunkPath(i)); err == nil {
			seed += st.Size()
		}
	}
	d.mu.Lock()
	d.Done = seed
	d.mu.Unlock()

	var wg sync.WaitGroup
	errs := make(chan error, n)
	for i := range segs {
		wg.Add(1)
		go func(i int, s seg) {
			defer wg.Done()
			partI := d.chunkPath(i)
			offset := s.start
			if st, err := os.Stat(partI); err == nil {
				offset = s.start + st.Size()
			}
			if offset > s.end {
				errs <- nil
				return // segment already complete
			}
			req, err := http.NewRequestWithContext(ctx, http.MethodGet, d.URL, nil)
			if err != nil {
				errs <- err
				return
			}
			req.Header.Set("User-Agent", "LinuxFetch/1.0")
			req.Header.Set("Range", fmt.Sprintf("bytes=%d-%d", offset, s.end))
			resp, err := client.Do(req)
			if err != nil {
				if ctx.Err() != nil {
					errs <- ctx.Err()
					return
				}
				errs <- err
				return
			}
			defer resp.Body.Close()
			if resp.StatusCode != http.StatusPartialContent {
				errs <- fmt.Errorf("unexpected status %s for range request", resp.Status)
				return
			}
			f, err := os.OpenFile(partI, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
			if err != nil {
				errs <- err
				return
			}
			defer f.Close()
			buf := make([]byte, 256*1024)
			for {
				rd, rerr := resp.Body.Read(buf)
				if rd > 0 {
					if _, werr := f.Write(buf[:rd]); werr != nil {
						if ctx.Err() != nil {
							errs <- ctx.Err()
							return
						}
						errs <- werr
						return
					}
					d.advance(int64(rd))
				}
				if rerr == io.EOF {
					break
				}
				if rerr != nil {
					if ctx.Err() != nil {
						errs <- ctx.Err()
						return
					}
					errs <- rerr
					return
				}
			}
			errs <- nil
		}(i, segs[i])
	}
	wg.Wait()
	close(errs)
	var firstErr error
	for e := range errs {
		if e != nil && firstErr == nil {
			firstErr = e
		}
	}
	if ctx.Err() != nil {
		return // paused/cancelled; chunks stay on disk for resume
	}
	if firstErr != nil {
		d.fail("dl.err.requestFailed", firstErr.Error())
		return
	}
	if err := d.mergeChunks(n); err != nil {
		d.fail("dl.err.write", err.Error())
		return
	}
	d.verifyFinal()
}

// mergeChunks concatenates the .part.N segments in order into d.Dest and
// removes the segment files. The destination is truncated first.
func (d *Download) mergeChunks(n int) error {
	os.Remove(d.Dest)
	out, err := os.OpenFile(d.Dest, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o644)
	if err != nil {
		return err
	}
	defer out.Close()
	buf := make([]byte, 256*1024)
	for i := 0; i < n; i++ {
		in, err := os.Open(d.chunkPath(i))
		if err != nil {
			return err
		}
		if _, err := io.CopyBuffer(out, in, buf); err != nil {
			in.Close()
			return err
		}
		in.Close()
		os.Remove(d.chunkPath(i))
	}
	return nil
}
