// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package agent

import (
	"context"
	"database/sql"
	"errors"
	"testing"
	"time"

	coreagent "github.com/therealmcsparrow/mcharbor/core/agent"
	"github.com/therealmcsparrow/mcharbor/core/encryption"
)

// fakeRotator answers a rotation; during runs while the token is on its way.
type fakeRotator struct {
	reply  *coreagent.TokenRotatePayload
	err    error
	during func()
	token  string
}

func (f *fakeRotator) RotateToken(_ context.Context, token string) (*coreagent.TokenRotatePayload, error) {
	f.token = token
	if f.during != nil {
		f.during()
	}
	return f.reply, f.err
}

type rotationFixture struct {
	db  *sql.DB
	enc *encryption.Service
	svc *Service
	old string
}

func newRotationFixture(t *testing.T) *rotationFixture {
	t.Helper()
	f := &rotationFixture{db: openDB(t), enc: ringedEncryption(t, true), old: agentToken("a1")}
	f.svc = NewService(f.db, f.enc, nil, t.TempDir())
	seedAgentEnv(t, f.db, f.enc, "env", "agent", f.old, f.enc.StableHash(f.old))
	return f
}

func (f *rotationFixture) signsIn(t *testing.T, name, token string, want bool) {
	t.Helper()
	id, err := f.svc.ValidateAgentToken(t.Context(), token)
	if got := err == nil && id == "env"; got != want {
		t.Fatalf("the %s token signs in = %v (%q, %v), want %v", name, got, id, err, want)
	}
}

func (f *rotationFixture) pending(t *testing.T) int {
	t.Helper()
	var n int
	if err := f.db.QueryRow(`SELECT COUNT(*) FROM agent_token_rotations`).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func TestRotationEndsTheOldTokenOnlyAfterTheAgentConfirms(t *testing.T) {
	f := newRotationFixture(t)
	agent := &fakeRotator{reply: &coreagent.TokenRotatePayload{Success: true}}
	agent.during = func() { f.signsIn(t, "old, during the rotation", f.old, true) }
	if err := f.svc.rotateToken(t.Context(), "env", agent); err != nil {
		t.Fatal(err)
	}
	f.signsIn(t, "new", agent.token, true)
	f.signsIn(t, "old", f.old, false)
	if n := f.pending(t); n != 0 {
		t.Fatalf("%d pending tokens left", n)
	}
}

// TestLostAnswerLocksNobodyOut is the case rotation is built around: the agent may hold either token.
func TestLostAnswerLocksNobodyOut(t *testing.T) {
	for name, agent := range map[string]*fakeRotator{
		"connection lost": {err: errors.New("agent transport closed")},
		"storing failed":  {reply: &coreagent.TokenRotatePayload{ErrorCode: coreagent.TokenRotateErrFailed, Error: "disk full"}},
	} {
		t.Run(name, func(t *testing.T) {
			f := newRotationFixture(t)
			if err := f.svc.rotateToken(t.Context(), "env", agent); !errors.Is(err, errRotateUnconfirmed) {
				t.Fatalf("rotateToken = %v, want errRotateUnconfirmed", err)
			}
			f.signsIn(t, "old", f.old, true)
			f.signsIn(t, "new", agent.token, true)
			f.signsIn(t, "old, after the agent used the new one", f.old, false)
		})
	}
}

func TestRefusedRotationKeepsOnlyTheOldToken(t *testing.T) {
	for name, tc := range map[string]struct {
		agent *fakeRotator
		want  error
	}{
		"older agent":  {&fakeRotator{err: coreagent.ErrTokenRotateUnsupported}, coreagent.ErrTokenRotateUnsupported},
		"cannot store": {&fakeRotator{reply: &coreagent.TokenRotatePayload{ErrorCode: coreagent.TokenRotateErrUnsupported}}, coreagent.ErrTokenRotateUnsupported},
		"no volume":    {&fakeRotator{reply: &coreagent.TokenRotatePayload{ErrorCode: coreagent.TokenRotateErrNotPersistent}}, errRotateNotPersistent},
	} {
		t.Run(name, func(t *testing.T) {
			f := newRotationFixture(t)
			if err := f.svc.rotateToken(t.Context(), "env", tc.agent); !errors.Is(err, tc.want) {
				t.Fatalf("rotateToken = %v, want %v", err, tc.want)
			}
			f.signsIn(t, "refused", tc.agent.token, false)
			f.signsIn(t, "old", f.old, true)
		})
	}
}

// TestAbandonedTokenStopsWorking: an agent that signs in with its old token well after a rotation never
// stored the new one, so that one must not stay a second key.
func TestAbandonedTokenStopsWorking(t *testing.T) {
	f := newRotationFixture(t)
	agent := &fakeRotator{err: errors.New("lost")}
	if err := f.svc.rotateToken(t.Context(), "env", agent); err == nil {
		t.Fatal("a lost answer must be an error")
	}
	if _, err := f.db.Exec(`UPDATE agent_token_rotations SET created_at = ?`, rotationStamp(time.Now().Add(-time.Hour))); err != nil {
		t.Fatal(err)
	}
	f.signsIn(t, "old", f.old, true)
	f.signsIn(t, "abandoned", agent.token, false)
}

func TestRotationCompletesOnASealedNode(t *testing.T) {
	f := newRotationFixture(t)
	f.signsIn(t, "old", f.old, true) // stores its verifier
	agent := &fakeRotator{err: errors.New("lost")}
	if err := f.svc.rotateToken(t.Context(), "env", agent); err == nil {
		t.Fatal("a lost answer must be an error")
	}
	f.enc.Seal()
	f.signsIn(t, "new, while sealed", agent.token, true)
	f.signsIn(t, "new, a second time", agent.token, true)
	f.signsIn(t, "old, while sealed", f.old, false)
	if err := f.svc.rotateToken(t.Context(), "env", agent); !errors.Is(err, encryption.ErrVaultSealed) {
		t.Fatalf("starting a rotation while sealed = %v, want ErrVaultSealed", err)
	}
}

func TestANewerPendingTokenSurvivesAnOlderConfirmation(t *testing.T) {
	f := newRotationFixture(t)
	first, second := agentToken("b2"), agentToken("c3")
	for _, token := range []string{first, second} {
		if err := f.svc.addPendingToken(t.Context(), "env", token); err != nil {
			t.Fatal(err)
		}
		time.Sleep(2 * time.Millisecond) // the clock's step on Windows
	}
	f.signsIn(t, "first", first, true)
	f.signsIn(t, "second", second, true)
	f.signsIn(t, "first, once passed", first, false)
}

func TestRotationsAreBoundedAndOneAtATime(t *testing.T) {
	f := newRotationFixture(t)
	agent := &fakeRotator{err: errors.New("lost")}
	agent.during = func() {
		if err := f.svc.rotateToken(t.Context(), "env", &fakeRotator{}); !errors.Is(err, errRotateBusy) {
			t.Errorf("a second rotation at the same time = %v, want errRotateBusy", err)
		}
	}
	for range rotatePendingMax {
		if err := f.svc.rotateToken(t.Context(), "env", agent); !errors.Is(err, errRotateUnconfirmed) {
			t.Fatal(err)
		}
	}
	if err := f.svc.rotateToken(t.Context(), "env", agent); !errors.Is(err, errRotateBusy) {
		t.Fatalf("rotation over the bound = %v, want errRotateBusy", err)
	}
	if _, err := f.svc.RegenerateToken(t.Context(), "env"); err != nil {
		t.Fatal(err)
	}
	f.signsIn(t, "pending, after a regenerate", agent.token, false)
	if n := f.pending(t); n != 0 {
		t.Fatalf("%d pending tokens outlived a regenerate", n)
	}
}
