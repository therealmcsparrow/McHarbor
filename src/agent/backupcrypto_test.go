// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package main

import (
	"bytes"
	"encoding/binary"
	"errors"
	"io"
	"os"
	"strings"
	"testing"
)

// hostFixtures holds archives written by the host's core/backupcrypto, so the agent's copy of
// the envelope is pinned to the host's bytes rather than only to itself.
const hostFixtures = "../backend/core/backupcrypto/testdata/"

func agentTestCrypto(t *testing.T) *backupCryptoService {
	t.Helper()
	svc, err := newBackupCryptoFromKeyMaterial(strings.Repeat("ab", 32))
	if err != nil {
		t.Fatal(err)
	}
	return svc
}

func agentPattern(n int) []byte {
	out := make([]byte, n)
	for i := range out {
		out[i] = byte(i * 7)
	}
	return out
}

func agentSeal(t *testing.T, svc *backupCryptoService, plain []byte) []byte {
	t.Helper()
	var buf bytes.Buffer
	w, _, err := svc.EncryptWriter(&buf)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := w.Write(plain); err != nil {
		t.Fatal(err)
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func agentOpen(svc *backupCryptoService, archive []byte) ([]byte, error) {
	r, err := svc.DecryptReader(bytes.NewReader(archive))
	if err != nil {
		return nil, err
	}
	return io.ReadAll(r)
}

func TestAgentBackupCryptoV2RoundTrip(t *testing.T) {
	svc := agentTestCrypto(t)
	for _, size := range []int{0, 1, backupCryptoChunkSize, backupCryptoChunkSize + 1, 2*backupCryptoChunkSize + 9} {
		plain := agentPattern(size)
		archive := agentSeal(t, svc, plain)
		if !bytes.HasPrefix(archive, []byte(backupCryptoMagicV2)) {
			t.Fatalf("size %d: agent did not write v2", size)
		}
		got, err := agentOpen(svc, archive)
		if err != nil {
			t.Fatalf("size %d: %v", size, err)
		}
		if !bytes.Equal(got, plain) {
			t.Fatalf("size %d: plaintext differs", size)
		}
	}
}

func TestAgentBackupCryptoV2RefusesReorderAndTruncation(t *testing.T) {
	svc := agentTestCrypto(t)
	archive := agentSeal(t, svc, agentPattern(2*backupCryptoChunkSize+9))
	end := len(backupCryptoMagicV2) + 4 + int(binary.BigEndian.Uint32(archive[len(backupCryptoMagicV2):]))
	frame := 4 + 1 + backupCryptoNonceSize + backupCryptoChunkSize + 16
	header, c0, c1, last := archive[:end], archive[end:end+frame], archive[end+frame:end+2*frame], archive[end+2*frame:]
	cat := func(parts ...[]byte) []byte { return bytes.Join(parts, nil) }

	if _, err := agentOpen(svc, cat(header, c1, c0, last)); !errors.Is(err, errBackupArchiveTampered) {
		t.Fatalf("swapped chunks: %v", err)
	}
	if _, err := agentOpen(svc, cat(header, c0, c1)); !errors.Is(err, errBackupArchiveTruncated) {
		t.Fatalf("dropped final chunk: %v", err)
	}
	if _, err := agentOpen(svc, cat(header, c0, c1, last, []byte{0})); !errors.Is(err, errBackupArchiveTampered) {
		t.Fatalf("trailing data: %v", err)
	}
	downgraded := append([]byte(nil), archive...)
	downgraded[len(backupCryptoMagicPfx)] = '1'
	if _, err := agentOpen(svc, downgraded); !errors.Is(err, errBackupArchiveTampered) {
		t.Fatalf("downgrade to v1: %v", err)
	}
}

func TestAgentBackupCryptoReadsHostArchives(t *testing.T) {
	for name, size := range map[string]int{"v1-fixture.bin": 4096, "v2-fixture.bin": backupCryptoChunkSize + 4096} {
		archive, err := os.ReadFile(hostFixtures + name)
		if errors.Is(err, os.ErrNotExist) {
			t.Skipf("%s not present outside the monorepo", name)
		}
		if err != nil {
			t.Fatal(err)
		}
		got, err := agentOpen(agentTestCrypto(t), archive)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if !bytes.Equal(got, agentPattern(size)) {
			t.Fatalf("%s: plaintext differs", name)
		}
	}
}
