// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package backupcrypto

import (
	"bytes"
	"encoding/binary"
	"errors"
	"io"
	"os"
	"strings"
	"testing"
)

const testKeyHex = "abababababababababababababababababababababababababababababababab"

func testService(t testing.TB) *Service {
	t.Helper()
	svc, err := NewFromKeyMaterial(testKeyHex)
	if err != nil {
		t.Fatal(err)
	}
	return svc
}

func pattern(n int) []byte {
	out := make([]byte, n)
	for i := range out {
		out[i] = byte(i*31 + i/chunkSize)
	}
	return out
}

func sealV2(t testing.TB, svc *Service, plain []byte) []byte {
	t.Helper()
	var buf bytes.Buffer
	w, meta, err := svc.EncryptWriter(&buf)
	if err != nil {
		t.Fatal(err)
	}
	if meta.Algorithm != Algorithm || meta.KeyID != svc.KeyID() {
		t.Fatalf("metadata = %+v", meta)
	}
	// Uneven writes so chunk boundaries never line up with Write calls.
	for rest := plain; len(rest) > 0; {
		n := min(len(rest), 300_001)
		if _, err := w.Write(rest[:n]); err != nil {
			t.Fatal(err)
		}
		rest = rest[n:]
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func open(svc *Service, archive []byte) ([]byte, error) {
	r, _, err := svc.DecryptReader(bytes.NewReader(archive))
	if err != nil {
		return nil, err
	}
	return io.ReadAll(r)
}

// splitV2 cuts a v2 archive into its header and its whole frames.
func splitV2(t *testing.T, archive []byte) ([]byte, [][]byte) {
	t.Helper()
	if !bytes.HasPrefix(archive, []byte(magicV2)) {
		t.Fatal("not a v2 archive")
	}
	end := len(magicV2) + 4 + int(binary.BigEndian.Uint32(archive[len(magicV2):]))
	header := archive[:end]
	var frames [][]byte
	for rest := archive[end:]; len(rest) > 0; {
		n := 4 + 1 + nonceSize + int(binary.BigEndian.Uint32(rest))
		frames = append(frames, rest[:n])
		rest = rest[n:]
	}
	return header, frames
}

func join(header []byte, frames ...[]byte) []byte {
	out := append([]byte(nil), header...)
	for _, f := range frames {
		out = append(out, f...)
	}
	return out
}

func TestV2RoundTrip(t *testing.T) {
	svc := testService(t)
	for _, size := range []int{0, 1, chunkSize - 1, chunkSize, chunkSize + 1, 3*chunkSize + 12345} {
		plain := pattern(size)
		archive := sealV2(t, svc, plain)
		if !bytes.HasPrefix(archive, []byte(magicV2)) {
			t.Fatalf("size %d: writer did not produce v2", size)
		}
		_, frames := splitV2(t, archive)
		wantFrames := max(1, (size+chunkSize-1)/chunkSize)
		if len(frames) != wantFrames {
			t.Fatalf("size %d: %d frames, want %d", size, len(frames), wantFrames)
		}
		for i, f := range frames {
			wantFlag := flagMore
			if i == len(frames)-1 {
				wantFlag = flagFinal
			}
			if f[4] != wantFlag {
				t.Fatalf("size %d: frame %d flag %d, want %d", size, i, f[4], wantFlag)
			}
		}
		got, err := open(svc, archive)
		if err != nil {
			t.Fatalf("size %d: %v", size, err)
		}
		if !bytes.Equal(got, plain) {
			t.Fatalf("size %d: plaintext differs", size)
		}
	}
}

func TestV2RefusesTampering(t *testing.T) {
	svc := testService(t)
	archive := sealV2(t, svc, pattern(3*chunkSize+777))
	header, f := splitV2(t, archive)
	if len(f) != 4 {
		t.Fatalf("want 4 frames, got %d", len(f))
	}

	flipped := func(b []byte, at int) []byte {
		out := append([]byte(nil), b...)
		out[at] ^= 0x01
		return out
	}
	chunkSizeAt := bytes.Index(header, []byte(`"chunkSize":`)) + len(`"chunkSize":`)
	wrappedAt := bytes.Index(header, []byte(`"wrappedKey":"`)) + len(`"wrappedKey":"`) + 4
	downgraded := append([]byte(nil), archive...)
	downgraded[len(magicPrefix)] = '1'
	future := append([]byte(nil), archive...)
	future[len(magicPrefix)] = '3'

	cases := []struct {
		name    string
		archive []byte
		want    error
	}{
		{"swap two chunks", join(header, f[1], f[0], f[2], f[3]), ErrArchiveTampered},
		{"duplicate a chunk", join(header, f[0], f[1], f[1], f[2], f[3]), ErrArchiveTampered},
		{"drop a middle chunk", join(header, f[0], f[2], f[3]), ErrArchiveTampered},
		{"drop the final chunk", join(header, f[0], f[1], f[2]), ErrArchiveTruncated},
		{"cut inside a chunk", archive[:len(archive)-10], ErrArchiveTruncated},
		{"append after the final chunk", join(header, f[0], f[1], f[2], f[3], f[3]), ErrArchiveTampered},
		{"append one byte", append(append([]byte(nil), archive...), 0), ErrArchiveTampered},
		{"flip a ciphertext byte", join(header, f[0], flipped(f[1], 40), f[2], f[3]), ErrArchiveTampered},
		{"set the final flag early", join(header, f[0], flipped(f[1], 4)), ErrArchiveTampered},
		{"clear the final flag", join(header, f[0], f[1], f[2], flipped(f[3], 4)), ErrArchiveTampered},
		{"flip a header byte (chunk size)", join(flipped(header, chunkSizeAt), f...), ErrArchiveTampered},
		{"flip a header byte (wrapped key)", join(flipped(header, wrappedAt), f...), ErrArchiveTampered},
		{"downgrade the version byte to v1", downgraded, ErrArchiveTampered},
		{"unknown version byte", future, ErrUnsupportedVersion},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := open(svc, tc.archive)
			if err == nil {
				t.Fatalf("accepted a tampered archive (%d bytes out)", len(got))
			}
			if !errors.Is(err, tc.want) {
				t.Fatalf("error %v, want %v", err, tc.want)
			}
		})
	}
}

// TestV2HeaderIsAuthenticated re-encodes the header to bytes that parse to the same values, which
// v1 could not notice; v2 binds the digest of the header bytes, so the chunks stop opening.
func TestV2HeaderIsAuthenticated(t *testing.T) {
	svc := testService(t)
	archive := sealV2(t, svc, pattern(100))
	header, frames := splitV2(t, archive)
	// Re-serialise the header with an extra space: same JSON meaning, different bytes.
	jsonStart := len(magicV2) + 4
	body := append([]byte(" "), header[jsonStart:]...)
	edited := append([]byte(magicV2), binary.BigEndian.AppendUint32(nil, uint32(len(body)))...) //nolint:gosec // a few hundred bytes
	edited = append(edited, body...)
	if _, err := open(svc, join(edited, frames...)); !errors.Is(err, ErrArchiveTampered) {
		t.Fatalf("an edited header was accepted: %v", err)
	}
}

func TestV2UnclosedWriterIsTruncated(t *testing.T) {
	svc := testService(t)
	var buf bytes.Buffer
	w, _, err := svc.EncryptWriter(&buf)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := w.Write(pattern(2*chunkSize + 5)); err != nil {
		t.Fatal(err)
	}
	if _, err := open(svc, buf.Bytes()); !errors.Is(err, ErrArchiveTruncated) {
		t.Fatalf("an archive without Close was accepted: %v", err)
	}
}

func TestV1FixtureFromOldCodeStillDecrypts(t *testing.T) {
	archive, err := os.ReadFile("testdata/v1-fixture.bin")
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.HasPrefix(archive, []byte(magicV1)) {
		t.Fatal("fixture is not v1")
	}
	got, err := open(testService(t), archive)
	if err != nil {
		t.Fatal(err)
	}
	want := make([]byte, 4096)
	for i := range want {
		want[i] = byte(i * 7)
	}
	if !bytes.Equal(got, want) {
		t.Fatal("v1 fixture plaintext differs")
	}
}

// TestV2FixtureStillDecrypts pins the v2 wire format: the agent's copy of the envelope reads the
// same file, so a change here that breaks it breaks host/agent compatibility too.
func TestV2FixtureStillDecrypts(t *testing.T) {
	archive, err := os.ReadFile("testdata/v2-fixture.bin")
	if err != nil {
		t.Fatal(err)
	}
	got, err := open(testService(t), archive)
	if err != nil {
		t.Fatal(err)
	}
	want := make([]byte, chunkSize+4096)
	for i := range want {
		want[i] = byte(i * 7)
	}
	if !bytes.Equal(got, want) {
		t.Fatal("v2 fixture plaintext differs")
	}
}

func TestV1MultiChunkStillDecrypts(t *testing.T) {
	svc := testService(t)
	for _, size := range []int{0, 1, chunkSize, 2*chunkSize + 3} {
		plain := pattern(size)
		var buf bytes.Buffer
		w, err := svc.legacyEncryptWriterV1(&buf)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := w.Write(plain); err != nil {
			t.Fatal(err)
		}
		if err := w.Close(); err != nil {
			t.Fatal(err)
		}
		got, err := open(svc, buf.Bytes())
		if err != nil {
			t.Fatalf("size %d: %v", size, err)
		}
		if !bytes.Equal(got, plain) {
			t.Fatalf("size %d: v1 plaintext differs", size)
		}
	}
}

func TestWrongKeyAndForeignInputAreRefused(t *testing.T) {
	archive := sealV2(t, testService(t), pattern(10))
	other, err := NewFromKeyMaterial(strings.Repeat("cd", 32))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := open(other, archive); err == nil || !strings.Contains(err.Error(), "does not match archive key id") {
		t.Fatalf("wrong key: %v", err)
	}
	if _, err := open(testService(t), []byte("PK\x03\x04 not a backup")); err == nil {
		t.Fatal("foreign input accepted")
	}
}

func FuzzDecrypt(f *testing.F) {
	svc := testService(f)
	plains := [][]byte{nil, pattern(1), pattern(4000)}
	for _, p := range plains {
		f.Add(sealV2(f, svc, p), uint32(0), byte(0), uint32(0))
	}
	multi := pattern(2*chunkSize + 100)
	multiArchive := sealV2(f, svc, multi)
	f.Add([]byte(nil), uint32(30), byte(1), uint32(0))
	f.Add([]byte(nil), uint32(2_000_000), byte(0x80), uint32(1))

	f.Fuzz(func(t *testing.T, data []byte, pos uint32, xor byte, cut uint32) {
		// An empty data argument selects the multi-chunk archive, corrupted at pos and cut short
		// by cut bytes; anything else is fuzzed as raw input.
		allowed := plains
		input := data
		if len(data) == 0 {
			input = append([]byte(nil), multiArchive...)
			input[int(pos)%len(input)] ^= xor
			input = input[:len(input)-int(cut)%len(input)]
			allowed = [][]byte{multi}
		}
		got, err := open(svc, input)
		if err != nil || !bytes.HasPrefix(input, []byte(magicV2)) {
			return
		}
		for _, p := range allowed {
			if bytes.Equal(got, p) {
				return
			}
		}
		t.Fatalf("a modified v2 archive decrypted to %d bytes of different plaintext", len(got))
	})
}
