// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

// Package sealedarchive seals a sealed secret volume's tar under a passphrase, so a backup can be
// restored on a fresh instance by typing that passphrase and nothing else.
//
// The header carries the key id, Argon2id salt and parameters and a random base nonce in the
// clear, so a restore can name the key it needs before asking for it. The body is a chunked
// AES-256-GCM stream: each 64 KiB chunk is sealed under nonce = base XOR counter, and its
// additional data binds the whole serialized header, the counter and a final-chunk flag, so a
// header edit, reorder, drop or truncation fails to open.
//
// Layer: prims.
package sealedarchive

import (
	"bytes"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/binary"
	"errors"
	"fmt"
	"io"

	"golang.org/x/crypto/argon2"
)

const (
	magic            = "MCHSEAL1"
	formatVersion    = 1
	chunkSize        = 64 << 10
	keySize          = 32
	saltSize         = 16
	nonceSize        = 12
	tagSize          = 16
	recordHeaderSize = 5
	maxKeyIDLen      = 255

	argonTime      = 3
	argonMemoryKiB = 64 << 10
	argonThreads   = 4

	minSaltLen      = 16
	maxSaltLen      = 64
	maxArgonTime    = 10
	maxArgonMemKiB  = 1 << 20
	maxArgonThreads = 64

	flagMore  = 0
	flagFinal = 1
)

var (
	// ErrBadPassphrase means a chunk failed to authenticate: the passphrase is wrong, or the
	// header or body was altered, and the two cannot be told apart by design.
	ErrBadPassphrase = errors.New("sealedarchive: wrong passphrase or archive altered")
	// ErrTruncated means the stream ended before its final chunk, so the restore would be partial.
	ErrTruncated = errors.New("sealedarchive: archive is truncated")
	// ErrNotSealedArchive means the input is not a readable sealed archive: wrong magic, an
	// unknown version, out-of-range key parameters, or data after the final chunk.
	ErrNotSealedArchive = errors.New("sealedarchive: not a sealed archive")
)

// Header is the cleartext part of an archive; KeyID lets a restore ask for the right passphrase.
type Header struct {
	Version   uint8
	KeyID     string
	Salt      []byte
	Time      uint32
	MemoryKiB uint32
	Threads   uint8
}

// encode serializes h with baseNonce; the result is written verbatim and used as the AAD.
func (h Header) encode(baseNonce []byte) []byte {
	var b bytes.Buffer
	b.WriteString(magic)
	b.WriteByte(h.Version)
	b.WriteByte(byte(len(h.KeyID)))
	b.WriteString(h.KeyID)
	b.WriteByte(byte(len(h.Salt)))
	b.Write(h.Salt)
	var params [9]byte
	binary.BigEndian.PutUint32(params[0:4], h.Time)
	binary.BigEndian.PutUint32(params[4:8], h.MemoryKiB)
	params[8] = h.Threads
	b.Write(params[:])
	b.Write(baseNonce)
	return b.Bytes()
}

func (h Header) validate() error {
	switch {
	case h.Version != formatVersion:
		return fmt.Errorf("%w: unsupported version %d", ErrNotSealedArchive, h.Version)
	case len(h.Salt) < minSaltLen || len(h.Salt) > maxSaltLen:
		return fmt.Errorf("%w: salt length %d", ErrNotSealedArchive, len(h.Salt))
	case h.Time < 1 || h.Time > maxArgonTime:
		return fmt.Errorf("%w: argon2 time %d", ErrNotSealedArchive, h.Time)
	case h.Threads < 1 || h.Threads > maxArgonThreads:
		return fmt.Errorf("%w: argon2 threads %d", ErrNotSealedArchive, h.Threads)
	case h.MemoryKiB < 8*uint32(h.Threads) || h.MemoryKiB > maxArgonMemKiB:
		return fmt.Errorf("%w: argon2 memory %d KiB", ErrNotSealedArchive, h.MemoryKiB)
	}
	return nil
}

func newAEAD(h Header, passphrase []byte) (cipher.AEAD, error) {
	key := argon2.IDKey(passphrase, h.Salt, h.Time, h.MemoryKiB, h.Threads, keySize)
	defer clear(key)
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, fmt.Errorf("sealedarchive: cipher: %w", err)
	}
	aead, err := cipher.NewGCM(block)
	if err != nil {
		return nil, fmt.Errorf("sealedarchive: gcm: %w", err)
	}
	return aead, nil
}

func chunkNonce(base []byte, counter uint64) []byte {
	n := bytes.Clone(base)
	tail := binary.BigEndian.Uint64(n[nonceSize-8:])
	binary.BigEndian.PutUint64(n[nonceSize-8:], tail^counter)
	return n
}

func chunkAAD(header []byte, counter uint64, flag byte) []byte {
	aad := make([]byte, 0, len(header)+9)
	aad = append(aad, header...)
	aad = binary.BigEndian.AppendUint64(aad, counter)
	return append(aad, flag)
}

type writer struct {
	dst     io.Writer
	aead    cipher.AEAD
	header  []byte
	nonce   []byte
	counter uint64
	buf     []byte
	closed  bool
	err     error
}

// NewWriter writes a sealed archive header to dst and returns the stream that seals what follows.
// Close must be called: it writes the final chunk, without which the archive reads as truncated.
func NewWriter(dst io.Writer, keyID string, passphrase []byte) (io.WriteCloser, error) {
	if len(passphrase) == 0 {
		return nil, errors.New("sealedarchive: empty passphrase")
	}
	if keyID == "" || len(keyID) > maxKeyIDLen {
		return nil, fmt.Errorf("sealedarchive: key id must be 1-%d bytes", maxKeyIDLen)
	}
	h := Header{Version: formatVersion, KeyID: keyID, Salt: make([]byte, saltSize),
		Time: argonTime, MemoryKiB: argonMemoryKiB, Threads: argonThreads}
	if _, err := rand.Read(h.Salt); err != nil {
		return nil, fmt.Errorf("sealedarchive: salt: %w", err)
	}
	base := make([]byte, nonceSize)
	if _, err := rand.Read(base); err != nil {
		return nil, fmt.Errorf("sealedarchive: nonce: %w", err)
	}
	aead, err := newAEAD(h, passphrase)
	if err != nil {
		return nil, err
	}
	raw := h.encode(base)
	if _, err := dst.Write(raw); err != nil {
		return nil, fmt.Errorf("sealedarchive: write header: %w", err)
	}
	return &writer{dst: dst, aead: aead, header: raw, nonce: base, buf: make([]byte, 0, chunkSize)}, nil
}

func (w *writer) Write(p []byte) (int, error) {
	if w.closed {
		return 0, errors.New("sealedarchive: write after close")
	}
	if w.err != nil {
		return 0, w.err
	}
	written := 0
	for len(p) > 0 {
		// A full buffer is sealed only once more data arrives, so the last chunk is always final.
		if len(w.buf) == chunkSize {
			if err := w.flush(flagMore); err != nil {
				return written, err
			}
		}
		n := copy(w.buf[len(w.buf):chunkSize], p)
		w.buf = w.buf[:len(w.buf)+n]
		p = p[n:]
		written += n
	}
	return written, nil
}

func (w *writer) flush(flag byte) error {
	sealed := w.aead.Seal(nil, chunkNonce(w.nonce, w.counter), w.buf, chunkAAD(w.header, w.counter, flag))
	var rec [recordHeaderSize]byte
	rec[0] = flag
	binary.BigEndian.PutUint32(rec[1:], uint32(len(sealed)))
	if _, err := w.dst.Write(rec[:]); err != nil {
		w.err = fmt.Errorf("sealedarchive: write chunk: %w", err)
		return w.err
	}
	if _, err := w.dst.Write(sealed); err != nil {
		w.err = fmt.Errorf("sealedarchive: write chunk: %w", err)
		return w.err
	}
	w.counter++
	w.buf = w.buf[:0]
	return nil
}

func (w *writer) Close() error {
	if w.closed {
		return nil
	}
	w.closed = true
	if w.err != nil {
		return w.err
	}
	return w.flush(flagFinal)
}

// readHeader parses and validates the header, returning it with its raw bytes and base nonce.
// On failure the raw bytes are what it consumed, so ReadHeader can replay them.
func readHeader(src io.Reader) (Header, []byte, []byte, error) {
	var raw bytes.Buffer
	tee := io.TeeReader(src, &raw)
	m := make([]byte, len(magic))
	if _, err := io.ReadFull(tee, m); err != nil {
		if errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF) {
			return Header{}, raw.Bytes(), nil, ErrNotSealedArchive
		}
		return Header{}, raw.Bytes(), nil, fmt.Errorf("sealedarchive: read magic: %w", err)
	}
	if string(m) != magic {
		return Header{}, raw.Bytes(), nil, ErrNotSealedArchive
	}
	read := func(n int) ([]byte, error) {
		b := make([]byte, n)
		if _, err := io.ReadFull(tee, b); err != nil {
			if errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF) {
				return nil, ErrTruncated
			}
			return nil, fmt.Errorf("sealedarchive: read header: %w", err)
		}
		return b, nil
	}
	var h Header
	b, err := read(2)
	if err != nil {
		return Header{}, raw.Bytes(), nil, err
	}
	h.Version = b[0]
	if h.Version != formatVersion {
		return Header{}, raw.Bytes(), nil, fmt.Errorf("%w: unsupported version %d", ErrNotSealedArchive, h.Version)
	}
	if b, err = read(int(b[1]) + 1); err != nil {
		return Header{}, raw.Bytes(), nil, err
	}
	h.KeyID = string(b[:len(b)-1])
	saltLen := int(b[len(b)-1])
	if saltLen < minSaltLen || saltLen > maxSaltLen {
		return Header{}, raw.Bytes(), nil, fmt.Errorf("%w: salt length %d", ErrNotSealedArchive, saltLen)
	}
	if b, err = read(saltLen + 9 + nonceSize); err != nil {
		return Header{}, raw.Bytes(), nil, err
	}
	h.Salt = bytes.Clone(b[:saltLen])
	h.Time = binary.BigEndian.Uint32(b[saltLen:])
	h.MemoryKiB = binary.BigEndian.Uint32(b[saltLen+4:])
	h.Threads = b[saltLen+8]
	if err := h.validate(); err != nil {
		return Header{}, raw.Bytes(), nil, err
	}
	return h, raw.Bytes(), bytes.Clone(b[saltLen+9:]), nil
}

// ReadHeader reads the header without a passphrase, so a restore can name the key it needs.
// The returned reader replays the whole stream, header included, ready for NewReader; it comes
// back on failure too, so a caller can read a stream that is not sealed as another format.
func ReadHeader(src io.Reader) (Header, io.Reader, error) {
	h, raw, _, err := readHeader(src)
	replay := io.MultiReader(bytes.NewReader(raw), src)
	if err != nil {
		return Header{}, replay, err
	}
	return h, replay, nil
}

type reader struct {
	src     io.Reader
	aead    cipher.AEAD
	header  []byte
	nonce   []byte
	counter uint64
	plain   []byte
	done    bool
	err     error
}

// NewReader opens a sealed archive and returns its plaintext stream. It opens the first chunk
// before returning, so a wrong passphrase fails here rather than midway through a restore.
func NewReader(src io.Reader, passphrase []byte) (io.Reader, error) {
	h, raw, base, err := readHeader(src)
	if err != nil {
		return nil, err
	}
	aead, err := newAEAD(h, passphrase)
	if err != nil {
		return nil, err
	}
	r := &reader{src: src, aead: aead, header: raw, nonce: base}
	if err := r.next(); err != nil {
		return nil, err
	}
	return r, nil
}

// next reads and opens one chunk into r.plain, and after the final one checks for trailing data.
func (r *reader) next() error {
	var rec [recordHeaderSize]byte
	if _, err := io.ReadFull(r.src, rec[:]); err != nil {
		return r.fail(err)
	}
	flag, size := rec[0], binary.BigEndian.Uint32(rec[1:])
	if flag != flagMore && flag != flagFinal {
		return r.setErr(fmt.Errorf("%w: chunk %d flag %d", ErrNotSealedArchive, r.counter, flag))
	}
	if size < tagSize || size > chunkSize+tagSize {
		return r.setErr(fmt.Errorf("%w: chunk %d size %d", ErrNotSealedArchive, r.counter, size))
	}
	sealed := make([]byte, size)
	if _, err := io.ReadFull(r.src, sealed); err != nil {
		return r.fail(err)
	}
	plain, err := r.aead.Open(sealed[:0], chunkNonce(r.nonce, r.counter), sealed, chunkAAD(r.header, r.counter, flag))
	if err != nil {
		return r.setErr(fmt.Errorf("%w: chunk %d", ErrBadPassphrase, r.counter))
	}
	r.counter++
	if flag == flagFinal {
		r.done = true
		var probe [1]byte
		n, err := io.ReadFull(r.src, probe[:])
		switch {
		case n > 0:
			return r.setErr(fmt.Errorf("%w: data after the final chunk", ErrNotSealedArchive))
		case err != nil && !errors.Is(err, io.EOF):
			return r.setErr(fmt.Errorf("sealedarchive: read: %w", err))
		}
	}
	// Set only once the chunk is fully accepted, so a failed stream never hands out its last chunk.
	r.plain = plain
	return nil
}

func (r *reader) fail(err error) error {
	if errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF) {
		return r.setErr(ErrTruncated)
	}
	return r.setErr(fmt.Errorf("sealedarchive: read: %w", err))
}

func (r *reader) setErr(err error) error {
	r.err = err
	return err
}

func (r *reader) Read(p []byte) (int, error) {
	if r.err != nil {
		return 0, r.err
	}
	for len(r.plain) == 0 {
		if r.done {
			return 0, io.EOF
		}
		if err := r.next(); err != nil {
			return 0, err
		}
	}
	n := copy(p, r.plain)
	r.plain = r.plain[n:]
	return n, nil
}
