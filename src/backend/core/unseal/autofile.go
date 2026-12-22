// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package unseal

import (
	"encoding/base64"
	"errors"
	"strings"
)

const (
	autoFilePrefix  = "mcharbor-unseal"
	autoFileVersion = "v1"
	maxAutoFileSize = 512
)

// ErrMalformedAutoUnsealFile refuses an auto-unseal file that is not one well-formed line; the
// error never repeats the content, since the content is a key.
var ErrMalformedAutoUnsealFile = errors.New("unseal: auto-unseal file is malformed")

// AutoUnsealFile is the parsed content of one auto-unseal file: which seal and envelope it opens,
// and the 32-byte key that opens it.
type AutoUnsealFile struct {
	SealID     string
	EnvelopeID string
	Key        []byte
}

// FormatAutoUnsealFile renders "mcharbor-unseal:v1:<sealId>:<envelopeId>:<base64url key>\n".
func FormatAutoUnsealFile(sealID, envelopeID string, key []byte) (string, error) {
	if !validID(sealID) || !validID(envelopeID) || len(key) != keyLength {
		return "", ErrMalformedAutoUnsealFile
	}
	return strings.Join([]string{autoFilePrefix, autoFileVersion, sealID, envelopeID,
		base64.RawURLEncoding.EncodeToString(key)}, ":") + "\n", nil
}

// ParseAutoUnsealFile reads one file's content: exactly one line, with an optional trailing newline
// (LF or CRLF), and nothing else.
func ParseAutoUnsealFile(data []byte) (AutoUnsealFile, error) {
	if len(data) > maxAutoFileSize {
		return AutoUnsealFile{}, ErrMalformedAutoUnsealFile
	}
	line := string(data)
	if trimmed, ok := strings.CutSuffix(line, "\r\n"); ok {
		line = trimmed
	} else {
		line = strings.TrimSuffix(line, "\n")
	}
	if strings.ContainsAny(line, "\r\n \t") {
		return AutoUnsealFile{}, ErrMalformedAutoUnsealFile
	}
	parts := strings.Split(line, ":")
	if len(parts) != 5 || parts[0] != autoFilePrefix || parts[1] != autoFileVersion ||
		!validID(parts[2]) || !validID(parts[3]) {
		return AutoUnsealFile{}, ErrMalformedAutoUnsealFile
	}
	key, err := base64.RawURLEncoding.Strict().DecodeString(parts[4])
	if err != nil || len(key) != keyLength {
		clear(key)
		return AutoUnsealFile{}, ErrMalformedAutoUnsealFile
	}
	return AutoUnsealFile{SealID: parts[2], EnvelopeID: parts[3], Key: key}, nil
}
