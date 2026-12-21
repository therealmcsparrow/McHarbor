// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package alerts

import (
	"context"
	"fmt"
	"sync/atomic"
	"time"

	apikeysc "github.com/therealmcsparrow/mcharbor/core/contracts/apikeys"
	"github.com/therealmcsparrow/mcharbor/core/plugin/specs/alerting"
)

// apiKeyReader is the api_keys module's reader, set when the alerts module mounts with that module
// present. Absent, the key conditions report nothing.
var apiKeyReader atomic.Pointer[apikeysc.AlertReader]

// setAPIKeyReader installs (or, with nil, removes) the key reader.
func setAPIKeyReader(r apikeysc.AlertReader) {
	if r == nil {
		apiKeyReader.Store(nil)
		return
	}
	apiKeyReader.Store(&r)
}

// apiKeyAges reports every active key's age in days. The subject is the key, so
// rotating it (which revokes it) drops the subject and resolves the alert.
func (s *platformSource) apiKeyAges(ctx context.Context) ([]alerting.AlertObservation, error) {
	return s.apiKeyObservations(ctx, false)
}

// apiKeysExpiring reports days left for every active key that has an expiry
// still ahead of it; keys without one never expire and are not observed.
func (s *platformSource) apiKeysExpiring(ctx context.Context) ([]alerting.AlertObservation, error) {
	return s.apiKeyObservations(ctx, true)
}

func (s *platformSource) apiKeyObservations(ctx context.Context, expiring bool) ([]alerting.AlertObservation, error) {
	ptr := apiKeyReader.Load()
	if ptr == nil {
		return nil, nil
	}
	now := time.Now().UTC()
	var (
		keys []apikeysc.KeyInfo
		err  error
	)
	if expiring {
		keys, err = (*ptr).ActiveExpiringAfter(ctx, now)
	} else {
		keys, err = (*ptr).ActiveByAge(ctx)
	}
	if err != nil {
		return nil, fmt.Errorf("listing api keys: %w", err)
	}
	out := make([]alerting.AlertObservation, 0, len(keys))
	for _, k := range keys {
		var days float64
		if expiring {
			exp, err := parseDBTime(k.ExpiresAt)
			if k.ExpiresAt == "" || err != nil || !exp.After(now) {
				continue
			}
			days = exp.Sub(now).Hours() / 24
		} else {
			born, err := parseDBTime(k.CreatedAt)
			if err != nil {
				continue
			}
			days = now.Sub(born).Hours() / 24
		}
		out = append(out, alerting.AlertObservation{
			SubjectID:   k.ID,
			SubjectName: k.Name,
			Value:       float64(int(days)),
			ValueLabel:  fmt.Sprintf("%d days", int(days)),
			Context:     map[string]string{"owner": k.Owner},
		})
	}
	return out, nil
}
