// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package main

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"strings"
)

// Bitwarden Secrets Manager encrypts every value client-side. This file holds the three pieces
// a reader needs: the access-token key derivation, and type-2 EncString decryption
// (AES-256-CBC with an HMAC-SHA256 over iv||ciphertext).

var errCrypto = errors.New("bitwarden: cannot decrypt")

// symmetricKey is a 64-byte Bitwarden key split into its encryption and MAC halves.
type symmetricKey struct {
	enc []byte
	mac []byte
}

func keyFrom64(b []byte) (symmetricKey, error) {
	if len(b) != 64 {
		return symmetricKey{}, errCrypto
	}
	return symmetricKey{enc: b[:32], mac: b[32:]}, nil
}

// accessTokenKey derives the key an access token's encrypted payload is sealed with: an HMAC of
// the token's 16-byte secret under "bitwarden-accesstoken", expanded with HKDF-SHA256 to 64 bytes.
func accessTokenKey(secret []byte) (symmetricKey, error) {
	if len(secret) != 16 {
		return symmetricKey{}, errCrypto
	}
	m := hmac.New(sha256.New, []byte("bitwarden-accesstoken"))
	m.Write(secret)
	return keyFrom64(hkdfExpand(m.Sum(nil), []byte("sm-access-token"), 64))
}

// hkdfExpand is RFC 5869 HKDF-Expand with SHA-256, written out so the plugin needs no module.
func hkdfExpand(prk, info []byte, length int) []byte {
	var out, prev []byte
	for counter := byte(1); len(out) < length; counter++ {
		m := hmac.New(sha256.New, prk)
		m.Write(prev)
		m.Write(info)
		m.Write([]byte{counter})
		prev = m.Sum(nil)
		out = append(out, prev...)
	}
	return out[:length]
}

// decryptEncString opens a "2.<iv>|<ct>|<mac>" EncString. The MAC is checked in constant time
// before anything is decrypted, so a tampered value is refused rather than half-read.
func decryptEncString(s string, key symmetricKey) ([]byte, error) {
	kind, rest, ok := strings.Cut(s, ".")
	if !ok || kind != "2" {
		return nil, errCrypto
	}
	parts := strings.Split(rest, "|")
	if len(parts) != 3 {
		return nil, errCrypto
	}
	iv, err1 := base64.StdEncoding.DecodeString(parts[0])
	ct, err2 := base64.StdEncoding.DecodeString(parts[1])
	mac, err3 := base64.StdEncoding.DecodeString(parts[2])
	if err1 != nil || err2 != nil || err3 != nil || len(iv) != aes.BlockSize || len(ct) == 0 || len(ct)%aes.BlockSize != 0 {
		return nil, errCrypto
	}
	m := hmac.New(sha256.New, key.mac)
	m.Write(iv)
	m.Write(ct)
	if !hmac.Equal(m.Sum(nil), mac) {
		return nil, errCrypto
	}
	block, err := aes.NewCipher(key.enc)
	if err != nil {
		return nil, errCrypto
	}
	plain := make([]byte, len(ct))
	cipher.NewCBCDecrypter(block, iv).CryptBlocks(plain, ct)
	pad := int(plain[len(plain)-1])
	if pad == 0 || pad > aes.BlockSize || pad > len(plain) {
		return nil, errCrypto
	}
	for _, b := range plain[len(plain)-pad:] {
		if int(b) != pad {
			return nil, errCrypto
		}
	}
	return plain[:len(plain)-pad], nil
}
