// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package updates

import (
	"context"
	"reflect"
	"testing"

	envc "github.com/therealmcsparrow/mcharbor/core/contracts/environments"
	"github.com/therealmcsparrow/mcharbor/core/hooks"
)

func scopedHook(t *testing.T, f *webhookFixture, policies, envs []string) {
	t.Helper()
	// Direct write: the ids are fixtures that need not exist as rows.
	p, _ := encodeScopeIDs(policies)
	e, _ := encodeScopeIDs(envs)
	if _, err := f.runner.db.Exec(`UPDATE update_webhooks SET policy_ids = ?, environment_ids = ? WHERE id = ?`, p, e, f.hook.ID); err != nil {
		t.Fatal(err)
	}
}

func scopeOf(t *testing.T, f *webhookFixture) ([]string, []string) {
	t.Helper()
	w, err := f.h.webhooks.get(context.Background(), f.hook.ID)
	if err != nil {
		t.Fatal(err)
	}
	return w.PolicyIDs, w.EnvironmentIDs
}

func publishEnv[T any](t *testing.T, f *webhookFixture, ev *hooks.Event[T], v T) {
	t.Helper()
	bus := hooks.NewBus()
	if err := SubscribeEnvironmentScope(bus, f.runner.db, nil); err != nil {
		t.Fatal(err)
	}
	hooks.Publish(bus, ev, v)
	if err := bus.Close(context.Background()); err != nil {
		t.Fatal(err)
	}
}

func TestEnvironmentDeletedDropsItFromWebhookScopes(t *testing.T) {
	f := newWebhookFixture(t, WebhookGeneric, true)
	scopedHook(t, f, nil, []string{"envA", "envB"})
	publishEnv(t, f, envc.DeletedEvent, envc.Deleted{ID: "envA"})
	if _, envs := scopeOf(t, f); !reflect.DeepEqual(envs, []string{"envB"}) {
		t.Fatalf("envs = %v, want [envB]", envs)
	}
}

func TestEnvironmentDeletedNeverWidensAScope(t *testing.T) {
	f := newWebhookFixture(t, WebhookGeneric, true)
	scopedHook(t, f, nil, []string{"envA"})
	publishEnv(t, f, envc.DeletedEvent, envc.Deleted{ID: "envA"})
	if _, envs := scopeOf(t, f); !reflect.DeepEqual(envs, []string{"envA"}) {
		t.Fatalf("a scope emptied by a delete must keep failing closed, got %v", envs)
	}
}

func TestEnvironmentMergedRewritesTheSourceToTheTarget(t *testing.T) {
	f := newWebhookFixture(t, WebhookGeneric, true)
	scopedHook(t, f, nil, []string{"src", "other"})
	publishEnv(t, f, envc.MergedEvent, envc.Merged{SourceID: "src", TargetID: "dst"})
	if _, envs := scopeOf(t, f); !reflect.DeepEqual(envs, []string{"dst", "other"}) {
		t.Fatalf("envs = %v, want [dst other]", envs)
	}
	scopedHook(t, f, nil, []string{"src", "dst"})
	publishEnv(t, f, envc.MergedEvent, envc.Merged{SourceID: "src", TargetID: "dst"})
	if _, envs := scopeOf(t, f); !reflect.DeepEqual(envs, []string{"dst"}) {
		t.Fatalf("a target already listed must not be duplicated, got %v", envs)
	}
}

func TestPolicyDeleteDropsItFromWebhookScopes(t *testing.T) {
	f := newWebhookFixture(t, WebhookGeneric, true)
	scopedHook(t, f, []string{f.policy.ID, "keep"}, nil)
	ok, err := NewService(f.runner.db).Delete(context.Background(), f.policy.ID)
	if err != nil || !ok {
		t.Fatalf("delete = %v, %v", ok, err)
	}
	if pol, _ := scopeOf(t, f); !reflect.DeepEqual(pol, []string{"keep"}) {
		t.Fatalf("policies = %v, want [keep]", pol)
	}
}
