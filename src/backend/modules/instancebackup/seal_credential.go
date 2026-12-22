// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package instancebackup

import (
	"strconv"
	"strings"

	core "github.com/therealmcsparrow/mcharbor/core/instancebackup"
	"github.com/therealmcsparrow/mcharbor/core/unseal"
)

// SealCredential opens the vault seal a sealed export was made under: exactly one of the passphrase, the
// recovery key or the key shares of that time. It is used for one plan or restore and never stored.
type SealCredential struct {
	Passphrase  string   `json:"passphrase,omitempty"`
	RecoveryKey string   `json:"recoveryKey,omitempty"`
	Shares      []string `json:"shares,omitempty"`
}

func (c *SealCredential) recorded() unseal.RecordedCredential {
	return unseal.RecordedCredential{Passphrase: c.Passphrase, RecoveryKey: c.RecoveryKey, Shares: c.Shares}
}

// valid reports whether c, when given, names exactly one credential and a possible number of shares.
func (c *SealCredential) valid() bool {
	return c == nil || (c.recorded().Kinds() == 1 && len(c.Shares) <= unseal.MaxShares)
}

// Opener is the restore's way to use c; nil for no credential, which refuses a sealed export's categories.
func (c *SealCredential) Opener() core.SealOpener {
	if c == nil {
		return nil
	}
	return func(rec core.SealRecord) (master, previous []byte, err error) {
		cfg := unseal.Config{SealID: rec.Config["seal_id"], MasterCheck: rec.Config["master_check"]}
		if cfg.ShareThreshold, err = strconv.Atoi(orZero(rec.Config["share_threshold"])); err != nil {
			return nil, nil, unseal.ErrMalformedEnvelope
		}
		if v := rec.Config["share_verifiers"]; v != "" {
			cfg.ShareVerifiers = strings.Split(v, ",")
		}
		envs := make([]unseal.Envelope, 0, len(rec.Envelopes))
		for _, e := range rec.Envelopes {
			envs = append(envs, unseal.Envelope{ID: e["id"], SealID: e["seal_id"], Kind: unseal.Kind(e["kind"]), KDF: e["kdf"], Salt: e["salt"], Wrapped: e["wrapped"]})
		}
		return unseal.OpenRecorded(cfg, envs, c.recorded())
	}
}

func orZero(v string) string {
	if v == "" {
		return "0"
	}
	return v
}
