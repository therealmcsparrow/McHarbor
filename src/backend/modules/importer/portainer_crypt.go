// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package importer

import (
	"bufio"
	"bytes"
	"crypto/aes"
	"crypto/cipher"
	"crypto/pbkdf2"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"

	"golang.org/x/crypto/argon2"
	"golang.org/x/crypto/scrypt"
)

// Portainer's backup encryption, as its api/crypto/aes.go writes it. Three formats exist: the
// default AES-256-GCM with Argon2id, a FIPS variant with PBKDF2, and the legacy unauthenticated
// AES-256-OFB with scrypt, where a wrong password is only noticed when gzip fails.
const (
	gcmHeader        = "AES256-GCM"
	gcmFIPSHeader    = "FIPS-AES256-GCM"
	gcmBlockSize     = 1 << 20
	gcmFIPSBlockSize = 16 << 20
	gcmSaltSize      = 16
	fipsSaltSize     = 32
	fipsIterations   = 600_000
)

// backupFormat names what a backup file starts with.
type backupFormat int

const (
	formatPlain backupFormat = iota
	formatGCM
	formatFIPS
	formatLegacy
)

// sniffBackup reads the format from the first bytes without consuming them.
func sniffBackup(br *bufio.Reader) backupFormat {
	// A short file returns an error with the bytes it has; it is judged by those bytes.
	head, err := br.Peek(len(gcmFIPSHeader))
	if err != nil && len(head) == 0 {
		return formatLegacy
	}
	switch {
	case bytes.HasPrefix(head, []byte(gcmFIPSHeader)):
		return formatFIPS
	case bytes.HasPrefix(head, []byte(gcmHeader)):
		return formatGCM
	case len(head) >= 2 && head[0] == 0x1f && head[1] == 0x8b:
		return formatPlain
	}
	return formatLegacy
}

// decryptBackup returns the gzip stream inside a backup file. The password is used once and
// held only by the returned reader's key schedule.
func decryptBackup(r io.Reader, password string) (io.Reader, backupFormat, error) {
	br := bufio.NewReaderSize(r, 64<<10)
	format := sniffBackup(br)
	if format == formatPlain {
		return br, format, nil
	}
	if password == "" {
		return nil, format, ErrPasswordRequired
	}
	switch format {
	case formatGCM:
		rd, err := newGCMReader(br, []byte(password), false)
		return rd, format, err
	case formatFIPS:
		rd, err := newGCMReader(br, []byte(password), true)
		return rd, format, err
	}
	key, err := scrypt.Key([]byte(password), nil, 32768, 8, 1, 32)
	if err != nil {
		return nil, format, fmt.Errorf("deriving the legacy key: %w", err)
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, format, fmt.Errorf("legacy cipher: %w", err)
	}
	return &ofbReader{r: br, block: block, stream: make([]byte, aes.BlockSize), used: aes.BlockSize}, format, nil
}

// ofbReader is AES-OFB with a zero IV, written out because the standard library deprecates the
// mode; it only ever decrypts Portainer's legacy backups.
type ofbReader struct {
	r      io.Reader
	block  cipher.Block
	stream []byte
	used   int
}

// Read XORs the keystream into what the source gives.
func (o *ofbReader) Read(p []byte) (int, error) {
	n, err := o.r.Read(p)
	for i := 0; i < n; i++ {
		if o.used == len(o.stream) {
			o.block.Encrypt(o.stream, o.stream)
			o.used = 0
		}
		p[i] ^= o.stream[o.used]
		o.used++
	}
	return n, err
}

// gcmReader decrypts Portainer's block-wise GCM stream. The default format carries one nonce
// that is incremented per block; the FIPS format prefixes every block with its own nonce.
type gcmReader struct {
	r     io.Reader
	aead  cipher.AEAD
	nonce []byte
	fips  bool
	chunk []byte
	out   []byte
	first bool
	done  bool
}

// newGCMReader reads the header and salt, derives the key and checks nothing yet: the first
// block's authentication is the password check.
func newGCMReader(r io.Reader, password []byte, fips bool) (*gcmReader, error) {
	header, saltSize, blockSize := gcmHeader, gcmSaltSize, gcmBlockSize
	if fips {
		header, saltSize, blockSize = gcmFIPSHeader, fipsSaltSize, gcmFIPSBlockSize
	}
	pre := make([]byte, len(header)+saltSize)
	if _, err := io.ReadFull(r, pre); err != nil {
		return nil, fmt.Errorf("%w: %w", ErrArchiveCorrupt, err)
	}
	salt := pre[len(header):]
	var key []byte
	if fips {
		k, err := pbkdf2.Key(sha256.New, string(password), salt, fipsIterations, 32)
		if err != nil {
			return nil, fmt.Errorf("deriving the backup key: %w", err)
		}
		key = k
	} else {
		key = argon2.IDKey(password, salt, 3, 12*1024, 1, 32)
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, fmt.Errorf("backup cipher: %w", err)
	}
	g := &gcmReader{r: r, fips: fips, first: true}
	if fips {
		g.aead, err = cipher.NewGCMWithRandomNonce(block)
		g.chunk = make([]byte, blockSize+12+16)
	} else {
		g.aead, err = cipher.NewGCM(block)
		g.nonce = make([]byte, 12)
		g.chunk = make([]byte, blockSize+16)
		if err == nil {
			if _, rerr := io.ReadFull(r, g.nonce); rerr != nil {
				return nil, fmt.Errorf("%w: %w", ErrArchiveCorrupt, rerr)
			}
		}
	}
	if err != nil {
		return nil, fmt.Errorf("backup cipher: %w", err)
	}
	return g, nil
}

// Read serves decrypted bytes, opening one block at a time.
func (g *gcmReader) Read(p []byte) (int, error) {
	for len(g.out) == 0 {
		if g.done {
			return 0, io.EOF
		}
		if err := g.next(); err != nil {
			return 0, err
		}
	}
	n := copy(p, g.out)
	g.out = g.out[n:]
	return n, nil
}

// next reads and opens one block; a failure on the first block means a wrong password.
func (g *gcmReader) next() error {
	n, err := io.ReadFull(g.r, g.chunk)
	if errors.Is(err, io.EOF) {
		g.done = true
		if g.first {
			return ErrArchiveCorrupt
		}
		return nil
	}
	if errors.Is(err, io.ErrUnexpectedEOF) {
		g.done = true
	} else if err != nil {
		return fmt.Errorf("%w: %w", ErrArchiveCorrupt, err)
	}
	var plain []byte
	var oerr error
	if g.fips {
		plain, oerr = g.aead.Open(nil, nil, g.chunk[:n], nil)
	} else {
		plain, oerr = g.aead.Open(nil, g.nonce, g.chunk[:n], nil)
		incrementNonce(g.nonce)
	}
	if oerr != nil {
		if g.first {
			return ErrWrongPassword
		}
		return fmt.Errorf("%w: a block failed authentication", ErrArchiveCorrupt)
	}
	g.first = false
	g.out = plain
	return nil
}

// incrementNonce adds one to the nonce as a big-endian number, as Portainer's Nonce.Increment does.
func incrementNonce(n []byte) {
	for i := len(n) - 1; i >= 0; i-- {
		n[i]++
		if n[i] != 0 {
			return
		}
	}
}

// storeKeys are the keys a Portainer secret file can stand for. Portainer hashes the file's raw
// bytes (loadEncryptionSecretKey, api/cmd/portainer/main.go), so the content as given is the
// exact key; the trimmed forms only forgive a pasted file that gained or lost its final newline.
// Each is checked by GCM authentication, so trying all of them guesses nothing.
func storeKeys(secret string) [][]byte {
	trimmed := bytes.TrimRight([]byte(secret), " \t\r\n")
	var keys [][]byte
	seen := map[string]bool{}
	for _, candidate := range [][]byte{[]byte(secret), trimmed, append(append([]byte(nil), trimmed...), '\n')} {
		if seen[string(candidate)] {
			continue
		}
		seen[string(candidate)] = true
		k := sha256.Sum256(candidate)
		keys = append(keys, k[:])
	}
	return keys
}

// openStoreValue decrypts one value of an encrypted Portainer store: nonce, then ciphertext.
func openStoreValue(aead cipher.AEAD, v []byte) ([]byte, error) {
	if len(v) < aead.NonceSize()+aead.Overhead() {
		return nil, ErrWrongSecretKey
	}
	plain, err := aead.Open(nil, v[:aead.NonceSize()], v[aead.NonceSize():], nil)
	if err != nil {
		return nil, ErrWrongSecretKey
	}
	return plain, nil
}
