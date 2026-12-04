// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package main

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
	"strings"
)

// The agent keeps its own copy of the host's core/backupcrypto envelope because it is a separate
// module. It writes format v2 (STREAM-style: each chunk's AAD binds the header digest, the chunk
// index and a final flag) and reads v1 and v2, byte-compatible with the host in both directions.
const (
	backupCryptoAlgorithm = "AES-256-GCM-CHUNKED"
	backupCryptoKeyLength = 32
	backupCryptoNonceSize = 12
	backupCryptoChunkSize = 1 << 20
	backupCryptoMagicPfx  = "MCBKPENC"
	backupCryptoMagic     = backupCryptoMagicPfx + "1\n"
	backupCryptoMagicV2   = backupCryptoMagicPfx + "2\n"
	backupCryptoFormatV2  = "mcharbor.container.backup.encrypted.v2"

	backupFlagMore  byte = 0
	backupFlagFinal byte = 1
)

var (
	errBackupArchiveTampered  = errors.New("encrypted backup archive was altered or damaged")
	errBackupArchiveTruncated = errors.New("encrypted backup archive is incomplete")
)

type backupCryptoService struct {
	masterKey []byte
	keyID     string
}

type backupCryptoMetadata struct {
	Algorithm string
	KeyID     string
}

type backupCryptoFileHeader struct {
	Format     string `json:"format"`
	Algorithm  string `json:"algorithm"`
	KeyID      string `json:"keyId"`
	ChunkSize  int    `json:"chunkSize"`
	WrappedKey string `json:"wrappedKey"`
}

func newBackupCryptoFromKeyMaterial(value string) (*backupCryptoService, error) {
	key, err := parseBackupKey([]byte(value))
	if err != nil {
		return nil, err
	}
	sum := sha256.Sum256(key)
	return &backupCryptoService{masterKey: key, keyID: "sha256:" + hex.EncodeToString(sum[:8])}, nil
}

func (s *backupCryptoService) EncryptWriter(writer io.Writer) (io.WriteCloser, backupCryptoMetadata, error) {
	dek := make([]byte, backupCryptoKeyLength)
	if _, err := rand.Read(dek); err != nil {
		return nil, backupCryptoMetadata{}, fmt.Errorf("generating backup data key: %w", err)
	}
	wrapped, err := s.wrapDataKey(dek)
	if err != nil {
		return nil, backupCryptoMetadata{}, err
	}
	header, err := json.Marshal(backupCryptoFileHeader{
		Format:     backupCryptoFormatV2,
		Algorithm:  backupCryptoAlgorithm,
		KeyID:      s.keyID,
		ChunkSize:  backupCryptoChunkSize,
		WrappedKey: base64.StdEncoding.EncodeToString(wrapped),
	})
	if err != nil {
		return nil, backupCryptoMetadata{}, fmt.Errorf("encoding backup encryption header: %w", err)
	}
	if err := backupWriteAll(writer, []byte(backupCryptoMagicV2)); err != nil {
		return nil, backupCryptoMetadata{}, fmt.Errorf("writing backup encryption magic: %w", err)
	}
	if len(header) > 1<<20 {
		return nil, backupCryptoMetadata{}, fmt.Errorf("backup encryption header too large")
	}
	var headerLen [4]byte
	binary.BigEndian.PutUint32(headerLen[:], uint32(len(header))) //nolint:gosec // capped at 1 MiB above
	if err := backupWriteAll(writer, headerLen[:]); err != nil {
		return nil, backupCryptoMetadata{}, fmt.Errorf("writing backup encryption header length: %w", err)
	}
	if err := backupWriteAll(writer, header); err != nil {
		return nil, backupCryptoMetadata{}, fmt.Errorf("writing backup encryption header: %w", err)
	}
	block, err := aes.NewCipher(dek)
	if err != nil {
		return nil, backupCryptoMetadata{}, fmt.Errorf("creating backup archive cipher: %w", err)
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, backupCryptoMetadata{}, fmt.Errorf("creating backup archive AEAD: %w", err)
	}
	return &backupChunkWriter{
		writer: writer,
		gcm:    gcm,
		buffer: make([]byte, 0, backupCryptoChunkSize),
		digest: backupHeaderDigest([]byte(backupCryptoMagicV2), headerLen[:], header),
	}, backupCryptoMetadata{Algorithm: backupCryptoAlgorithm, KeyID: s.keyID}, nil
}

func (s *backupCryptoService) DecryptReader(reader io.Reader) (io.ReadCloser, error) {
	header, version, digest, err := readBackupCryptoHeader(reader)
	if err != nil {
		return nil, err
	}
	if header.Algorithm != backupCryptoAlgorithm {
		if version == 2 {
			return nil, fmt.Errorf("%w: unsupported backup encryption algorithm", errBackupArchiveTampered)
		}
		return nil, fmt.Errorf("unsupported backup encryption algorithm")
	}
	if header.KeyID != s.keyID {
		return nil, fmt.Errorf("backup encryption key does not match archive key id")
	}
	dek, err := s.unwrapDataKey(header)
	if err != nil {
		if version == 2 {
			return nil, fmt.Errorf("%w: %w", errBackupArchiveTampered, err)
		}
		return nil, err
	}
	block, err := aes.NewCipher(dek)
	if err != nil {
		return nil, fmt.Errorf("creating backup archive cipher: %w", err)
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, fmt.Errorf("creating backup archive AEAD: %w", err)
	}
	return &backupChunkReader{reader: reader, gcm: gcm, version: version, digest: digest}, nil
}

func (s *backupCryptoService) wrapDataKey(dek []byte) ([]byte, error) {
	block, err := aes.NewCipher(s.masterKey)
	if err != nil {
		return nil, fmt.Errorf("creating backup key wrap cipher: %w", err)
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, fmt.Errorf("creating backup key wrap AEAD: %w", err)
	}
	nonce := make([]byte, backupCryptoNonceSize)
	if _, err := rand.Read(nonce); err != nil {
		return nil, fmt.Errorf("generating backup key wrap nonce: %w", err)
	}
	return gcm.Seal(nonce, nonce, dek, []byte(s.keyID)), nil
}

func (s *backupCryptoService) unwrapDataKey(header backupCryptoFileHeader) ([]byte, error) {
	wrapped, err := base64.StdEncoding.DecodeString(header.WrappedKey)
	if err != nil {
		return nil, fmt.Errorf("decoding wrapped backup key: %w", err)
	}
	if len(wrapped) <= backupCryptoNonceSize {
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
	dek, err := gcm.Open(nil, wrapped[:backupCryptoNonceSize], wrapped[backupCryptoNonceSize:], []byte(header.KeyID))
	if err != nil {
		return nil, fmt.Errorf("unwrapping backup data key: %w", err)
	}
	return dek, nil
}

// backupChunkWriter holds a full buffer back until more data arrives, because only Close knows
// which chunk is the last one and that chunk must be sealed with the final flag.
type backupChunkWriter struct {
	writer io.Writer
	gcm    cipher.AEAD
	buffer []byte
	closed bool
	digest [sha256.Size]byte
	index  uint64
}

func (w *backupChunkWriter) Write(data []byte) (int, error) {
	if w.closed {
		return 0, fmt.Errorf("backup encryption writer is closed")
	}
	written := 0
	for len(data) > 0 {
		if len(w.buffer) == backupCryptoChunkSize {
			if err := w.flush(backupFlagMore); err != nil {
				return written, err
			}
		}
		available := min(backupCryptoChunkSize-len(w.buffer), len(data))
		w.buffer = append(w.buffer, data[:available]...)
		data = data[available:]
		written += available
	}
	return written, nil
}

func (w *backupChunkWriter) Close() error {
	if w.closed {
		return nil
	}
	w.closed = true
	return w.flush(backupFlagFinal)
}

func (w *backupChunkWriter) flush(flag byte) error {
	var frame [4 + 1 + backupCryptoNonceSize]byte
	if _, err := rand.Read(frame[5:]); err != nil {
		return fmt.Errorf("generating backup chunk nonce: %w", err)
	}
	ciphertext := w.gcm.Seal(nil, frame[5:], w.buffer, backupChunkAAD(w.digest, w.index, flag))
	binary.BigEndian.PutUint32(frame[:4], uint32(len(ciphertext))) //nolint:gosec // bounded by the chunk size plus the GCM tag
	frame[4] = flag
	if err := backupWriteAll(w.writer, frame[:]); err != nil {
		return fmt.Errorf("writing backup encrypted chunk frame: %w", err)
	}
	if err := backupWriteAll(w.writer, ciphertext); err != nil {
		return fmt.Errorf("writing backup encrypted chunk: %w", err)
	}
	w.buffer = w.buffer[:0]
	w.index++
	return nil
}

type backupChunkReader struct {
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

func (r *backupChunkReader) Read(data []byte) (int, error) {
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

func (r *backupChunkReader) Close() error {
	return nil
}

func (r *backupChunkReader) readChunk() error {
	if r.version == 2 {
		// A v2 failure is sticky: a frame left half-read would misalign every later read.
		if r.err == nil {
			r.err = r.readChunkV2()
		}
		return r.err
	}
	var lengthBytes [4]byte
	if _, err := io.ReadFull(r.reader, lengthBytes[:]); err != nil {
		if errors.Is(err, io.EOF) {
			return io.EOF
		}
		return fmt.Errorf("reading backup encrypted chunk length: %w", err)
	}
	length := binary.BigEndian.Uint32(lengthBytes[:])
	if length == 0 || length > backupCryptoChunkSize+uint32(r.gcm.Overhead()) {
		return fmt.Errorf("backup encrypted chunk size is invalid")
	}
	nonce := make([]byte, backupCryptoNonceSize)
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
func (r *backupChunkReader) readChunkV2() error {
	if r.final {
		return io.EOF
	}
	overhead := uint32(r.gcm.Overhead()) //nolint:gosec // the GCM tag size, 16
	var frame [4 + 1 + backupCryptoNonceSize]byte
	if n, err := io.ReadFull(r.reader, frame[:]); err != nil {
		if n == 0 && errors.Is(err, io.EOF) {
			return fmt.Errorf("%w: the stream ended after chunk %d without a final chunk", errBackupArchiveTruncated, r.index)
		}
		return backupReadFailure(err, "reading backup encrypted chunk frame")
	}
	length := binary.BigEndian.Uint32(frame[:4])
	flag := frame[4]
	if flag != backupFlagMore && flag != backupFlagFinal {
		return fmt.Errorf("%w: chunk %d has an invalid flag", errBackupArchiveTampered, r.index)
	}
	if length < overhead || length > backupCryptoChunkSize+overhead ||
		(flag == backupFlagMore && length != backupCryptoChunkSize+overhead) {
		return fmt.Errorf("%w: chunk %d size is invalid", errBackupArchiveTampered, r.index)
	}
	ciphertext := make([]byte, int(length))
	if _, err := io.ReadFull(r.reader, ciphertext); err != nil {
		return backupReadFailure(err, "reading backup encrypted chunk")
	}
	plaintext, err := r.gcm.Open(nil, frame[5:], ciphertext, backupChunkAAD(r.digest, r.index, flag))
	if err != nil {
		return fmt.Errorf("%w: chunk %d failed authentication", errBackupArchiveTampered, r.index)
	}
	r.index++
	if flag == backupFlagFinal {
		var extra [1]byte
		n, err := io.ReadFull(r.reader, extra[:])
		if n > 0 {
			return fmt.Errorf("%w: data follows the final chunk", errBackupArchiveTampered)
		}
		if err != nil && !errors.Is(err, io.EOF) {
			return fmt.Errorf("reading past the final backup chunk: %w", err)
		}
		r.final = true
	}
	r.plaintext = plaintext
	return nil
}

// backupReadFailure classifies a short read inside a v2 frame as truncation and wraps anything else.
func backupReadFailure(err error, what string) error {
	if errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF) {
		return fmt.Errorf("%w: %s: %w", errBackupArchiveTruncated, what, io.ErrUnexpectedEOF)
	}
	return fmt.Errorf("%s: %w", what, err)
}

// backupHeaderDigest hashes the header exactly as it sits on disk, magic and version byte
// included, so a downgrade or any header edit changes every chunk's AAD.
func backupHeaderDigest(magic, length, header []byte) [sha256.Size]byte {
	raw := make([]byte, 0, len(magic)+len(length)+len(header))
	raw = append(append(append(raw, magic...), length...), header...)
	return sha256.Sum256(raw)
}

// backupChunkAAD is the v2 additional data: header digest, big-endian chunk index, final flag.
func backupChunkAAD(digest [sha256.Size]byte, index uint64, flag byte) []byte {
	aad := make([]byte, 0, sha256.Size+8+1)
	aad = append(aad, digest[:]...)
	aad = binary.BigEndian.AppendUint64(aad, index)
	return append(aad, flag)
}

func readBackupCryptoHeader(reader io.Reader) (backupCryptoFileHeader, int, [sha256.Size]byte, error) {
	var none [sha256.Size]byte
	var prefix [len(backupCryptoMagic)]byte
	if _, err := io.ReadFull(reader, prefix[:]); err != nil {
		return backupCryptoFileHeader{}, 0, none, fmt.Errorf("reading backup encryption magic: %w", err)
	}
	version := 0
	switch string(prefix[:]) {
	case backupCryptoMagic:
		version = 1
	case backupCryptoMagicV2:
		version = 2
	default:
		return backupCryptoFileHeader{}, 0, none, fmt.Errorf("backup archive is not an encrypted mcharbor backup")
	}
	var headerLenBytes [4]byte
	if _, err := io.ReadFull(reader, headerLenBytes[:]); err != nil {
		return backupCryptoFileHeader{}, 0, none, fmt.Errorf("reading backup encryption header length: %w", err)
	}
	headerLen := binary.BigEndian.Uint32(headerLenBytes[:])
	if headerLen == 0 || headerLen > 1<<20 {
		return backupCryptoFileHeader{}, 0, none, fmt.Errorf("backup encryption header size is invalid")
	}
	headerBytes := make([]byte, int(headerLen))
	if _, err := io.ReadFull(reader, headerBytes); err != nil {
		return backupCryptoFileHeader{}, 0, none, fmt.Errorf("reading backup encryption header: %w", err)
	}
	var header backupCryptoFileHeader
	if err := json.Unmarshal(headerBytes, &header); err != nil {
		if version == 2 {
			return backupCryptoFileHeader{}, 0, none, fmt.Errorf("%w: decoding backup encryption header: %w", errBackupArchiveTampered, err)
		}
		return backupCryptoFileHeader{}, 0, none, fmt.Errorf("decoding backup encryption header: %w", err)
	}
	switch {
	case version == 1 && header.Format == backupCryptoFormatV2:
		return backupCryptoFileHeader{}, 0, none, fmt.Errorf("%w: a v2 archive carries a v1 version byte", errBackupArchiveTampered)
	case version == 2 && header.Format != backupCryptoFormatV2:
		return backupCryptoFileHeader{}, 0, none, fmt.Errorf("%w: header format does not match the version byte", errBackupArchiveTampered)
	case version == 2 && header.ChunkSize != backupCryptoChunkSize:
		return backupCryptoFileHeader{}, 0, none, fmt.Errorf("%w: header chunk size is invalid", errBackupArchiveTampered)
	}
	return header, version, backupHeaderDigest(prefix[:], headerLenBytes[:], headerBytes), nil
}

func backupWriteAll(writer io.Writer, data []byte) error {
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

func parseBackupKey(data []byte) ([]byte, error) {
	trimmed := strings.TrimSpace(string(data))
	if decoded, err := base64.StdEncoding.DecodeString(trimmed); err == nil && len(decoded) == backupCryptoKeyLength {
		return decoded, nil
	}
	if decoded, err := hex.DecodeString(trimmed); err == nil && len(decoded) == backupCryptoKeyLength {
		return decoded, nil
	}
	if len(data) == backupCryptoKeyLength {
		return append([]byte(nil), data...), nil
	}
	if len([]byte(trimmed)) == backupCryptoKeyLength {
		return []byte(trimmed), nil
	}
	return nil, fmt.Errorf("backup encryption key must be 32 raw bytes, 64 hex characters, or base64-encoded 32 bytes")
}
