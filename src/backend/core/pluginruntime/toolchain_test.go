// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package pluginruntime

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

type goBinary struct{ path, arch string }

// foreignGoBinary compiles an empty program for the processor this test does not run on.
func foreignGoBinary(t *testing.T) goBinary {
	t.Helper()
	arch := "arm64"
	if runtime.GOARCH == arch {
		arch = "amd64"
	}
	dir := t.TempDir()
	src, out := filepath.Join(dir, "main.go"), filepath.Join(dir, "foreign")
	if err := os.WriteFile(src, []byte("package main\n\nfunc main() {}\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command("go", "build", "-o", out, src)
	cmd.Env = append(os.Environ(), "GOOS=linux", "GOARCH="+arch, "CGO_ENABLED=0", "GOWORK=off", "GOFLAGS=")
	if msg, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("compiling for %s: %v\n%s", arch, err, msg)
	}
	return goBinary{path: out, arch: arch}
}

// TestCheckToolchainGatesPluginOpen covers the guard in front of plugin.Open, because
// a stale .so reaching Open crash-looped the host after the Go 1.27.1 bump. The test
// binary itself stands in for a plugin: it is a Go file built by runtime.Version().
func TestCheckToolchainGatesPluginOpen(t *testing.T) {
	self, err := os.Executable()
	if err != nil {
		t.Fatalf("locating test binary: %v", err)
	}

	if err := checkToolchain(self, runtime.Version()); err != nil {
		t.Fatalf("same toolchain refused: %v", err)
	}

	err = checkToolchain(self, "go1.0")
	if !errors.Is(err, ErrToolchainMismatch) {
		t.Fatalf("different toolchain: got %v, want ErrToolchainMismatch", err)
	}
	if !strings.Contains(err.Error(), runtime.Version()) || !strings.Contains(err.Error(), "go1.0") {
		t.Errorf("mismatch message should name both toolchains: %v", err)
	}

	foreign := foreignGoBinary(t)
	err = checkToolchain(foreign.path, runtime.Version())
	if !errors.Is(err, ErrProcessorMismatch) || !strings.Contains(err.Error(), foreign.arch) {
		t.Fatalf("a binary for %s: got %v, want ErrProcessorMismatch naming it", foreign.arch, err)
	}

	junk := filepath.Join(t.TempDir(), "junk.so")
	if err := os.WriteFile(junk, []byte("not an ELF file"), 0o600); err != nil {
		t.Fatalf("writing junk .so: %v", err)
	}
	if err := checkToolchain(junk, runtime.Version()); !errors.Is(err, ErrNotGoPlugin) {
		t.Fatalf("non-Go file: got %v, want ErrNotGoPlugin", err)
	}
}
