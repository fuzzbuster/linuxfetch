package main

import (
	"context"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"
)

// probeClient is used for lightweight size probes. It keeps its own transport
// so pooled connections from listing fetches (which some mirrors reset) never
// poison size checks.
var probeClient = &http.Client{Timeout: 40 * time.Second}

// headSize resolves a file's size. HEAD is tried first; some mirrors (e.g.
// download.opensuse.org) reject HEAD and only answer range GETs, so the
// request falls back to a single-byte range GET and reads Content-Range.
func headSize(ctx context.Context, client *http.Client, url string) (int64, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodHead, url, nil)
	if err != nil {
		return -1, err
	}
	req.Header.Set("User-Agent", userAgent)
	resp, err := client.Do(req)
	if err == nil {
		defer resp.Body.Close()
		if (resp.StatusCode == http.StatusOK || resp.StatusCode == http.StatusPartialContent) && resp.ContentLength > 0 {
			return resp.ContentLength, nil
		}
	}
	// Fallback: one-byte range GET, size comes from Content-Range.
	greq, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return -1, err
	}
	greq.Header.Set("User-Agent", userAgent)
	greq.Header.Set("Range", "bytes=0-0")
	gresp, err := client.Do(greq)
	if err != nil {
		return -1, err
	}
	defer gresp.Body.Close()
	if cr := gresp.Header.Get("Content-Range"); cr != "" {
		// "bytes 0-0/TOTAL" or "bytes 0-0/*"
		if i := strings.LastIndex(cr, "/"); i >= 0 {
			if n, err := strconv.ParseInt(strings.TrimSpace(cr[i+1:]), 10, 64); err == nil && n > 0 {
				return n, nil
			}
		}
	}
	if gresp.StatusCode == http.StatusOK && gresp.ContentLength > 0 {
		return gresp.ContentLength, nil
	}
	return -1, fmt.Errorf("HEAD %s", respStatus(gresp))
}

func respStatus(r *http.Response) string {
	if r == nil {
		return T("dl.status.offline")
	}
	return r.Status
}
