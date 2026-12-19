// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package envmigrate

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"sync"
)

// hub fans a migration's progress events out to its SSE subscribers on this node. A slow subscriber
// misses events rather than stalling the run; the page re-reads the migration on every event anyway.
type hub struct {
	mu   sync.Mutex
	subs map[string]map[chan Event]bool
}

func newHub() *hub { return &hub{subs: map[string]map[chan Event]bool{}} }

func (h *hub) subscribe(id string) (<-chan Event, func()) {
	ch := make(chan Event, 32)
	h.mu.Lock()
	if h.subs[id] == nil {
		h.subs[id] = map[chan Event]bool{}
	}
	h.subs[id][ch] = true
	h.mu.Unlock()
	var once sync.Once
	return ch, func() {
		once.Do(func() {
			h.mu.Lock()
			delete(h.subs[id], ch)
			if len(h.subs[id]) == 0 {
				delete(h.subs, id)
			}
			h.mu.Unlock()
			close(ch)
		})
	}
}

func (h *hub) publish(e Event) {
	h.mu.Lock()
	defer h.mu.Unlock()
	for ch := range h.subs[e.MigrationID] {
		select {
		case ch <- e:
		default:
		}
	}
}

// envName reads an environment's display name; the plan keeps it so the history survives a merge.
func (s *store) envName(ctx context.Context, envID string) (string, error) {
	var name string
	err := s.db.QueryRowContext(ctx, `SELECT name FROM environments WHERE id = ?`, envID).Scan(&name)
	if errors.Is(err, sql.ErrNoRows) {
		return "", ErrEnvNotFound
	}
	if err != nil {
		return "", fmt.Errorf("reading environment %s: %w", envID, err)
	}
	return name, nil
}
