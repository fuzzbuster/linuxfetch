package main

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"os"
	"time"
)

// runSingle transfers the file over a single HTTP connection, resuming from
// done when the server honors Range. It is the fallback when the server does
// not advertise range support, the file is too small to split, or the user
// configured one thread.
func (d *Download) runSingle(ctx context.Context, client *http.Client, done, total int64) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, d.URL, nil)
	if err != nil {
		if ctx.Err() != nil {
			return
		}
		d.fail("dl.err.request", err.Error())
		return
	}
	req.Header.Set("User-Agent", "LinuxFetch/1.0")
	req.Header.Set("Accept", "*/*")
	if done > 0 {
		req.Header.Set("Range", fmt.Sprintf("bytes=%d-", done))
	}

	resp, err := client.Do(req)
	if err != nil {
		if ctx.Err() != nil { // paused or cancelled
			return
		}
		d.fail("dl.err.requestFailed", err.Error())
		return
	}
	defer resp.Body.Close()

	switch {
	case resp.StatusCode == http.StatusOK:
		// Server ignored the Range header; restart from zero.
		d.mu.Lock()
		d.Done = 0
		done = 0
		d.mu.Unlock()
		os.Truncate(d.Part, 0)
		if total <= 0 {
			total = resp.ContentLength
			d.mu.Lock()
			d.Total = total
			d.mu.Unlock()
		}
	case resp.StatusCode == http.StatusPartialContent:
		// continuing from done
	default:
		if ctx.Err() != nil {
			return
		}
		d.fail("dl.err.server", resp.Status)
		return
	}

	fflag := os.O_CREATE | os.O_WRONLY
	if done == 0 {
		fflag |= os.O_TRUNC
	}
	f, err := os.OpenFile(d.Part, fflag, 0o644)
	if err != nil {
		if ctx.Err() != nil {
			return
		}
		d.fail("dl.err.write", err.Error())
		return
	}
	if _, err := f.Seek(done, io.SeekStart); err != nil {
		f.Close()
		if ctx.Err() != nil {
			return
		}
		d.fail("dl.err.locate", err.Error())
		return
	}

	buf := make([]byte, 256*1024)
	d.mu.Lock()
	d.lastT, d.lastDone = time.Now(), d.Done
	d.mu.Unlock()

	for {
		n, rerr := resp.Body.Read(buf)
		if n > 0 {
			if _, werr := f.Write(buf[:n]); werr != nil {
				f.Close()
				if ctx.Err() != nil {
					return
				}
				d.fail("dl.err.writeFail", werr.Error())
				return
			}
			d.advance(int64(n))
		}
		if rerr == io.EOF {
			break
		}
		if rerr != nil {
			f.Close()
			if ctx.Err() != nil {
				return // paused or cancelled; partial file stays
			}
			d.fail("dl.err.read", rerr.Error())
			return
		}
	}
	f.Close()

	// The transfer finished; if the user paused or cancelled in the last
	// moment, leave the state machine to that action instead of letting a
	// terminal state race it.
	if d.Status() != DLRunning {
		return
	}
	d.finalize()
}
