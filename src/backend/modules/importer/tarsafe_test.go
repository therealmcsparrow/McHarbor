// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package importer

import (
	"archive/tar"
	"bytes"
	"context"
	"errors"
	"io"
	"testing"
)

type tarEntry struct {
	name     string
	body     string
	typeflag byte
	link     string
}

func buildTar(t *testing.T, entries ...tarEntry) []byte {
	t.Helper()
	var buf bytes.Buffer
	tw := tar.NewWriter(&buf)
	for _, e := range entries {
		flag := e.typeflag
		if flag == 0 {
			flag = tar.TypeReg
		}
		size := int64(len(e.body))
		if flag != tar.TypeReg {
			size = 0
		}
		hdr := &tar.Header{Name: e.name, Typeflag: flag, Linkname: e.link, Size: size, Mode: 0o644}
		if err := tw.WriteHeader(hdr); err != nil {
			t.Fatal(err)
		}
		if size > 0 {
			if _, err := tw.Write([]byte(e.body)); err != nil {
				t.Fatal(err)
			}
		}
	}
	if err := tw.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func keepAll(int64) tarRule {
	return func(string) (int64, bool) { return 1 << 20, true }
}

func collect(t *testing.T, data []byte, lim tarLimits, rule tarRule) (map[string]string, error) {
	t.Helper()
	got := map[string]string{}
	err := walkTar(context.Background(), bytes.NewReader(data), lim, rule, func(name string, body io.Reader, _ int64) error {
		b, err := io.ReadAll(body)
		if err != nil {
			return err
		}
		got[name] = string(b)
		return nil
	})
	return got, err
}

// TestWalkTarNeverHandsOutAnEscapingName: zip-slip names are cleaned to a relative name inside
// the archive and a name that still climbs out is dropped, never passed to the callback.
func TestWalkTarNeverHandsOutAnEscapingName(t *testing.T) {
	data := buildTar(t,
		tarEntry{name: "../../etc/passwd", body: "x"},
		tarEntry{name: "/compose/1/docker-compose.yml", body: "a"},
		tarEntry{name: "compose/../../../x", body: "y"},
		tarEntry{name: `compose\..\..\win`, body: "w"},
		tarEntry{name: "./compose/2/./stack.env", body: "b"},
	)
	got, err := collect(t, data, defaultBackupLimits(), keepAll(0))
	if err != nil {
		t.Fatal(err)
	}
	for name := range got {
		if !safeRelName(name) {
			t.Fatalf("an escaping name reached the callback: %q", name)
		}
	}
	if got["compose/1/docker-compose.yml"] != "a" || got["compose/2/stack.env"] != "b" {
		t.Fatalf("clean names must be kept: %v", got)
	}
	if len(got) != 2 {
		t.Fatalf("escaping names must be dropped, got %v", got)
	}
}

// TestWalkTarIgnoresLinksAndDevices: symlinks, hard links, devices and FIFOs are skipped.
func TestWalkTarIgnoresLinksAndDevices(t *testing.T) {
	data := buildTar(t,
		tarEntry{name: "compose/1/docker-compose.yml", typeflag: tar.TypeSymlink, link: "/etc/shadow"},
		tarEntry{name: "compose/2/docker-compose.yml", typeflag: tar.TypeLink, link: "portainer.db"},
		tarEntry{name: "compose/3/docker-compose.yml", typeflag: tar.TypeChar},
		tarEntry{name: "compose/4/docker-compose.yml", typeflag: tar.TypeFifo},
		tarEntry{name: "compose/5/docker-compose.yml", body: "ok"},
	)
	got, err := collect(t, data, defaultBackupLimits(), keepAll(0))
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got["compose/5/docker-compose.yml"] != "ok" {
		t.Fatalf("only the regular file may pass: %v", got)
	}
}

// TestWalkTarCapsEntriesTotalsAndEntrySize: the entry count, the cumulative uncompressed size
// and the per-entry cap each stop the walk with their own typed error.
func TestWalkTarCapsEntriesTotalsAndEntrySize(t *testing.T) {
	many := make([]tarEntry, 0, 12)
	for i := 0; i < 12; i++ {
		many = append(many, tarEntry{name: "f", body: "x"})
	}
	lim := tarLimits{MaxEntries: 10, MaxTotal: 1 << 20}
	if _, err := collect(t, buildTar(t, many...), lim, keepAll(0)); !errors.Is(err, ErrArchiveTooManyEntries) {
		t.Fatalf("entry cap: %v", err)
	}
	big := tarEntry{name: "a", body: string(bytes.Repeat([]byte("z"), 4096))}
	lim = tarLimits{MaxEntries: 100, MaxTotal: 6000}
	if _, err := collect(t, buildTar(t, big, big), lim, keepAll(0)); !errors.Is(err, ErrArchiveTooLarge) {
		t.Fatalf("cumulative cap: %v", err)
	}
	small := func(string) (int64, bool) { return 100, true }
	if _, err := collect(t, buildTar(t, big), defaultBackupLimits(), small); !errors.Is(err, ErrEntryTooLarge) {
		t.Fatalf("entry size cap: %v", err)
	}
}

// TestWalkTarReportsATruncatedArchive: a cut-off stream is a typed error, not a partial success.
func TestWalkTarReportsATruncatedArchive(t *testing.T) {
	data := buildTar(t, tarEntry{name: "compose/1/docker-compose.yml", body: string(bytes.Repeat([]byte("y"), 2048))})
	_, err := collect(t, data[:700], defaultBackupLimits(), keepAll(0))
	if !errors.Is(err, ErrArchiveCorrupt) {
		t.Fatalf("truncated archive: %v", err)
	}
}

// TestWalkTarHonoursTheDeadline: a cancelled context stops the walk.
func TestWalkTarHonoursTheDeadline(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	err := walkTar(ctx, bytes.NewReader(buildTar(t, tarEntry{name: "a", body: "b"})), defaultBackupLimits(), keepAll(0),
		func(string, io.Reader, int64) error { return nil })
	if !errors.Is(err, ErrScanTimeout) {
		t.Fatalf("cancelled walk: %v", err)
	}
}
