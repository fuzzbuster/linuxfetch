package main

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"os"
)

// runSingle resumes from the validated on-disk size. If a server ignores
// Range, the same payload is restarted with a truncating open.
func (d *Download) runSingle(ctx context.Context, client *http.Client, done, total int64) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, d.URL, nil)
	if err != nil {
		d.fail("dl.err.request", err.Error())
		return
	}
	req.Header.Set("User-Agent", "LinuxFetch/1.0")
	req.Header.Set("Accept", "*/*")
	req.Header.Set("Accept-Encoding", "identity")
	if done > 0 {
		req.Header.Set("Range", fmt.Sprintf("bytes=%d-", done))
	}
	resp, err := client.Do(req)
	if err != nil {
		d.fail("dl.err.requestFailed", err.Error())
		return
	}
	defer resp.Body.Close()
	switch resp.StatusCode {
	case http.StatusOK:
		done = 0
		if resp.ContentLength >= 0 {
			total = resp.ContentLength
		}
	case http.StatusPartialContent:
		if total <= 0 {
			var start, end int64
			if _, err := fmt.Sscanf(resp.Header.Get("Content-Range"), "bytes %d-%d/%d", &start, &end, &total); err != nil {
				d.fail("dl.err.read", err.Error())
				return
			}
		}
		if err := validateRange(resp, done, total-1, total); err != nil {
			d.fail("dl.err.read", err.Error())
			return
		}
	default:
		d.fail("dl.err.server", resp.Status)
		return
	}
	if ctx.Err() != nil {
		return
	}
	fflag := os.O_CREATE | os.O_WRONLY
	if done == 0 {
		fflag |= os.O_TRUNC
	}
	f, err := os.OpenFile(d.Part, fflag, 0o644)
	if err != nil {
		d.fail("dl.err.write", err.Error())
		return
	}
	defer f.Close()
	if _, err := f.Seek(done, io.SeekStart); err != nil {
		d.fail("dl.err.locate", err.Error())
		return
	}
	d.mu.Lock()
	d.Done, d.Total = done, total
	err = d.checkpointLocked()
	d.mu.Unlock()
	if err == nil {
		err = d.copyTransfer(ctx, f, resp.Body)
	}
	if err == nil {
		err = f.Close()
	}
	if err != nil {
		d.fail("dl.err.read", err.Error())
		return
	}
	d.mu.Lock()
	done = d.Done
	d.mu.Unlock()
	if total > 0 && done != total {
		d.fail("dl.err.read", io.ErrUnexpectedEOF.Error())
		return
	}
	if total <= 0 {
		d.mu.Lock()
		d.Total = done
		d.mu.Unlock()
	}
	d.finalizeContext(ctx)
}
