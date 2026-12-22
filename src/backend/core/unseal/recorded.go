// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package unseal

import (
	"errors"
	"strings"

	"github.com/therealmcsparrow/mcharbor/core/unseal/shamir"
)

// ErrNotEnoughShares means fewer valid, different shares were given than the seal needs.
var ErrNotEnoughShares = errors.New("unseal: not enough key shares")

// RecordedCredential opens a seal recorded elsewhere, such as in an instance export: exactly one of a
// passphrase, a recovery key or enough key shares, all from when that seal was in use.
type RecordedCredential struct {
	Passphrase  string
	RecoveryKey string
	Shares      []string
}

// Kinds counts the credentials given; anything but one is a mistake in the request.
func (c RecordedCredential) Kinds() int {
	n := 0
	for _, given := range []bool{c.Passphrase != "", strings.TrimSpace(c.RecoveryKey) != "", len(c.Shares) > 0} {
		if given {
			n++
		}
	}
	return n
}

// OpenRecorded returns the master key envs wrap under cfg, checked against cfg's master check, and the
// master before it when an envelope still holds one. It reads and changes nothing on this instance.
func OpenRecorded(cfg Config, envs []Envelope, cred RecordedCredential) (master, previous []byte, err error) {
	if cred.Kinds() != 1 {
		return nil, nil, ErrEnvelopeOpen
	}
	kind, open, err := recordedOpener(cfg, cred)
	if err != nil {
		return nil, nil, err
	}
	for _, env := range envs {
		if env.SealID != cfg.SealID || env.Kind != kind {
			continue
		}
		got, err := open(env)
		if err != nil {
			if errors.Is(err, ErrEnvelopeOpen) {
				continue // an older passphrase row beside the current one
			}
			return nil, nil, err
		}
		if VerifyMasterCheck(got, cfg.SealID, cfg.MasterCheck) {
			master = got
			break
		}
		clear(got)
	}
	if master == nil {
		return nil, nil, ErrEnvelopeOpen
	}
	for _, env := range envs {
		if env.Kind != KindPreviousMaster || env.SealID != cfg.SealID {
			continue
		}
		if previous, err = OpenPreviousMaster(env, master); err != nil {
			clear(master)
			return nil, nil, err
		}
	}
	return master, previous, nil
}

func recordedOpener(cfg Config, cred RecordedCredential) (Kind, func(Envelope) ([]byte, error), error) {
	switch {
	case cred.Passphrase != "":
		return KindPassphrase, func(e Envelope) ([]byte, error) { return OpenPassphraseEnvelope(e, cred.Passphrase) }, nil
	case strings.TrimSpace(cred.RecoveryKey) != "":
		key, err := ParseRecoveryKey(cred.RecoveryKey)
		if err != nil {
			return "", nil, err
		}
		return KindRecovery, func(e Envelope) ([]byte, error) { return OpenEnvelope(e, key) }, nil
	}
	key, err := recordedQuorum(cfg, cred.Shares)
	if err != nil {
		return "", nil, err
	}
	return KindShamir, func(e Envelope) ([]byte, error) { return OpenEnvelope(e, key) }, nil
}

// recordedQuorum combines printed shares after checking each against the seal's verifiers, so a share of
// another set or a repeated one is refused instead of producing an unrelated key.
func recordedQuorum(cfg Config, texts []string) ([]byte, error) {
	seen := map[byte]bool{}
	var shares []shamir.Share
	for _, text := range texts {
		if strings.TrimSpace(text) == "" {
			continue
		}
		sealID, share, err := ParseShare(text)
		if err != nil {
			return nil, err
		}
		i := int(share.Index) - 1
		if sealID != cfg.SealID || i < 0 || i >= len(cfg.ShareVerifiers) || !VerifyShare(sealID, share, cfg.ShareVerifiers[i]) {
			return nil, ErrEnvelopeOpen
		}
		if !seen[share.Index] {
			seen[share.Index] = true
			shares = append(shares, share)
		}
	}
	if cfg.ShareThreshold < MinShares || len(shares) < cfg.ShareThreshold {
		return nil, ErrNotEnoughShares
	}
	return CombineKey(shares)
}
