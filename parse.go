package main

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"
)

var httpClient = &http.Client{Timeout: 40 * time.Second}

// userAgent is the single UA for listing fetches, size probes and
// downloads. A browser-like UA makes USTC answer a JS verification page
// instead of the directory/file; a plain "LinuxFetch/1.0" agent is served
// normally by every configured source (verified 2026-10-31 on the cloud
// host for official sources, Aliyun, Huawei, Tencent, Volces and USTC).
const userAgent = "LinuxFetch/1.0"

// httpGet fetches a page (following redirects).
func httpGet(ctx context.Context, url string) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", userAgent)
	req.Header.Set("Accept", "text/html,application/xhtml+xml,application/json,*/*;q=0.8")
	resp, err := httpClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("%s returned %s", url, resp.Status)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, 32<<20))
	if err != nil {
		return nil, err
	}
	return body, nil
}

var hrefRe = regexp.MustCompile(`(?i)href=["']([^"']+)["']`)

// Fixed-layout parsing: source pages are only trusted when they look like
// plain directory listings. Redesigned landing pages and JS shells fail the
// shape test and yield an empty list, so the caller falls back to reference
// versions / stable file names instead of misparsing unrelated links.
var (
	indexOfRe = regexp.MustCompile(`(?i)index of`)
	// parentLinkRe matches the "../" parent link. USTC serves it without
	// the trailing slash (href=".."), so the slash is optional.
	parentLinkRe = regexp.MustCompile(`(?i)href=["'][.]{2}/?["']`)
	// listingNoiseRe matches directory names that routinely appear in
	// non-list contexts (asset pipelines, site scaffolding); they never
	// count toward the "directory listing" shape test.
	listingNoiseRe = regexp.MustCompile(`(?i)^(assets?|static|css|js|fonts?|img|images|media|lib|vendor|include|icons?|cdicons?|project|\.well-known)/?$`)
)

// artifactFileRe matches relative links to release artifacts (ISOs and
// similar), which only appear on genuine listing pages.
var artifactFileRe = regexp.MustCompile(`(?i)\.(iso|tar|tar\.gz|tar\.xz|img|qcow2|zsync|sha256|sha256sums?)$`)

// isDirListing reports whether body looks like a plain directory listing:
// an "Index of" title, a "../" parent link, at least three relative
// directory links, or a link to a release artifact. Landing pages and JS
// shells fail all four checks. In-site absolute paths are not counted as
// directory-listing evidence: landing-page navigation uses them too.
func isDirListing(body []byte) bool {
	s := string(body)
	if indexOfRe.MatchString(s) || parentLinkRe.MatchString(s) {
		return true
	}
	dirCount := 0
	for _, h := range hrefsRaw(body) {
		if artifactFileRe.MatchString(h) {
			return true
		}
		if strings.HasPrefix(h, "/") {
			continue
		}
		if strings.HasSuffix(h, "/") && !listingNoiseRe.MatchString(h) {
			dirCount++
			if dirCount >= 3 {
				return true
			}
		}
	}
	return false
}

// listingLinks returns the href links of body when it is a directory
// listing, otherwise nil. Parse an empty result as "no items available".
// Aliyun's portal page keeps a "../" parent link, so it would pass
// isDirListing and then yield nothing (its version links lack the trailing
// slash dirs() requires); portalLinks therefore wins whenever it matches.
func listingLinks(body []byte) []string {
	if p := portalLinks(body); p != nil {
		return p
	}
	if !isDirListing(body) {
		return nil
	}
	return hrefs(body)
}

// aliyunPortalRe matches the Aliyun mirror portal page that replaced the
// plain listing on paths like /ubuntu-releases/ (title
// "ubuntu-releases安装包下载-开源镜像站-阿里云"). The portal still lists
// version directories as bare relative links ("14.04", "24.04.5") without a
// trailing slash; treat at least three such links as a directory listing so
// versionDirs keeps enumerating releases after the site layout change.
// Regression shape test: TestAliyunPortalListing.
var aliyunPortalRe = regexp.MustCompile(`(?i)安装包下载-开源镜像站-阿里云`)

func portalLinks(body []byte) []string {
	if !aliyunPortalRe.Match(body) {
		return nil
	}
	var versions []string
	for _, h := range hrefsRaw(body) {
		base := strings.TrimSuffix(h, "/")
		if versionDirRe.MatchString(base) {
			versions = append(versions, base+"/")
		}
	}
	if len(versions) < 3 {
		return nil
	}
	return versions
}

// hrefsRaw extracts every href attribute of a page without the
// relative-vs-absolute normalization; isDirListing uses it to judge the
// page shape.
func hrefsRaw(body []byte) []string {
	var out []string
	for _, m := range hrefRe.FindAllSubmatch(body, -1) {
		h := string(m[1])
		h = strings.TrimPrefix(h, "./")
		if strings.HasPrefix(h, "?") || h == "" || h == ".." || strings.HasPrefix(h, "../") || strings.HasPrefix(h, "//") || strings.HasPrefix(h, "http") {
			continue
		}
		out = append(out, h)
	}
	return out
}

// hrefs cleans the href attributes of a directory listing for name
// extraction. In-site absolute paths (e.g. "/linuxmint-cd/stable/19.3/" on
// USTC) are reduced to their last path segment, preserving the trailing
// slash that marks a directory, so downstream dir/file matchers see the
// same names as with relative links; cross-site URLs stay excluded.
func hrefs(body []byte) []string {
	var out []string
	for _, h := range hrefsRaw(body) {
		if strings.HasPrefix(h, "/") {
			isDir := strings.HasSuffix(h, "/")
			h = strings.TrimSuffix(h, "/")
			if len(h) <= 1 {
				continue
			}
			h = h[1:]
			if i := strings.LastIndex(h, "/"); i >= 0 {
				h = h[i+1:]
			}
			if h == "" {
				continue
			}
			if isDir {
				h += "/"
			}
		}
		out = append(out, h)
	}
	return out
}

func dirs(hs []string) []string {
	var out []string
	for _, h := range hs {
		if strings.HasSuffix(h, "/") {
			out = append(out, strings.TrimSuffix(h, "/"))
		}
	}
	return out
}

func files(hs []string) []string {
	var out []string
	for _, h := range hs {
		if !strings.HasSuffix(h, "/") {
			out = append(out, h)
		}
	}
	return out
}

func unique(s []string) []string {
	seen := make(map[string]bool, len(s))
	var out []string
	for _, v := range s {
		if !seen[v] {
			seen[v] = true
			out = append(out, v)
		}
	}
	return out
}

var checksumLineRe = regexp.MustCompile(`(?m)^\s*([0-9a-fA-F]{32,128})\s+(\*?)([^\s]+)\s*$`)

// parseChecksums parses "<hash> [*]<filename>" lines (Ubuntu/Debian/Kali/
// CentOS style) into a filename -> lowercase hash map.
func parseChecksums(body []byte) map[string]string {
	m := make(map[string]string)
	for _, match := range checksumLineRe.FindAllSubmatch(body, -1) {
		m[string(match[3])] = strings.ToLower(string(match[1]))
	}
	return m
}

// parseParenChecksums parses "SHA256 (<filename>) = <hash>" lines used by
// Rocky Linux and AlmaLinux CHECKSUM files.
var parenChecksumRe = regexp.MustCompile(`(?mi)^\s*SHA256\s*\(\s*([^)]+)\)\s*=\s*([0-9a-fA-F]{64})\s*$`)

func parseParenChecksums(body []byte) map[string]string {
	m := make(map[string]string)
	for _, match := range parenChecksumRe.FindAllSubmatch(body, -1) {
		m[strings.TrimSpace(string(match[1]))] = strings.ToLower(string(match[2]))
	}
	return m
}

// versionLess compares version strings naturally: numeric segments compare
// numerically, everything else lexically. "22.10" sorts above "22.3".
func versionLess(a, b string) bool {
	ta, tb := tokenizeVersion(a), tokenizeVersion(b)
	for i := 0; i < len(ta) && i < len(tb); i++ {
		if c := cmpToken(ta[i], tb[i]); c != 0 {
			return c < 0
		}
	}
	return len(ta) < len(tb)
}

func cmpToken(a, b any) int {
	ai, aok := a.(int64)
	bi, bok := b.(int64)
	switch {
	case aok && bok:
		if ai < bi {
			return -1
		}
		if ai > bi {
			return 1
		}
		return 0
	case aok:
		return -1 // numbers sort before words
	case bok:
		return 1
	default:
		as, bs := a.(string), b.(string)
		if as < bs {
			return -1
		}
		if as > bs {
			return 1
		}
		return 0
	}
}

func tokenizeVersion(s string) []any {
	var toks []any
	var num strings.Builder
	flush := func() {
		if num.Len() > 0 {
			if n, err := strconv.ParseInt(num.String(), 10, 64); err == nil {
				toks = append(toks, n)
			} else {
				toks = append(toks, num.String())
			}
			num.Reset()
		}
	}
	for _, r := range s {
		if r >= '0' && r <= '9' {
			num.WriteRune(r)
			continue
		}
		flush()
		toks = append(toks, strings.ToLower(string(r)))
	}
	flush()
	return toks
}

// sortVersionsDesc sorts version strings newest first.
func sortVersionsDesc(list []string) {
	for i := 1; i < len(list); i++ {
		for j := i; j > 0 && versionLess(list[j-1], list[j]); j-- {
			list[j-1], list[j] = list[j], list[j-1]
		}
	}
}

// matchVersion filters directory names that look like versions.
var versionDirRe = regexp.MustCompile(`^\d+\.\d+(\.\d+)*$`)

func versionDirs(hs []string) []string {
	var out []string
	for _, h := range dirs(hs) {
		if versionDirRe.MatchString(h) {
			out = append(out, h)
		}
	}
	return out
}

// humanSize renders bytes in a compact human form.
func humanSize(n int64) string {
	if n < 0 {
		return "—"
	}
	f := float64(n)
	switch {
	case f >= 1<<30:
		return fmt.Sprintf("%.2f GiB", f/(1<<30))
	case f >= 1<<20:
		return fmt.Sprintf("%.1f MiB", f/(1<<20))
	case f >= 1<<10:
		return fmt.Sprintf("%.1f KiB", f/(1<<10))
	}
	return fmt.Sprintf("%d B", n)
}

func humanSpeed(bps float64) string {
	if bps <= 0 {
		return "—"
	}
	return humanSize(int64(bps)) + "/s"
}

func humanETA(seconds float64) string {
	if seconds <= 0 || seconds > 1e12 {
		return "—"
	}
	d := time.Duration(seconds * float64(time.Second))
	d = d.Round(time.Second)
	if d < time.Minute {
		return Tf("eta.secs", int(d.Seconds()))
	}
	if d < time.Hour {
		return Tf("eta.minutes", int(d.Minutes()), int(d.Seconds())%60)
	}
	return Tf("eta.hours", int(d.Hours()), int(d.Minutes())%60)
}

// humanAgo renders how long ago a timestamp was, in localized units ("just
// now", "5 minutes ago", "3 hours ago", "2 days ago").
func humanAgo(then time.Time) string {
	if then.IsZero() {
		return T("ago.justNow")
	}
	d := time.Since(then)
	switch {
	case d < time.Minute:
		return T("ago.justNow")
	case d < time.Hour:
		return Tf("ago.minutes", int(d.Minutes()))
	case d < 24*time.Hour:
		return Tf("ago.hours", int(d.Hours()))
	}
	return Tf("ago.days", int(d.Hours()/24))
}
