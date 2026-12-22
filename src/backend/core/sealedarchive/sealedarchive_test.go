// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package sealedarchive

import (
	"bytes"
	"encoding/binary"
	"errors"
	"io"
	"testing"
)

const testKeyID = "bk_2026_a"

var testPass = []byte("correct horse battery staple")

func pattern(n int) []byte {
	out := make([]byte, n)
	for i := range out {
		out[i] = byte(i*31 + i/7)
	}
	return out
}

func seal(t *testing.T, keyID string, pass, plain []byte) []byte {
	t.Helper()
	var buf bytes.Buffer
	w, err := NewWriter(&buf, keyID, pass)
	if err != nil {
		t.Fatalf("NewWriter: %v", err)
	}
	if _, err := w.Write(plain); err != nil {
		t.Fatalf("Write: %v", err)
	}
	if err := w.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
	return buf.Bytes()
}

// open returns the plaintext, or the first error from NewReader or from reading it.
func open(archive, pass []byte) ([]byte, error) {
	r, err := NewReader(bytes.NewReader(archive), pass)
	if err != nil {
		return nil, err
	}
	return io.ReadAll(r)
}

// saltOffset is where the first salt byte sits for a header written with keyID.
func saltOffset(keyID string) int {
	return len(magic) + 1 + 1 + len(keyID) + 1
}

func TestRoundTrip(t *testing.T) {
	for _, n := range []int{0, 1, chunkSize, 1<<20 + 1} {
		plain := pattern(n)
		archive := seal(t, testKeyID, testPass, plain)
		got, err := open(archive, testPass)
		if err != nil {
			t.Fatalf("size %d: open: %v", n, err)
		}
		if !bytes.Equal(got, plain) {
			t.Fatalf("size %d: plaintext mismatch (got %d bytes)", n, len(got))
		}
	}
}

func TestRoundTripSmallWrites(t *testing.T) {
	plain := pattern(3*chunkSize + 17)
	var buf bytes.Buffer
	w, err := NewWriter(&buf, testKeyID, testPass)
	if err != nil {
		t.Fatal(err)
	}
	for i := 0; i < len(plain); i += 1000 {
		end := min(i+1000, len(plain))
		if _, err := w.Write(plain[i:end]); err != nil {
			t.Fatal(err)
		}
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	r, err := NewReader(&buf, testPass)
	if err != nil {
		t.Fatal(err)
	}
	got := make([]byte, 0, len(plain))
	small := make([]byte, 333)
	for {
		n, err := r.Read(small)
		got = append(got, small[:n]...)
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			t.Fatal(err)
		}
	}
	if !bytes.Equal(got, plain) {
		t.Fatal("plaintext mismatch with small reads and writes")
	}
}

func TestWrongPassphrase(t *testing.T) {
	archive := seal(t, testKeyID, testPass, pattern(100))
	if _, err := open(archive, []byte("wrong")); !errors.Is(err, ErrBadPassphrase) {
		t.Fatalf("want ErrBadPassphrase, got %v", err)
	}
}

func TestTruncatedArchive(t *testing.T) {
	archive := seal(t, testKeyID, testPass, pattern(1<<20+1))
	finalRecord := recordHeaderSize + 1 + tagSize
	if _, err := open(archive[:len(archive)-finalRecord], testPass); !errors.Is(err, ErrTruncated) {
		t.Fatalf("dropped final chunk: want ErrTruncated, got %v", err)
	}
	if _, err := open(archive[:len(archive)-5], testPass); !errors.Is(err, ErrTruncated) {
		t.Fatalf("cut mid-chunk: want ErrTruncated, got %v", err)
	}
	headerOnly := archive[:saltOffset(testKeyID)+saltSize+4+4+1+nonceSize]
	if _, err := open(headerOnly, testPass); !errors.Is(err, ErrTruncated) {
		t.Fatalf("header only: want ErrTruncated, got %v", err)
	}
}

func TestTamperedHeader(t *testing.T) {
	archive := seal(t, testKeyID, testPass, pattern(5000))
	cases := map[string]int{
		"salt":       saltOffset(testKeyID),
		"key id":     len(magic) + 2,
		"base nonce": saltOffset(testKeyID) + saltSize + 4 + 4 + 1,
	}
	for name, off := range cases {
		bad := bytes.Clone(archive)
		bad[off] ^= 0x01
		if _, err := open(bad, testPass); !errors.Is(err, ErrBadPassphrase) {
			t.Fatalf("%s flipped: want ErrBadPassphrase, got %v", name, err)
		}
	}
}

func TestTamperedChunk(t *testing.T) {
	archive := seal(t, testKeyID, testPass, pattern(2*chunkSize+10))
	bad := bytes.Clone(archive)
	bad[len(bad)-3] ^= 0x80
	if _, err := open(bad, testPass); !errors.Is(err, ErrBadPassphrase) {
		t.Fatalf("want ErrBadPassphrase, got %v", err)
	}
	// Turning the final flag off on the last record must not pass as a longer stream.
	flagged := bytes.Clone(archive)
	flagged[len(flagged)-(recordHeaderSize+10+tagSize)] = 0
	if _, err := open(flagged, testPass); !errors.Is(err, ErrBadPassphrase) {
		t.Fatalf("final flag cleared: want ErrBadPassphrase, got %v", err)
	}
}

func TestTrailingData(t *testing.T) {
	archive := append(seal(t, testKeyID, testPass, pattern(10)), 0x00)
	if _, err := open(archive, testPass); !errors.Is(err, ErrNotSealedArchive) {
		t.Fatalf("want ErrNotSealedArchive, got %v", err)
	}
}

func TestReadHeaderWithoutPassphrase(t *testing.T) {
	plain := pattern(70000)
	archive := seal(t, testKeyID, testPass, plain)
	h, rest, err := ReadHeader(bytes.NewReader(archive))
	if err != nil {
		t.Fatalf("ReadHeader: %v", err)
	}
	if h.KeyID != testKeyID || h.Version != formatVersion || len(h.Salt) != saltSize ||
		h.Time != argonTime || h.MemoryKiB != argonMemoryKiB || h.Threads != argonThreads {
		t.Fatalf("unexpected header %+v", h)
	}
	r, err := NewReader(rest, testPass)
	if err != nil {
		t.Fatalf("NewReader on the stream ReadHeader returned: %v", err)
	}
	got, err := io.ReadAll(r)
	if err != nil || !bytes.Equal(got, plain) {
		t.Fatalf("read after ReadHeader: err=%v equal=%v", err, bytes.Equal(got, plain))
	}
}

// TestOlderKeyStillRestores covers Review Focus 2: an archive sealed under a retired key
// restores with that key's passphrase, and its key id tells the operator which one to type.
func TestOlderKeyStillRestores(t *testing.T) {
	oldPass, newPass := []byte("old passphrase"), []byte("new passphrase")
	oldArchive := seal(t, "bk_old", oldPass, pattern(4096))
	newArchive := seal(t, "bk_new", newPass, pattern(4096))
	h, _, err := ReadHeader(bytes.NewReader(oldArchive))
	if err != nil || h.KeyID != "bk_old" {
		t.Fatalf("old header: %+v %v", h, err)
	}
	if _, err := open(oldArchive, newPass); !errors.Is(err, ErrBadPassphrase) {
		t.Fatalf("old archive with new passphrase: want ErrBadPassphrase, got %v", err)
	}
	if got, err := open(oldArchive, oldPass); err != nil || !bytes.Equal(got, pattern(4096)) {
		t.Fatalf("old archive with old passphrase: %v", err)
	}
	if _, err := open(newArchive, newPass); err != nil {
		t.Fatalf("new archive: %v", err)
	}
}

func TestNotAnArchive(t *testing.T) {
	for name, in := range map[string][]byte{
		"empty":     {},
		"short":     []byte("MCH"),
		"tar":       append([]byte("ustar\x00"), make([]byte, 600)...),
		"old magic": []byte("MCBKPENC2\n{}"),
	} {
		if _, _, err := ReadHeader(bytes.NewReader(in)); !errors.Is(err, ErrNotSealedArchive) {
			t.Fatalf("%s: ReadHeader want ErrNotSealedArchive, got %v", name, err)
		}
		if _, err := open(in, testPass); !errors.Is(err, ErrNotSealedArchive) {
			t.Fatalf("%s: NewReader want ErrNotSealedArchive, got %v", name, err)
		}
	}
}

func TestAbsurdParamsRejected(t *testing.T) {
	archive := seal(t, testKeyID, testPass, pattern(10))
	params := saltOffset(testKeyID) + saltSize
	set := func(mut func(b []byte)) []byte {
		b := bytes.Clone(archive)
		mut(b)
		return b
	}
	cases := map[string][]byte{
		"time 0":      set(func(b []byte) { binary.BigEndian.PutUint32(b[params:], 0) }),
		"time 11":     set(func(b []byte) { binary.BigEndian.PutUint32(b[params:], 11) }),
		"memory 4GiB": set(func(b []byte) { binary.BigEndian.PutUint32(b[params+4:], 4<<20) }),
		"threads 0":   set(func(b []byte) { b[params+8] = 0 }),
		"version 9":   set(func(b []byte) { b[len(magic)] = 9 }),
		"salt len 0":  set(func(b []byte) { b[saltOffset(testKeyID)-1] = 0 }),
	}
	for name, in := range cases {
		if _, _, err := ReadHeader(bytes.NewReader(in)); !errors.Is(err, ErrNotSealedArchive) {
			t.Fatalf("%s: want ErrNotSealedArchive, got %v", name, err)
		}
	}
}

func TestWriterRejectsBadInput(t *testing.T) {
	var buf bytes.Buffer
	if _, err := NewWriter(&buf, testKeyID, nil); err == nil {
		t.Fatal("empty passphrase accepted")
	}
	if _, err := NewWriter(&buf, "", testPass); err == nil {
		t.Fatal("empty key id accepted")
	}
	if _, err := NewWriter(&buf, string(make([]byte, 256)), testPass); err == nil {
		t.Fatal("256-byte key id accepted")
	}
	w, err := NewWriter(&buf, testKeyID, testPass)
	if err != nil {
		t.Fatal(err)
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err := w.Write([]byte("x")); err == nil {
		t.Fatal("write after close accepted")
	}
}

// TestErrorIsStickyBeforeBufferedPlaintext guards that a stream failing on its final chunk never
// hands that chunk's plaintext to a caller that reads again after the error.
func TestErrorIsStickyBeforeBufferedPlaintext(t *testing.T) {
	archive := append(seal(t, testKeyID, testPass, pattern(chunkSize+100)), 0x00)
	r, err := NewReader(bytes.NewReader(archive), testPass)
	if err != nil {
		t.Fatalf("NewReader: %v", err)
	}
	buf := make([]byte, 2*chunkSize)
	var firstErr error
	for range 4 {
		if _, err := r.Read(buf); err != nil {
			firstErr = err
			break
		}
	}
	if !errors.Is(firstErr, ErrNotSealedArchive) {
		t.Fatalf("want ErrNotSealedArchive, got %v", firstErr)
	}
	n, err := r.Read(buf)
	if n != 0 || !errors.Is(err, ErrNotSealedArchive) {
		t.Fatalf("read after error returned %d bytes, err %v", n, err)
	}
}

type failingReader struct{ err error }

func (f failingReader) Read([]byte) (int, error) { return 0, f.err }

// TestMagicReadErrorIsWrapped guards that an I/O failure while reading the magic surfaces as
// itself, not as a format verdict that would send a caller down its plain-archive fallback.
func TestMagicReadErrorIsWrapped(t *testing.T) {
	ioErr := errors.New("disk on fire")
	_, _, err := ReadHeader(failingReader{err: ioErr})
	if !errors.Is(err, ioErr) || errors.Is(err, ErrNotSealedArchive) {
		t.Fatalf("ReadHeader: want wrapped I/O error, got %v", err)
	}
	if _, err := NewReader(failingReader{err: ioErr}, testPass); !errors.Is(err, ioErr) || errors.Is(err, ErrNotSealedArchive) {
		t.Fatalf("NewReader: want wrapped I/O error, got %v", err)
	}
}

// TestReadHeaderReplaysOnMismatch guards the legacy-format fallback: a stream that is not a
// sealed archive comes back whole, so the caller can read it as a plain tar.
func TestReadHeaderReplaysOnMismatch(t *testing.T) {
	in := append([]byte("ustar\x00"), pattern(600)...)
	_, rest, err := ReadHeader(bytes.NewReader(in))
	if !errors.Is(err, ErrNotSealedArchive) {
		t.Fatalf("want ErrNotSealedArchive, got %v", err)
	}
	if rest == nil {
		t.Fatal("no replay reader on mismatch")
	}
	got, err := io.ReadAll(rest)
	if err != nil || !bytes.Equal(got, in) {
		t.Fatalf("replay: err=%v equal=%v", err, bytes.Equal(got, in))
	}
}
