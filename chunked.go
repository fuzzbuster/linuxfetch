package main

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"os"
	"sync"
)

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

func (d *Download) chunkPath(i int) string { return d.storage.chunkPath(i) }

// runChunked uses the recorded intervals with the current connection limit.
func (d *Download) runChunked(ctx context.Context, client *http.Client) {
	segs := d.storage.meta.Segments
	workers := max(1, min(d.threads, len(segs)))
	jobs := make(chan int, len(segs))
	for i := range segs {
		jobs <- i
	}
	close(jobs)
	var wg sync.WaitGroup
	errs := make(chan error, len(segs))
	for range workers {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := range jobs {
				if ctx.Err() != nil {
					return
				}
				if err := d.transferSegment(ctx, client, i, segs[i]); err != nil {
					errs <- err
				}
			}
		}()
	}
	wg.Wait()
	close(errs)
	if ctx.Err() != nil {
		return
	}
	for err := range errs {
		d.fail("dl.err.requestFailed", err.Error())
		return
	}
	d.finalizeContext(ctx)
}

// validateRange rejects shifted or truncated responses before appending bytes.
func validateRange(resp *http.Response, start, end, total int64) error {
	var gotStart, gotEnd, gotTotal int64
	n, err := fmt.Sscanf(resp.Header.Get("Content-Range"), "bytes %d-%d/%d", &gotStart, &gotEnd, &gotTotal)
	if resp.StatusCode != http.StatusPartialContent || err != nil || n != 3 ||
		gotStart != start || gotEnd != end || gotTotal != total {
		return fmt.Errorf("unexpected range response: %s (%s)", resp.Status, resp.Header.Get("Content-Range"))
	}
	if resp.ContentLength >= 0 && resp.ContentLength != end-start+1 {
		return fmt.Errorf("unexpected range length %d", resp.ContentLength)
	}
	return nil
}

func (d *Download) transferSegment(ctx context.Context, client *http.Client, i int, seg downloadSegment) error {
	path := d.chunkPath(i)
	size, err := payloadSize(path)
	if err != nil {
		return err
	}
	offset := seg.Start + size
	if offset == seg.End+1 {
		return nil
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, d.URL, nil)
	if err != nil {
		return err
	}
	req.Header.Set("User-Agent", "LinuxFetch/1.0")
	req.Header.Set("Range", fmt.Sprintf("bytes=%d-%d", offset, seg.End))
	req.Header.Set("Accept-Encoding", "identity")
	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	d.mu.Lock()
	total := d.Total
	d.mu.Unlock()
	if err := validateRange(resp, offset, seg.End, total); err != nil {
		return err
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		return err
	}
	defer f.Close()
	remaining := seg.End - offset + 1
	if err := d.copyTransfer(ctx, f, io.LimitReader(resp.Body, remaining)); err != nil {
		return err
	}
	st, err := f.Stat()
	if err != nil {
		return err
	}
	if st.Size() != seg.End-seg.Start+1 {
		return io.ErrUnexpectedEOF
	}
	var extra [1]byte
	if n, err := resp.Body.Read(extra[:]); n != 0 || err != io.EOF {
		return fmt.Errorf("range response exceeds its boundary")
	}
	return f.Close()
}

func (d *Download) copyTransfer(ctx context.Context, out io.Writer, in io.Reader) error {
	buf := make([]byte, 256<<10)
	for {
		if err := ctx.Err(); err != nil {
			return err
		}
		n, rerr := in.Read(buf)
		if n > 0 {
			written, err := out.Write(buf[:n])
			if progressErr := d.advance(int64(written)); err == nil {
				err = progressErr
			}
			if err != nil {
				return err
			}
			if written != n {
				return io.ErrShortWrite
			}
		}
		if rerr == io.EOF {
			return nil
		}
		if rerr != nil {
			return rerr
		}
	}
}
