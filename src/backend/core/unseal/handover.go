// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package unseal

import (
	"crypto/ecdh"
	"crypto/hkdf"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"strconv"
	"strings"
)

const (
	handoverMACInfo = "mcharbor/seal-handover-mac/v1"
	handoverInfo    = "mcharbor/seal-handover/v1"
	pairingLength   = 8
)

// ErrHandover means a key passed between nodes did not open or was not made for this node and seal.
var ErrHandover = errors.New("unseal: the handover does not open on this node")

// NodeKey is one node's key pair for one process lifetime. Only its public half reaches the database, so
// what another node encrypts to it opens nowhere but in this process.
type NodeKey struct {
	NodeID string
	BootID string
	priv   *ecdh.PrivateKey
	macKey []byte
}

// NewNodeKey makes the key pair; secret is MCHARBOR_SECRET, which every node of one install shares.
func NewNodeKey(nodeID, secret string) (*NodeKey, error) {
	priv, err := ecdh.X25519().GenerateKey(rand.Reader)
	if err != nil {
		return nil, fmt.Errorf("unseal: generating the node key: %w", err)
	}
	if secret == "" {
		return &NodeKey{NodeID: nodeID, BootID: NewID(), priv: priv}, nil // no macKey: trusts no other node
	}
	macKey, err := hkdf.Key(sha256.New, []byte(secret), nil, handoverMACInfo, keyLength)
	if err != nil {
		return nil, fmt.Errorf("unseal: deriving the node key's MAC key: %w", err)
	}
	return &NodeKey{NodeID: nodeID, BootID: NewID(), priv: priv, macKey: macKey}, nil
}

// Public returns the public key as stored text.
func (k *NodeKey) Public() string {
	return base64.RawURLEncoding.EncodeToString(k.priv.PublicKey().Bytes())
}

func (k *NodeKey) mac(nodeID, bootID, pub string) string {
	m := hmac.New(sha256.New, k.macKey)
	m.Write([]byte(nodeID + "|" + bootID + "|" + pub))
	return hex.EncodeToString(m.Sum(nil))
}

// MAC proves the public key was published by a node that knows MCHARBOR_SECRET.
func (k *NodeKey) MAC() string { return k.mac(k.NodeID, k.BootID, k.Public()) }

// Trusts reports whether peer's published key carries a valid MAC; a database writer alone cannot make one.
func (k *NodeKey) Trusts(peer NodeRow) bool {
	return len(k.macKey) > 0 && hmac.Equal([]byte(peer.MAC), []byte(k.mac(peer.ID, peer.BootID, peer.Pub)))
}

// PairingCode is what an operator compares before handing the key to a node: the start of its public
// key's hash, shown on that node only.
func PairingCode(pub string) string {
	sum := sha256.Sum256([]byte(pub))
	return crockfordEncode(sum[:])[:pairingLength]
}

// SamePairingCode compares a typed code, ignoring case, spaces and dashes.
func SamePairingCode(typed, pub string) bool {
	typed = strings.ToUpper(strings.NewReplacer(" ", "", "-", "").Replace(typed))
	return hmac.Equal([]byte(typed), []byte(PairingCode(pub)))
}

// handoverContext binds a payload to its purpose, seal, generation, receiver and both keys, so it opens
// only where and for what it was made: not on another node, nor after the install was sealed again.
func handoverContext(purpose, sealID string, generation int64, toNode, toPub, fromPub string) string {
	return strings.Join([]string{handoverInfo, purpose, sealID, strconv.FormatInt(generation, 10), toNode, toPub, fromPub}, "|")
}

func (k *NodeKey) shared(peerPub, info string) ([]byte, error) {
	raw, err := base64.RawURLEncoding.DecodeString(peerPub)
	if err != nil {
		return nil, ErrHandover
	}
	pub, err := ecdh.X25519().NewPublicKey(raw)
	if err != nil {
		return nil, ErrHandover
	}
	secret, err := k.priv.ECDH(pub)
	if err != nil {
		return nil, ErrHandover
	}
	defer clear(secret)
	key, err := hkdf.Key(sha256.New, secret, nil, info, keyLength)
	if err != nil {
		return nil, fmt.Errorf("unseal: deriving the handover key: %w", err)
	}
	return key, nil
}

// Purposes of what one node encrypts to another.
const (
	HandoverMaster = "master"
	HandoverShare  = "share"
)

// SealTo encrypts data for the node toNode with public key toPub.
func (k *NodeKey) SealTo(purpose, sealID string, generation int64, toNode, toPub string, data []byte) (string, error) {
	info := handoverContext(purpose, sealID, generation, toNode, toPub, k.Public())
	key, err := k.shared(toPub, info)
	if err != nil {
		return "", err
	}
	defer clear(key)
	aead, err := newGCM(key)
	if err != nil {
		return "", err
	}
	nonce := make([]byte, nonceLength)
	if _, err := rand.Read(nonce); err != nil {
		return "", fmt.Errorf("unseal: reading nonce: %w", err)
	}
	return base64.StdEncoding.EncodeToString(aead.Seal(nonce, nonce, data, []byte(info))), nil
}

// OpenFrom decrypts what the node with public key fromPub sealed to this one.
func (k *NodeKey) OpenFrom(purpose, sealID string, generation int64, fromPub, payload string) ([]byte, error) {
	info := handoverContext(purpose, sealID, generation, k.NodeID, k.Public(), fromPub)
	key, err := k.shared(fromPub, info)
	if err != nil {
		return nil, err
	}
	defer clear(key)
	data, err := base64.StdEncoding.DecodeString(payload)
	if err != nil || len(data) < nonceLength {
		return nil, ErrHandover
	}
	aead, err := newGCM(key)
	if err != nil {
		return nil, err
	}
	out, err := aead.Open(nil, data[:nonceLength], data[nonceLength:], []byte(info))
	if err != nil {
		return nil, ErrHandover
	}
	return out, nil
}
