// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package main

import (
	"archive/tar"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sync"
	"time"
)

// pinnedGrypeVersion is the release this plugin build downloads when no grype is on PATH. Moving
// it means moving every checksum below in the same change.
const pinnedGrypeVersion = "0.124.0"

// scannerBuild is the release of McHarbor's own scanner builds the archives come from: the upstream source,
// built with a current Go and golang.org/x/net, because the official binaries carry known vulnerabilities.
const scannerBuild = "scanners-trivy0.77.0-grype0.124.0-xnet0.65.0"

// grypeArchives pins the SHA-256 of each release archive, from that release's SHA256SUMS, so a download that does not match is refused rather than run.
var grypeArchives = map[string]struct{ name, sha256 string }{
	"amd64": {"grype_" + pinnedGrypeVersion + "_linux_amd64.tar.gz", "70da1538d9a2af5e5dabe1167a5a9311ddc6d628c1b57ccc9bb76ea8c96778ce"},
	"arm64": {"grype_" + pinnedGrypeVersion + "_linux_arm64.tar.gz", "1cd2e2dd5052225fe013692f6b84ed56509fee16129870404355129dc30ee2c7"},
}

// grypeReleaseURL is a variable so tests can point it at a local server.
var grypeReleaseURL = "https://github.com/therealmcsparrow/McHarbor-Catalog/releases/download/" + scannerBuild + "/"

// maxArchiveBytes bounds a download; the real archives are about 30 MiB.
const maxArchiveBytes = 300 << 20

// binaryInstaller keeps a private grype in the plugin's own install directory. The host
// deletes that directory on uninstall, which is what removes the binary again.
type binaryInstaller struct {
	dir    string
	client *http.Client

	mu      sync.Mutex
	running bool
	stopped bool
	lastErr error
	log     func(msg string, args ...any)

	cancel context.CancelFunc
	done   chan struct{}
}

func newBinaryInstaller(dir string) *binaryInstaller {
	return &binaryInstaller{dir: dir, client: &http.Client{Timeout: 10 * time.Minute}}
}

// path is the binary to run: one on PATH first, as the container image ships it, then the
// plugin's own copy. Empty when there is neither.
func (b *binaryInstaller) path() string {
	if p, err := exec.LookPath("grype"); err == nil {
		return p
	}
	if b == nil || b.dir == "" {
		return ""
	}
	own := filepath.Join(b.dir, "grype")
	if info, err := os.Stat(own); err == nil && info.Mode().IsRegular() {
		return own
	}
	return ""
}

// status says why no binary is available yet, for the test step and the error a scan returns.
func (b *binaryInstaller) status() string {
	if b == nil {
		return "the grype binary is not on McHarbor's PATH"
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	switch {
	case b.running:
		return "grype " + pinnedGrypeVersion + " is being downloaded into the plugin folder; try again in a minute"
	case b.lastErr != nil:
		return "downloading grype " + pinnedGrypeVersion + " failed: " + b.lastErr.Error()
	}
	return "the grype binary is not on McHarbor's PATH and the plugin has not downloaded its own yet"
}

// start downloads the pinned release in the background unless a binary is already there.
// The goroutine ends when the download does or when stop cancels it. It reports whether a download runs.
func (b *binaryInstaller) start(log func(msg string, args ...any)) bool {
	if b.path() != "" {
		return false
	}
	if _, ok := grypeArchives[runtime.GOARCH]; !ok || runtime.GOOS != "linux" {
		b.setErr(fmt.Errorf("no pinned grype release for %s/%s", runtime.GOOS, runtime.GOARCH))
		return false
	}
	b.mu.Lock()
	if b.running || b.stopped {
		running := b.running
		b.mu.Unlock()
		return running
	}
	ctx, cancel := context.WithCancel(context.Background())
	b.running, b.lastErr, b.log, b.cancel, b.done = true, nil, log, cancel, make(chan struct{})
	done := b.done
	b.mu.Unlock()
	go func() { // goroutine lifecycle: ends with the download, or when stop cancels ctx
		defer close(done)
		err := b.install(ctx, runtime.GOARCH)
		b.mu.Lock()
		b.running, b.lastErr = false, err
		b.mu.Unlock()
		if err != nil && log != nil {
			log("scanner-grype: downloading grype failed", "version", pinnedGrypeVersion, "error", err)
		}
	}()
	return true
}

// missing says why there is no binary and, when the last download failed, starts the next one: nothing
// else would before a restart, and a scan or a Test is when somebody needs it.
func (b *binaryInstaller) missing() string {
	reason := b.status()
	if b == nil {
		return reason
	}
	b.mu.Lock()
	failed, log := b.lastErr != nil, b.log
	b.mu.Unlock()
	if failed && b.start(log) {
		reason += "; downloading it again now, try again in a minute"
	}
	return reason
}

// stop cancels a download in flight and waits for it to give up.
func (b *binaryInstaller) stop() {
	b.mu.Lock()
	b.stopped = true
	cancel, done := b.cancel, b.done
	b.mu.Unlock()
	if cancel != nil {
		cancel()
		<-done
	}
}

func (b *binaryInstaller) setErr(err error) {
	b.mu.Lock()
	b.lastErr = err
	b.mu.Unlock()
}

// install fetches the archive for arch, refuses it unless its SHA-256 matches the pin, and
// moves the extracted binary into place only once it is complete.
func (b *binaryInstaller) install(ctx context.Context, arch string) error {
	pin := grypeArchives[arch]
	if err := os.MkdirAll(b.dir, 0o755); err != nil {
		return fmt.Errorf("creating %s: %w", b.dir, err)
	}
	archive, err := os.CreateTemp(b.dir, ".download-*")
	if err != nil {
		return fmt.Errorf("creating download file: %w", err)
	}
	defer func() {
		_ = archive.Close()
		_ = os.Remove(archive.Name())
	}()

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, grypeReleaseURL+pin.name, nil)
	if err != nil {
		return err
	}
	resp, err := b.client.Do(req)
	if err != nil {
		return fmt.Errorf("fetching %s: %w", pin.name, err)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("fetching %s: HTTP %d", pin.name, resp.StatusCode)
	}
	sum := sha256.New()
	n, err := io.Copy(io.MultiWriter(archive, sum), io.LimitReader(resp.Body, maxArchiveBytes+1))
	if err != nil {
		return fmt.Errorf("downloading %s: %w", pin.name, err)
	}
	if n > maxArchiveBytes {
		return fmt.Errorf("%s is larger than %d bytes", pin.name, maxArchiveBytes)
	}
	if got := hex.EncodeToString(sum.Sum(nil)); got != pin.sha256 {
		return fmt.Errorf("%s checksum %s does not match the pinned %s", pin.name, got, pin.sha256)
	}
	if _, err := archive.Seek(0, io.SeekStart); err != nil {
		return err
	}
	return extractBinary(archive, "grype", b.dir)
}

// extractBinary copies the one regular file named name at the archive root into dir,
// through a temporary file so a half-written binary is never found on disk.
func extractBinary(r io.Reader, name, dir string) error {
	gz, err := gzip.NewReader(r)
	if err != nil {
		return fmt.Errorf("reading archive: %w", err)
	}
	defer func() { _ = gz.Close() }()
	tr := tar.NewReader(gz)
	for {
		hdr, err := tr.Next()
		if errors.Is(err, io.EOF) {
			return fmt.Errorf("the archive holds no %s binary", name)
		}
		if err != nil {
			return fmt.Errorf("reading archive: %w", err)
		}
		if hdr.Typeflag != tar.TypeReg || filepath.Clean(hdr.Name) != name {
			continue
		}
		tmp, err := os.CreateTemp(dir, ".binary-*")
		if err != nil {
			return err
		}
		if _, err := io.Copy(tmp, io.LimitReader(tr, maxArchiveBytes)); err != nil {
			_ = tmp.Close()
			_ = os.Remove(tmp.Name())
			return fmt.Errorf("extracting %s: %w", name, err)
		}
		if err := tmp.Chmod(0o755); err != nil {
			_ = tmp.Close()
			_ = os.Remove(tmp.Name())
			return err
		}
		if err := tmp.Close(); err != nil {
			_ = os.Remove(tmp.Name())
			return err
		}
		return os.Rename(tmp.Name(), filepath.Join(dir, name))
	}
}
