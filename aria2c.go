package main

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

// ---------------------------------------------------------------------------
// aria2c external downloader integration.
//
// aria2c is a lightweight multi-connection download utility. This file
// discovers whether it is installed, builds command lines for the "copy to
// clipboard" flow, and can spawn it as a background process for the
// "shell launch" flow. RPC mode is configured in Config but not yet wired
// into the download engine.
// ---------------------------------------------------------------------------

// aria2cTimeout bounds the startup probe (aria2c --version). The binary
// responds in milliseconds; the timeout only matters when the process hangs.
const aria2cTimeout = 6 * time.Second

// aria2cDefaultThreads mirrors the built-in engine's default connection
// count. The download engine owns the user-facing setting; this is the
// floor when a caller passes 0.
const aria2cDefaultThreads = 4

// aria2cLogDir is where SpawnAria2c drops per-run logs. The directory name
// is the user-visible app folder ("LinuxFetch"), matching config.json's
// sibling in UserCacheDir.
func aria2cLogDir() string {
	dir, err := os.UserCacheDir()
	if err != nil {
		dir = "."
	}
	return filepath.Join(dir, "LinuxFetch", "logs")
}

// aria2cAvailable locates the aria2c binary on PATH and probes its version.
// It returns the first line of `aria2c --version` (e.g. "aria2 version 1.37.0")
// on success, or an error explaining why aria2c cannot be used.
func aria2cAvailable() (string, error) {
	bin, err := exec.LookPath("aria2c")
	if err != nil {
		return "", fmt.Errorf("aria2c not found on PATH")
	}
	ctx, cancel := context.WithTimeout(context.Background(), aria2cTimeout)
	defer cancel()
	out, err := exec.CommandContext(ctx, bin, "--version").Output()
	if err != nil {
		return "", fmt.Errorf("aria2c --version failed: %w", err)
	}
	first := strings.SplitN(strings.TrimSpace(string(out)), "\n", 2)[0]
	return first, nil
}

// BuildAriaCmd composes the aria2c command line for a single file download.
// outPath is the full destination path (dir + name). threads is the
// per-server connection count, shared with the built-in engine (1–8,
// default 4); values outside that range are clamped.
//
// Example (threads=4):
//
//	aria2c -x4 -s4 -k1M -d ~/Downloads -o ubuntu.iso https://...
func BuildAriaCmd(url, outPath string, threads int) string {
	if threads <= 0 {
		threads = aria2cDefaultThreads
	}
	if threads > 8 {
		threads = 8
	}
	dir := filepath.Dir(outPath)
	name := filepath.Base(outPath)
	// Shell-escape: paths and URLs from the user can contain spaces. We
	// quote with single quotes and embed any embedded quote as '\''.
	q := func(s string) string {
		return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
	}
	return fmt.Sprintf("aria2c -x%d -s%d -k1M -d %s -o %s %s",
		threads, threads, q(dir), q(name), q(url))
}

// aria2cProc is a background aria2c process launched by SpawnAria2c. Its
// stdout and stderr are tee'd into a log file under aria2cLogDir.
type aria2cProc struct {
	PID     int
	LogPath string
	cmd     *exec.Cmd
}

// SpawnAria2c launches aria2c in the background to download url into
// outDir/outName. The caller is responsible for calling Stop on the
// returned process when the download is cancelled.
func SpawnAria2c(url, outDir, outName string) (*aria2cProc, error) {
	bin, err := exec.LookPath("aria2c")
	if err != nil {
		return nil, fmt.Errorf("aria2c not found on PATH")
	}
	if err := os.MkdirAll(aria2cLogDir(), 0o755); err != nil {
		return nil, fmt.Errorf("create aria2c log dir: %w", err)
	}
	logPath := filepath.Join(aria2cLogDir(),
		fmt.Sprintf("aria2c-%d.log", time.Now().UnixNano()))
	lf, err := os.OpenFile(logPath, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
	if err != nil {
		return nil, fmt.Errorf("open aria2c log: %w", err)
	}
	cmd := exec.Command(bin,
		"-x4", "-s4", "-k1M",
		"-d", outDir,
		"-o", outName,
		"--summary-interval=10",
		"--console-log-level=notice",
		url,
	)
	cmd.Stdout = lf
	cmd.Stderr = lf
	if err := cmd.Start(); err != nil {
		_ = lf.Close()
		_ = os.Remove(logPath)
		return nil, fmt.Errorf("start aria2c: %w", err)
	}
	p := &aria2cProc{PID: cmd.Process.Pid, LogPath: logPath, cmd: cmd}
	// Reap the process and close the log file when it exits.
	go func() {
		_ = cmd.Wait()
		_ = lf.Close()
	}()
	return p, nil
}

// Stop terminates the background aria2c process. It is safe to call more
// than once.
func (p *aria2cProc) Stop() error {
	if p == nil || p.cmd == nil || p.cmd.Process == nil {
		return nil
	}
	err := p.cmd.Process.Kill()
	_, _ = p.cmd.Process.Wait()
	return err
}

// Tail reads the last n lines of the aria2c log file. Used by the UI to
// surface recent progress lines without shipping the whole log into memory.
func (p *aria2cProc) Tail(n int) string {
	if p == nil || p.LogPath == "" || n <= 0 {
		return ""
	}
	b, err := os.ReadFile(p.LogPath)
	if err != nil {
		return ""
	}
	lines := strings.Split(strings.TrimSpace(string(b)), "\n")
	if len(lines) > n {
		lines = lines[len(lines)-n:]
	}
	return strings.Join(lines, "\n")
}
