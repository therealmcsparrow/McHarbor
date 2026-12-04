// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package backupcrypto

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"io"
)

// legacyEncryptWriterV1 is the pre-v2 EncryptWriter, copied verbatim apart from its name, so the
// tests can still produce multi-chunk v1 archives exactly as shipped builds wrote them.
func (s *Service) legacyEncryptWriterV1(writer io.Writer) (io.WriteCloser, error) {
	dek := make([]byte, keyLength)
	if _, err := rand.Read(dek); err != nil {
		return nil, fmt.Errorf("generating backup data key: %w", err)
	}
	wrapped, err := s.wrapDataKey(dek)
	if err != nil {
		return nil, err
	}
	header, err := json.Marshal(fileHeader{
		Format:     "mcharbor.container.backup.encrypted.v1",
		Algorithm:  Algorithm,
		KeyID:      s.keyID,
		ChunkSize:  chunkSize,
		WrappedKey: base64.StdEncoding.EncodeToString(wrapped),
	})
	if err != nil {
		return nil, fmt.Errorf("encoding backup encryption header: %w", err)
	}
	if err := writeAll(writer, []byte("MCBKPENC1\n")); err != nil {
		return nil, err
	}
	var headerLen [4]byte
	binary.BigEndian.PutUint32(headerLen[:], uint32(len(header))) //nolint:gosec // test fixture header is a few hundred bytes
	if err := writeAll(writer, headerLen[:]); err != nil {
		return nil, err
	}
	if err := writeAll(writer, header); err != nil {
		return nil, err
	}
	block, err := aes.NewCipher(dek)
	if err != nil {
		return nil, err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	return &legacyChunkWriter{writer: writer, gcm: gcm, buffer: make([]byte, 0, chunkSize)}, nil
}

type legacyChunkWriter struct {
	writer io.Writer
	gcm    cipher.AEAD
	buffer []byte
	closed bool
}

func (w *legacyChunkWriter) Write(data []byte) (int, error) {
	written := 0
	for len(data) > 0 {
		available := min(chunkSize-len(w.buffer), len(data))
		w.buffer = append(w.buffer, data[:available]...)
		data = data[available:]
		written += available
		if len(w.buffer) == chunkSize {
			if err := w.flush(); err != nil {
				return written, err
			}
		}
	}
	return written, nil
}

func (w *legacyChunkWriter) Close() error {
	if w.closed {
		return nil
	}
	w.closed = true
	if len(w.buffer) == 0 {
		return nil
	}
	return w.flush()
}

func (w *legacyChunkWriter) flush() error {
	nonce := make([]byte, nonceSize)
	if _, err := rand.Read(nonce); err != nil {
		return err
	}
	ciphertext := w.gcm.Seal(nil, nonce, w.buffer, nil)
	var length [4]byte
	binary.BigEndian.PutUint32(length[:], uint32(len(ciphertext))) //nolint:gosec // bounded by chunkSize plus the GCM tag
	if err := writeAll(w.writer, length[:]); err != nil {
		return err
	}
	if err := writeAll(w.writer, nonce); err != nil {
		return err
	}
	if err := writeAll(w.writer, ciphertext); err != nil {
		return err
	}
	w.buffer = w.buffer[:0]
	return nil
}
