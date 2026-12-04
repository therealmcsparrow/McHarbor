// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package builds

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"net/http"
	"strings"
	"time"

	coredb "github.com/therealmcsparrow/mcharbor/core/db"
)

// deliveryRetention is how long a seen delivery id is remembered. A forge
// redelivers within minutes, so a day covers any realistic replay window while
// keeping the table small.
const deliveryRetention = 24 * time.Hour

// deliveryKeys returns the keys one delivery is recorded under: the forge's
// delivery id header when present, and a digest of the signed body, so a replay
// that strips the unsigned header is still recognised.
func deliveryKeys(header http.Header, body []byte) []string {
	var keys []string
	for _, name := range []string{"X-GitHub-Delivery", "X-Gitea-Delivery", "X-Gitlab-Event-UUID"} {
		if v := strings.TrimSpace(header.Get(name)); v != "" {
			if len(v) > 200 {
				v = v[:200]
			}
			keys = append(keys, "id:"+v)
			break
		}
	}
	if len(body) > 0 {
		sum := sha256.Sum256(body)
		keys = append(keys, "body:"+hex.EncodeToString(sum[:]))
	}
	return keys
}

// recordDelivery stores keys for definitionID and reports whether every one was
// new; a false answer means the delivery is a replay.
func (s *Store) recordDelivery(ctx context.Context, definitionID string, keys []string) (bool, error) {
	fresh := true
	ts := now()
	for _, key := range keys {
		res, err := s.db.ExecContext(ctx, `INSERT INTO build_webhook_deliveries (definition_id, delivery_id, created_at)
			VALUES (?, ?, ?) ON CONFLICT(definition_id, delivery_id) DO NOTHING`, definitionID, key, ts)
		if err != nil {
			return false, fmt.Errorf("recording webhook delivery: %w", err)
		}
		if coredb.RowsAffected(res) == 0 {
			fresh = false
		}
	}
	return fresh, nil
}

// pruneDeliveries forgets deliveries older than deliveryRetention.
func (s *Store) pruneDeliveries(ctx context.Context) (int64, error) {
	cutoff := time.Now().UTC().Add(-deliveryRetention).Format(time.RFC3339)
	res, err := s.db.ExecContext(ctx, `DELETE FROM build_webhook_deliveries WHERE created_at < ?`, cutoff)
	if err != nil {
		return 0, fmt.Errorf("pruning webhook deliveries: %w", err)
	}
	return coredb.RowsAffected(res), nil
}

// AcceptDelivery records a verified delivery and returns ErrWebhookReplay when
// it, or its signed body, was already seen for definitionID.
func (s *Service) AcceptDelivery(ctx context.Context, definitionID string, header http.Header, body []byte) error {
	keys := deliveryKeys(header, body)
	if len(keys) == 0 {
		return nil
	}
	fresh, err := s.store.recordDelivery(ctx, definitionID, keys)
	if err != nil {
		return err
	}
	if !fresh {
		return ErrWebhookReplay
	}
	return nil
}
