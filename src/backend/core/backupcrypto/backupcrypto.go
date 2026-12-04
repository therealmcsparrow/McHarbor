// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

// Package backupcrypto encrypts and decrypts instance backup archives with a passphrase-derived key.
//
// Format v2, the only one written, is a segmented AEAD in the STREAM construction: every chunk is
// sealed with AES-256-GCM under a fresh per-archive data key, and its additional data binds the
// SHA-256 of the whole header (magic, version byte and JSON), the chunk's index as a uint64 and a
// final-chunk flag. Reordering, duplicating, dropping, truncating or appending chunks, or editing
// the header, therefore fails authentication. Format v1 archives (nil AAD, unauthenticated
// header) still decrypt exactly as before but carry none of those guarantees.
package backupcrypto

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
)

const (
	// Algorithm is the envelope algorithm name recorded in backup metadata.
	Algorithm = "AES-256-GCM-CHUNKED"

	keyLength   = 32
	nonceSize   = 12
	chunkSize   = 1 << 20
	magicPrefix = "MCBKPENC"
	magicV1     = magicPrefix + "1\n"
	magicV2     = magicPrefix + "2\n"
	formatV1    = "mcharbor.container.backup.encrypted.v1"
	formatV2    = "mcharbor.container.backup.encrypted.v2"

	flagMore  byte = 0
	flagFinal byte = 1
)

var (
	// ErrArchiveTampered means an encrypted archive failed authentication: a chunk was altered,
	// moved, repeated or dropped, data follows the final chunk, or the header was edited.
	ErrArchiveTampered = errors.New("encrypted backup archive was altered or damaged")
	// ErrArchiveTruncated means a v2 archive ended before its final chunk, so it was cut short
	// in transit or storage; a v1 archive cannot tell a short stream from a complete one.
	ErrArchiveTruncated = errors.New("encrypted backup archive is incomplete")
	// ErrUnsupportedVersion means the archive names an envelope version this build cannot read,
	// which is a newer McHarbor's archive rather than a damaged one.
	ErrUnsupportedVersion = errors.New("unsupported backup encryption version")
)

// Metadata describes the encryption envelope stored with a backup archive.
type Metadata struct {
	Algorithm string `json:"algorithm"`
	KeyID     string `json:"keyId"`
}

type fileHeader struct {
	Format     string `json:"format"`
	Algorithm  string `json:"algorithm"`
	KeyID      string `json:"keyId"`
	ChunkSize  int    `json:"chunkSize"`
	WrappedKey string `json:"wrappedKey"`
}

// parsedHeader is a header plus what the chunk layer needs from it: the envelope version and,
// for v2, the digest of the exact header bytes that every chunk's AAD binds.
type parsedHeader struct {
	header  fileHeader
	version int
	digest  [sha256.Size]byte
}

// Service encrypts backup archive streams with envelope encryption.
type Service struct {
	masterKey []byte
	keyID     string
}

// NewFromKeyFile loads a Docker-secret-backed backup master key.
func NewFromKeyFile(path string) (*Service, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("reading backup encryption key file: %w", err)
	}
	return NewFromKeyMaterial(string(data))
}

// NewFromKeyMaterial loads a backup master key from a one-time user supplied value.
func NewFromKeyMaterial(value string) (*Service, error) {
	key, err := parseKey([]byte(value))
	if err != nil {
		return nil, err
	}
	return newServiceFromKey(key), nil
}

func newServiceFromKey(key []byte) *Service {
	sum := sha256.Sum256(key)
	return &Service{
		masterKey: key,
		keyID:     "sha256:" + hex.EncodeToString(sum[:8]),
	}
}

// DecryptReader reads and decrypts an encrypted backup archive envelope, v1 or v2. A v2 stream
// reports ErrArchiveTampered or ErrArchiveTruncated from Read before any unauthenticated byte.
func (s *Service) DecryptReader(reader io.Reader) (io.ReadCloser, Metadata, error) {
	parsed, err := readHeader(reader)
	if err != nil {
		return nil, Metadata{}, err
	}
	header := parsed.header
	if header.Algorithm != Algorithm {
		if parsed.version == 2 {
			return nil, Metadata{}, fmt.Errorf("%w: unsupported backup encryption algorithm", ErrArchiveTampered)
		}
		return nil, Metadata{}, fmt.Errorf("unsupported backup encryption algorithm")
	}
	if header.KeyID != s.keyID {
		return nil, Metadata{}, fmt.Errorf("backup encryption key does not match archive key id")
	}

	dek, err := s.unwrapDataKey(header)
	if err != nil {
		if parsed.version == 2 {
			// The key id matched and is itself the unwrap's AAD, so a failure here means the
			// wrapped key was edited rather than that the operator supplied the wrong key.
			return nil, Metadata{}, fmt.Errorf("%w: %w", ErrArchiveTampered, err)
		}
		return nil, Metadata{}, err
	}
	block, err := aes.NewCipher(dek)
	if err != nil {
		return nil, Metadata{}, fmt.Errorf("creating backup archive cipher: %w", err)
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, Metadata{}, fmt.Errorf("creating backup archive AEAD: %w", err)
	}

	return &chunkReader{reader: reader, gcm: gcm, version: parsed.version, digest: parsed.digest},
		Metadata{Algorithm: header.Algorithm, KeyID: header.KeyID}, nil
}

func readHeader(reader io.Reader) (parsedHeader, error) {
	var prefix [len(magicV1)]byte
	if _, err := io.ReadFull(reader, prefix[:]); err != nil {
		return parsedHeader{}, fmt.Errorf("reading backup encryption magic: %w", err)
	}
	version := 0
	switch string(prefix[:]) {
	case magicV1:
		version = 1
	case magicV2:
		version = 2
	default:
		if strings.HasPrefix(string(prefix[:]), magicPrefix) && prefix[len(prefix)-1] == '\n' {
			return parsedHeader{}, fmt.Errorf("%w: %q", ErrUnsupportedVersion, prefix[len(magicPrefix)])
		}
		return parsedHeader{}, fmt.Errorf("backup archive is not an encrypted mcharbor backup")
	}

	var headerLenBytes [4]byte
	if _, err := io.ReadFull(reader, headerLenBytes[:]); err != nil {
		return parsedHeader{}, fmt.Errorf("reading backup encryption header length: %w", err)
	}
	headerLen := binary.BigEndian.Uint32(headerLenBytes[:])
	if headerLen == 0 || headerLen > 1<<20 {
		return parsedHeader{}, fmt.Errorf("backup encryption header size is invalid")
	}

	headerBytes := make([]byte, int(headerLen))
	if _, err := io.ReadFull(reader, headerBytes); err != nil {
		return parsedHeader{}, fmt.Errorf("reading backup encryption header: %w", err)
	}

	var header fileHeader
	if err := json.Unmarshal(headerBytes, &header); err != nil {
		if version == 2 {
			return parsedHeader{}, fmt.Errorf("%w: decoding backup encryption header: %w", ErrArchiveTampered, err)
		}
		return parsedHeader{}, fmt.Errorf("decoding backup encryption header: %w", err)
	}
	switch {
	case version == 1 && header.Format == formatV2:
		// A v2 archive relabelled as v1 to skip chunk authentication. Its chunks would fail
		// the nil-AAD open anyway; refusing here names the cause.
		return parsedHeader{}, fmt.Errorf("%w: a v2 archive carries a v1 version byte", ErrArchiveTampered)
	case version == 1 && header.Format != formatV1:
		return parsedHeader{}, fmt.Errorf("unsupported backup encryption format")
	case version == 2 && header.Format != formatV2:
		return parsedHeader{}, fmt.Errorf("%w: header format does not match the version byte", ErrArchiveTampered)
	case version == 2 && header.ChunkSize != chunkSize:
		return parsedHeader{}, fmt.Errorf("%w: header chunk size is invalid", ErrArchiveTampered)
	}
	return parsedHeader{header: header, version: version, digest: headerDigest(prefix[:], headerLenBytes[:], headerBytes)}, nil
}

// headerDigest hashes the header exactly as it sits on disk, magic and version byte included,
// so a downgrade or any header edit changes every chunk's AAD.
func headerDigest(magic, length, header []byte) [sha256.Size]byte {
	raw := make([]byte, 0, len(magic)+len(length)+len(header))
	raw = append(append(append(raw, magic...), length...), header...)
	return sha256.Sum256(raw)
}

// chunkAAD is the v2 additional data: header digest, big-endian chunk index, final flag.
func chunkAAD(digest [sha256.Size]byte, index uint64, flag byte) []byte {
	aad := make([]byte, 0, sha256.Size+8+1)
	aad = append(aad, digest[:]...)
	aad = binary.BigEndian.AppendUint64(aad, index)
	return append(aad, flag)
}

func (s *Service) unwrapDataKey(header fileHeader) ([]byte, error) {
	wrapped, err := base64.StdEncoding.DecodeString(header.WrappedKey)
	if err != nil {
		return nil, fmt.Errorf("decoding wrapped backup key: %w", err)
	}
	if len(wrapped) <= nonceSize {
		return nil, fmt.Errorf("wrapped backup key is invalid")
	}

	block, err := aes.NewCipher(s.masterKey)
	if err != nil {
		return nil, fmt.Errorf("creating backup key unwrap cipher: %w", err)
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, fmt.Errorf("creating backup key unwrap AEAD: %w", err)
	}
	nonce := wrapped[:nonceSize]
	ciphertext := wrapped[nonceSize:]
	dek, err := gcm.Open(nil, nonce, ciphertext, []byte(header.KeyID))
	if err != nil {
		return nil, fmt.Errorf("unwrapping backup data key: %w", err)
	}
	if len(dek) != keyLength {
		return nil, fmt.Errorf("backup data key length is invalid")
	}
	return dek, nil
}

type chunkReader struct {
	reader    io.Reader
	gcm       cipher.AEAD
	plaintext []byte
	eof       bool

	version int
	digest  [sha256.Size]byte
	index   uint64
	final   bool
	err     error
}

func (r *chunkReader) Read(data []byte) (int, error) {
	for len(r.plaintext) == 0 && !r.eof {
		if err := r.readChunk(); err != nil {
			if errors.Is(err, io.EOF) {
				r.eof = true
				break
			}
			return 0, err
		}
	}
	if len(r.plaintext) == 0 && r.eof {
		return 0, io.EOF
	}
	n := copy(data, r.plaintext)
	r.plaintext = r.plaintext[n:]
	return n, nil
}

func (r *chunkReader) Close() error {
	return nil
}

func (r *chunkReader) readChunk() error {
	if r.version == 2 {
		// A v2 failure is sticky: a frame left half-read would misalign every later read.
		if r.err == nil {
			r.err = r.readChunkV2()
		}
		return r.err
	}
	return r.readChunkV1()
}

// readChunkV1 is the original v1 framing, kept verbatim so old archives decrypt exactly as before.
func (r *chunkReader) readChunkV1() error {
	var lengthBytes [4]byte
	if _, err := io.ReadFull(r.reader, lengthBytes[:]); err != nil {
		if errors.Is(err, io.EOF) {
			return io.EOF
		}
		return fmt.Errorf("reading backup encrypted chunk length: %w", err)
	}
	length := binary.BigEndian.Uint32(lengthBytes[:])
	if length == 0 || length > chunkSize+uint32(r.gcm.Overhead()) {
		return fmt.Errorf("backup encrypted chunk size is invalid")
	}

	nonce := make([]byte, nonceSize)
	if _, err := io.ReadFull(r.reader, nonce); err != nil {
		return fmt.Errorf("reading backup encrypted chunk nonce: %w", err)
	}
	ciphertext := make([]byte, int(length))
	if _, err := io.ReadFull(r.reader, ciphertext); err != nil {
		return fmt.Errorf("reading backup encrypted chunk: %w", err)
	}
	plaintext, err := r.gcm.Open(nil, nonce, ciphertext, nil)
	if err != nil {
		return fmt.Errorf("decrypting backup encrypted chunk: %w", err)
	}
	r.plaintext = plaintext
	return nil
}

// readChunkV2 reads one length|flag|nonce|ciphertext frame. It returns io.EOF only after the
// final chunk was authenticated and nothing follows it; every other end is a refusal.
func (r *chunkReader) readChunkV2() error {
	if r.final {
		return io.EOF
	}
	overhead := r.gcm.Overhead()
	var frame [4 + 1 + nonceSize]byte
	if n, err := io.ReadFull(r.reader, frame[:]); err != nil {
		if n == 0 && errors.Is(err, io.EOF) {
			return fmt.Errorf("%w: the stream ended after chunk %d without a final chunk", ErrArchiveTruncated, r.index)
		}
		return readFailure(err, "reading backup encrypted chunk frame")
	}
	length := binary.BigEndian.Uint32(frame[:4])
	flag := frame[4]
	if flag != flagMore && flag != flagFinal {
		return fmt.Errorf("%w: chunk %d has an invalid flag", ErrArchiveTampered, r.index)
	}
	if length < uint32(overhead) || length > chunkSize+uint32(overhead) ||
		(flag == flagMore && length != chunkSize+uint32(overhead)) {
		return fmt.Errorf("%w: chunk %d size is invalid", ErrArchiveTampered, r.index)
	}
	ciphertext := make([]byte, int(length))
	if _, err := io.ReadFull(r.reader, ciphertext); err != nil {
		return readFailure(err, "reading backup encrypted chunk")
	}
	plaintext, err := r.gcm.Open(nil, frame[5:], ciphertext, chunkAAD(r.digest, r.index, flag))
	if err != nil {
		return fmt.Errorf("%w: chunk %d failed authentication", ErrArchiveTampered, r.index)
	}
	r.index++
	if flag == flagFinal {
		var extra [1]byte
		n, err := io.ReadFull(r.reader, extra[:])
		if n > 0 {
			return fmt.Errorf("%w: data follows the final chunk", ErrArchiveTampered)
		}
		if err != nil && !errors.Is(err, io.EOF) {
			return fmt.Errorf("reading past the final backup chunk: %w", err)
		}
		r.final = true
	}
	r.plaintext = plaintext
	return nil
}

// readFailure classifies a short read inside a v2 frame as truncation and wraps anything else.
func readFailure(err error, what string) error {
	if errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF) {
		return fmt.Errorf("%w: %s: %w", ErrArchiveTruncated, what, io.ErrUnexpectedEOF)
	}
	return fmt.Errorf("%s: %w", what, err)
}

// KeyID returns the non-secret identifier for the active master key.
func (s *Service) KeyID() string {
	return s.keyID
}

// KeyMaterialBase64 returns the master key material for trusted in-process or
// authenticated-agent operations that need to produce compatible archives.
func (s *Service) KeyMaterialBase64() string {
	return base64.StdEncoding.EncodeToString(s.masterKey)
}

// EncryptWriter writes a v2 encrypted backup archive envelope to writer. The archive is only
// complete once Close has sealed the final chunk; without it a reader refuses it as truncated.
func (s *Service) EncryptWriter(writer io.Writer) (io.WriteCloser, Metadata, error) {
	dek := make([]byte, keyLength)
	if _, err := rand.Read(dek); err != nil {
		return nil, Metadata{}, fmt.Errorf("generating backup data key: %w", err)
	}

	wrapped, err := s.wrapDataKey(dek)
	if err != nil {
		return nil, Metadata{}, err
	}

	header, err := json.Marshal(fileHeader{
		Format:     formatV2,
		Algorithm:  Algorithm,
		KeyID:      s.keyID,
		ChunkSize:  chunkSize,
		WrappedKey: base64.StdEncoding.EncodeToString(wrapped),
	})
	if err != nil {
		return nil, Metadata{}, fmt.Errorf("encoding backup encryption header: %w", err)
	}

	if err := writeAll(writer, []byte(magicV2)); err != nil {
		return nil, Metadata{}, fmt.Errorf("writing backup encryption magic: %w", err)
	}
	if len(header) > 1<<20 {
		return nil, Metadata{}, fmt.Errorf("backup encryption header too large")
	}
	var headerLen [4]byte
	binary.BigEndian.PutUint32(headerLen[:], uint32(len(header)))
	if err := writeAll(writer, headerLen[:]); err != nil {
		return nil, Metadata{}, fmt.Errorf("writing backup encryption header length: %w", err)
	}
	if err := writeAll(writer, header); err != nil {
		return nil, Metadata{}, fmt.Errorf("writing backup encryption header: %w", err)
	}

	block, err := aes.NewCipher(dek)
	if err != nil {
		return nil, Metadata{}, fmt.Errorf("creating backup archive cipher: %w", err)
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, Metadata{}, fmt.Errorf("creating backup archive AEAD: %w", err)
	}

	return &chunkWriter{
		writer: writer,
		gcm:    gcm,
		buffer: make([]byte, 0, chunkSize),
		digest: headerDigest([]byte(magicV2), headerLen[:], header),
	}, Metadata{Algorithm: Algorithm, KeyID: s.keyID}, nil
}

func (s *Service) wrapDataKey(dek []byte) ([]byte, error) {
	block, err := aes.NewCipher(s.masterKey)
	if err != nil {
		return nil, fmt.Errorf("creating backup key wrap cipher: %w", err)
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, fmt.Errorf("creating backup key wrap AEAD: %w", err)
	}
	nonce := make([]byte, nonceSize)
	if _, err := rand.Read(nonce); err != nil {
		return nil, fmt.Errorf("generating backup key wrap nonce: %w", err)
	}
	return gcm.Seal(nonce, nonce, dek, []byte(s.keyID)), nil
}

// chunkWriter holds a full buffer back until more data arrives, because only Close knows
// which chunk is the last one and that chunk must be sealed with the final flag.
type chunkWriter struct {
	writer io.Writer
	gcm    cipher.AEAD
	buffer []byte
	closed bool
	digest [sha256.Size]byte
	index  uint64
}

func (w *chunkWriter) Write(data []byte) (int, error) {
	if w.closed {
		return 0, fmt.Errorf("backup encryption writer is closed")
	}

	written := 0
	for len(data) > 0 {
		if len(w.buffer) == chunkSize {
			if err := w.flush(flagMore); err != nil {
				return written, err
			}
		}
		available := min(chunkSize-len(w.buffer), len(data))
		w.buffer = append(w.buffer, data[:available]...)
		data = data[available:]
		written += available
	}
	return written, nil
}

func (w *chunkWriter) Close() error {
	if w.closed {
		return nil
	}
	w.closed = true
	return w.flush(flagFinal)
}

func (w *chunkWriter) flush(flag byte) error {
	var frame [4 + 1 + nonceSize]byte
	if _, err := rand.Read(frame[5:]); err != nil {
		return fmt.Errorf("generating backup chunk nonce: %w", err)
	}
	ciphertext := w.gcm.Seal(nil, frame[5:], w.buffer, chunkAAD(w.digest, w.index, flag))
	binary.BigEndian.PutUint32(frame[:4], uint32(len(ciphertext))) //nolint:gosec // bounded by chunkSize plus the GCM tag
	frame[4] = flag
	if err := writeAll(w.writer, frame[:]); err != nil {
		return fmt.Errorf("writing backup encrypted chunk frame: %w", err)
	}
	if err := writeAll(w.writer, ciphertext); err != nil {
		return fmt.Errorf("writing backup encrypted chunk: %w", err)
	}
	w.buffer = w.buffer[:0]
	w.index++
	return nil
}

func writeAll(writer io.Writer, data []byte) error {
	for len(data) > 0 {
		n, err := writer.Write(data)
		if err != nil {
			return err
		}
		if n == 0 {
			return io.ErrUnexpectedEOF
		}
		data = data[n:]
	}
	return nil
}

func parseKey(data []byte) ([]byte, error) {
	trimmed := strings.TrimSpace(string(data))
	if decoded, err := base64.StdEncoding.DecodeString(trimmed); err == nil && len(decoded) == keyLength {
		return decoded, nil
	}
	if decoded, err := hex.DecodeString(trimmed); err == nil && len(decoded) == keyLength {
		return decoded, nil
	}
	if len(data) == keyLength {
		return append([]byte(nil), data...), nil
	}
	if len([]byte(trimmed)) == keyLength {
		return []byte(trimmed), nil
	}
	return nil, fmt.Errorf("backup encryption key must be 32 raw bytes, 64 hex characters, or base64-encoded 32 bytes")
}
