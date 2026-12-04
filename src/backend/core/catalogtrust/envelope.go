// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

// Package catalogtrust verifies the official plugin catalog: a root trust list walked version by
// version, a release-signed snapshot of index.json and a timestamp-signed freshness statement, so a
// host refuses stale, rolled-back or foreign catalog copies. Stdlib only, and not plugin-linked.
//
// Layer: prims.
package catalogtrust

import (
	"bytes"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strconv"
)

// Payload types: each envelope names one, so a signature over one kind never verifies as another.
const (
	RootPayloadType      = "application/vnd.mcharbor.catalog.root+json"
	SnapshotPayloadType  = "application/vnd.mcharbor.catalog.snapshot+json"
	TimestampPayloadType = "application/vnd.mcharbor.catalog.timestamp+json"
)

// MaxMetadataBytes caps one root, snapshot or timestamp document; real ones are a few KiB.
const MaxMetadataBytes = 1 << 20

// Envelope is the DSSE wire shape of every metadata file.
type Envelope struct {
	PayloadType string      `json:"payloadType"`
	Payload     string      `json:"payload"`
	Signatures  []Signature `json:"signatures"`
}

// Signature is one DSSE signature; KeyID is the hex sha256 of the raw ed25519 public key.
type Signature struct {
	KeyID string `json:"keyid"`
	Sig   string `json:"sig"`
}

// PAE is the DSSE pre-authentication encoding, the exact bytes every metadata signature covers,
// so no canonical JSON is needed and the "DSSEv1 " prefix keeps it apart from raw tarball signatures.
func PAE(payloadType string, payload []byte) []byte {
	var b bytes.Buffer
	b.WriteString("DSSEv1 ")
	b.WriteString(strconv.Itoa(len(payloadType)))
	b.WriteByte(' ')
	b.WriteString(payloadType)
	b.WriteByte(' ')
	b.WriteString(strconv.Itoa(len(payload)))
	b.WriteByte(' ')
	b.Write(payload)
	return b.Bytes()
}

// KeyID names a key the way the root lists it: hex sha256 of the raw 32-byte public key.
func KeyID(pub ed25519.PublicKey) string {
	sum := sha256.Sum256(pub)
	return hex.EncodeToString(sum[:])
}

// SignEnvelope wraps payload in a DSSE envelope signed by every key, for pluginsigner and the tests;
// a root rotation passes the old and the new root keys together.
func SignEnvelope(payloadType string, payload []byte, keys ...ed25519.PrivateKey) ([]byte, error) {
	if len(keys) == 0 {
		return nil, errors.New("catalogtrust: an envelope needs at least one signing key")
	}
	pae := PAE(payloadType, payload)
	env := Envelope{PayloadType: payloadType, Payload: base64.StdEncoding.EncodeToString(payload)}
	for _, k := range keys {
		if len(k) != ed25519.PrivateKeySize {
			return nil, errors.New("catalogtrust: signing key is not an ed25519 private key")
		}
		env.Signatures = append(env.Signatures, Signature{
			KeyID: KeyID(k.Public().(ed25519.PublicKey)),
			Sig:   base64.StdEncoding.EncodeToString(ed25519.Sign(k, pae)),
		})
	}
	out, err := json.MarshalIndent(env, "", "  ")
	if err != nil {
		return nil, fmt.Errorf("catalogtrust: encoding envelope: %w", err)
	}
	return append(out, '\n'), nil
}

// decodeStrict refuses unknown fields and trailing data, so two readers can never disagree about
// what a signed document says.
func decodeStrict(raw []byte, v any) error {
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if err := dec.Decode(v); err != nil {
		return err
	}
	if err := dec.Decode(&struct{}{}); !errors.Is(err, io.EOF) {
		return errors.New("trailing data after the document")
	}
	return nil
}

// OpenEnvelope decodes an envelope of wantType and returns it with its payload bytes. It checks
// shape only; signatures are checked against a role by the caller.
func OpenEnvelope(raw []byte, wantType string) (*Envelope, []byte, error) {
	if len(raw) > MaxMetadataBytes {
		return nil, nil, fmt.Errorf("envelope exceeds %d bytes", MaxMetadataBytes)
	}
	var env Envelope
	if err := decodeStrict(raw, &env); err != nil {
		return nil, nil, fmt.Errorf("decoding envelope: %w", err)
	}
	if env.PayloadType != wantType {
		return nil, nil, fmt.Errorf("payload type %q, want %q", env.PayloadType, wantType)
	}
	payload, err := base64.StdEncoding.DecodeString(env.Payload)
	if err != nil {
		return nil, nil, fmt.Errorf("decoding payload: %w", err)
	}
	if len(env.Signatures) == 0 {
		return nil, nil, errors.New("envelope carries no signature")
	}
	return &env, payload, nil
}
