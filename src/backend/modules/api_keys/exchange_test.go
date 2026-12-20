// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package apikeys

import (
	"context"
	"database/sql"
	"errors"
	"path/filepath"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/therealmcsparrow/mcharbor/core/db"
	"github.com/therealmcsparrow/mcharbor/core/rbac"
)

// exchangeFixture seeds two environments and two roles, and returns a service.
func exchangeFixture(t *testing.T) (*sql.DB, *Service) {
	t.Helper()
	database := openMigratedAPIKeysDB(t)
	for _, stmt := range []string{
		`INSERT INTO environments (id, name) VALUES ('env-a', 'a'), ('env-b', 'b')`,
		`INSERT INTO roles (id, name, permissions) VALUES ('r-deploy', 'r-deploy', '["stacks.manage","stacks.view"]')`,
		`INSERT INTO roles (id, name, permissions) VALUES ('r-other', 'r-other', '["volumes.manage"]')`,
	} {
		if _, err := database.Exec(stmt); err != nil {
			t.Fatalf("seed: %v", err)
		}
	}
	return database, NewService(database, rbac.NewService(database))
}

func mustCreate(t *testing.T, svc *Service, in *CreateAPIKeyInput) *CreateAPIKeyResult {
	t.Helper()
	res, err := svc.Create(context.Background(), "user-1", in)
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	return res
}

func mustGet(t *testing.T, svc *Service, id string) *APIKey {
	t.Helper()
	key, err := svc.Get(context.Background(), id)
	if err != nil || key == nil {
		t.Fatalf("Get(%s) = %v, %v", id, key, err)
	}
	return key
}

func mustExchange(t *testing.T, svc *Service, parentID string, now time.Time) *CreateAPIKeyResult {
	t.Helper()
	child, err := svc.Exchange(context.Background(), parentID, &ExchangeAPIKeyInput{}, now)
	if err != nil {
		t.Fatalf("Exchange(%s): %v", parentID, err)
	}
	return child
}

// TestCreateUpdateStoreTheAllowListCanonically guards the column round-trip and the
// nil-means-unchanged rule of the PATCH body.
func TestCreateUpdateStoreTheAllowListCanonically(t *testing.T) {
	_, svc := exchangeFixture(t)
	ctx := context.Background()
	created := mustCreate(t, svc, &CreateAPIKeyInput{Name: "ci", Scopes: []string{"stacks.view"}, AllowedCIDRs: []string{"192.0.2.7", "2001:db8::/32"}})
	if want := []string{"192.0.2.7/32", "2001:db8::/32"}; !slices.Equal(created.AllowedCIDRs, want) {
		t.Fatalf("created list = %v, want %v", created.AllowedCIDRs, want)
	}

	renamed := "ci-2"
	got, err := svc.Update(ctx, created.ID, &UpdateAPIKeyInput{Name: &renamed})
	if err != nil || !slices.Equal(got.AllowedCIDRs, created.AllowedCIDRs) {
		t.Fatalf("a PATCH without allowedCidrs changed the list to %v (%v)", got.AllowedCIDRs, err)
	}
	got, err = svc.Update(ctx, created.ID, &UpdateAPIKeyInput{AllowedCIDRs: []string{}})
	if err != nil || len(got.AllowedCIDRs) != 0 {
		t.Fatalf("an empty list must clear the restriction, got %v (%v)", got.AllowedCIDRs, err)
	}

	if _, err := svc.Create(ctx, "user-1", &CreateAPIKeyInput{Name: "bad", Scopes: []string{"stacks.view"}, AllowedCIDRs: []string{"10.0.0.0/33"}}); !errors.Is(err, ErrCIDRInvalid) {
		t.Fatalf("malformed entry on create: %v, want ErrCIDRInvalid", err)
	}
	if _, err := svc.Update(ctx, created.ID, &UpdateAPIKeyInput{AllowedCIDRs: []string{"nope"}}); !errors.Is(err, ErrCIDRInvalid) {
		t.Fatalf("malformed entry on update: %v, want ErrCIDRInvalid", err)
	}
}

// TestRotateKeepsTheAllowList: rotation must not lift an IP restriction.
func TestRotateKeepsTheAllowList(t *testing.T) {
	_, svc := exchangeFixture(t)
	ctx := context.Background()
	created := mustCreate(t, svc, &CreateAPIKeyInput{Name: "ci", Scopes: []string{"stacks.view"}, AllowedCIDRs: []string{"10.0.0.0/8"}})
	rotated, err := svc.Rotate(ctx, mustGet(t, svc, created.ID))
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(rotated.AllowedCIDRs, []string{"10.0.0.0/8"}) {
		t.Fatalf("rotated list = %v, want [10.0.0.0/8]", rotated.AllowedCIDRs)
	}
}

// TestExchangeTTLDefaultsTo15AndCapsAt60 guards the lifetime bounds.
func TestExchangeTTLDefaultsTo15AndCapsAt60(t *testing.T) {
	_, svc := exchangeFixture(t)
	ctx := context.Background()
	parent := mustCreate(t, svc, &CreateAPIKeyInput{Name: "ci", Scopes: []string{"stacks.view"}})
	now := time.Now().UTC().Truncate(time.Second)

	child, err := svc.Exchange(ctx, parent.ID, &ExchangeAPIKeyInput{}, now)
	if err != nil {
		t.Fatal(err)
	}
	if child.ExpiresAt == nil || *child.ExpiresAt != now.Add(15*time.Minute).Format(time.RFC3339) {
		t.Fatalf("default expiry = %v, want now+15m", child.ExpiresAt)
	}
	if !child.Ephemeral || child.ParentID == nil || *child.ParentID != parent.ID {
		t.Fatalf("child = ephemeral %v parent %v, want ephemeral child of %s", child.Ephemeral, child.ParentID, parent.ID)
	}

	child, err = svc.Exchange(ctx, parent.ID, &ExchangeAPIKeyInput{TTLMinutes: 60}, now)
	if err != nil || *child.ExpiresAt != now.Add(60*time.Minute).Format(time.RFC3339) {
		t.Fatalf("60 minutes: %v %v", child, err)
	}
	for _, ttl := range []int{61, -1, 100000} {
		if _, err := svc.Exchange(ctx, parent.ID, &ExchangeAPIKeyInput{TTLMinutes: ttl}, now); !errors.Is(err, ErrExchangeTTL) {
			t.Errorf("ttl %d: %v, want ErrExchangeTTL", ttl, err)
		}
	}

	// A parent that expires sooner caps the child.
	soon := now.Add(5 * time.Minute).Format(time.RFC3339)
	short := mustCreate(t, svc, &CreateAPIKeyInput{Name: "short", Scopes: []string{"stacks.view"}, ExpiresAt: &soon})
	child, err = svc.Exchange(ctx, short.ID, &ExchangeAPIKeyInput{TTLMinutes: 30}, now)
	if err != nil || *child.ExpiresAt != soon {
		t.Fatalf("child of a parent expiring in 5m expires %v (%v), want %s", child.ExpiresAt, err, soon)
	}
}

// TestExchangeChildIsASubsetOfTheParent guards every narrowing axis: scopes, roles, the
// environment fence and the IP allow-list. Omitted fields inherit; nothing may widen.
func TestExchangeChildIsASubsetOfTheParent(t *testing.T) {
	_, svc := exchangeFixture(t)
	ctx := context.Background()
	now := time.Now().UTC()
	parent := mustCreate(t, svc, &CreateAPIKeyInput{
		Name: "ci", RoleIDs: []string{"r-deploy"}, Scopes: []string{"containers.view"},
		EnvironmentIDs: []string{"env-a"}, AllowedCIDRs: []string{"10.0.0.0/8"},
	})

	inherited, err := svc.Exchange(ctx, parent.ID, &ExchangeAPIKeyInput{}, now)
	if err != nil {
		t.Fatal(err)
	}
	if len(inherited.Roles) != 1 || inherited.Roles[0].ID != "r-deploy" || !slices.Equal(inherited.Scopes, []string{"containers.view"}) ||
		!slices.Equal(inherited.EnvironmentIDs, []string{"env-a"}) || !slices.Equal(inherited.AllowedCIDRs, []string{"10.0.0.0/8"}) {
		t.Fatalf("inherited child = %+v", inherited.APIKey)
	}

	narrowed, err := svc.Exchange(ctx, parent.ID, &ExchangeAPIKeyInput{Scopes: []string{"stacks.view"}, AllowedCIDRs: []string{"10.1.0.0/16"}}, now)
	if err != nil {
		t.Fatalf("a scope held through a parent role must be grantable: %v", err)
	}
	if len(narrowed.Roles) != 0 || !slices.Equal(narrowed.Scopes, []string{"stacks.view"}) || !slices.Equal(narrowed.AllowedCIDRs, []string{"10.1.0.0/16"}) {
		t.Fatalf("narrowed child = %+v; naming scopes alone must drop the parent's roles", narrowed.APIKey)
	}

	widening := map[string]*ExchangeAPIKeyInput{
		"scope not held":       {Scopes: []string{"volumes.manage"}},
		"wildcard scope":       {Scopes: []string{"*"}},
		"role not on parent":   {RoleIDs: []string{"r-other"}},
		"env outside fence":    {EnvironmentIDs: []string{"env-b"}},
		"env fence dropped":    {EnvironmentIDs: []string{}},
		"cidr outside":         {AllowedCIDRs: []string{"192.0.2.0/24"}},
		"cidr wider":           {AllowedCIDRs: []string{"10.0.0.0/7"}},
		"cidr dropped":         {AllowedCIDRs: []string{}},
		"no grants left":       {Scopes: []string{}},
		"roles and no grants":  {RoleIDs: []string{}, Scopes: []string{}},
		"unknown env in fence": {EnvironmentIDs: []string{"env-zzz"}},
	}
	for name, in := range widening {
		if _, err := svc.Exchange(ctx, parent.ID, in, now); !errors.Is(err, ErrExchangeExceedsParent) && !errors.Is(err, ErrGrantsRequired) {
			t.Errorf("%s: %v, want ErrExchangeExceedsParent or ErrGrantsRequired", name, err)
		}
	}
	if _, err := svc.Exchange(ctx, parent.ID, &ExchangeAPIKeyInput{AllowedCIDRs: []string{"bogus"}}, now); !errors.Is(err, ErrCIDRInvalid) {
		t.Errorf("malformed child cidr: %v, want ErrCIDRInvalid", err)
	}

	// A wildcard parent may hand out the wildcard, and an unfenced, unrestricted parent anything valid.
	wide := mustCreate(t, svc, &CreateAPIKeyInput{Name: "wide", Scopes: []string{"*"}})
	if _, err := svc.Exchange(ctx, wide.ID, &ExchangeAPIKeyInput{Scopes: []string{"*"}, EnvironmentIDs: []string{"env-b"}, AllowedCIDRs: []string{"192.0.2.1"}}, now); err != nil {
		t.Fatalf("wildcard parent: %v", err)
	}
}

// TestExchangeRefusesAChildOrAnInactiveParent: a child cannot mint grandchildren, and a
// revoked parent cannot mint at all.
func TestExchangeRefusesAChildOrAnInactiveParent(t *testing.T) {
	_, svc := exchangeFixture(t)
	ctx := context.Background()
	now := time.Now().UTC()
	parent := mustCreate(t, svc, &CreateAPIKeyInput{Name: "ci", Scopes: []string{"stacks.view"}})
	child, err := svc.Exchange(ctx, parent.ID, &ExchangeAPIKeyInput{}, now)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Exchange(ctx, child.ID, &ExchangeAPIKeyInput{}, now); !errors.Is(err, ErrExchangeNotAllowed) {
		t.Fatalf("child exchange: %v, want ErrExchangeNotAllowed", err)
	}
	if err := svc.Revoke(ctx, parent.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Exchange(ctx, parent.ID, &ExchangeAPIKeyInput{}, now); !errors.Is(err, ErrExchangeNotAllowed) {
		t.Fatalf("revoked parent exchange: %v, want ErrExchangeNotAllowed", err)
	}
	if _, err := svc.Exchange(ctx, "no-such-key", &ExchangeAPIKeyInput{}, now); !errors.Is(err, ErrExchangeNotAllowed) {
		t.Fatalf("unknown parent: %v, want ErrExchangeNotAllowed", err)
	}
}

// TestExchangeCapsLiveChildrenPerParent: a leaked parent cannot mint an unbounded number of
// live keys; children that have expired stop counting.
func TestExchangeCapsLiveChildrenPerParent(t *testing.T) {
	database, svc := exchangeFixture(t)
	ctx := context.Background()
	now := time.Now().UTC()
	parent := mustCreate(t, svc, &CreateAPIKeyInput{Name: "ci", Scopes: []string{"stacks.view"}})
	var first *CreateAPIKeyResult
	for i := 0; i < MaxLiveChildren; i++ {
		child := mustExchange(t, svc, parent.ID, now)
		if first == nil {
			first = child
		}
	}
	if _, err := svc.Exchange(ctx, parent.ID, &ExchangeAPIKeyInput{}, now); !errors.Is(err, ErrExchangeTooMany) {
		t.Fatalf("child %d: %v, want ErrExchangeTooMany", MaxLiveChildren+1, err)
	}
	if _, err := database.Exec(`UPDATE api_keys SET expires_at = ? WHERE id = ?`, now.Add(-time.Minute).Format(time.RFC3339), first.ID); err != nil {
		t.Fatal(err)
	}
	mustExchange(t, svc, parent.ID, now)
}

// TestConcurrentExchangesNeverPassTheCap: exchanges racing at the cap cannot overshoot it. Ten
// slots are left and thirty callers race for them, so exactly ten succeed and the rest are refused.
func TestConcurrentExchangesNeverPassTheCap(t *testing.T) {
	database, err := db.OpenSQLite(filepath.Join(t.TempDir(), "race.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := database.Close(); err != nil {
			t.Errorf("closing test database: %v", err)
		}
	})
	if err := db.Migrate(database, db.DriverSQLite); err != nil {
		t.Fatal(err)
	}
	if _, err := database.Exec(`INSERT INTO users (id, username, password_hash) VALUES ('user-1', 'carlo', 'x')`); err != nil {
		t.Fatal(err)
	}
	svc := NewService(database, rbac.NewService(database))
	now := time.Now().UTC()
	parent := mustCreate(t, svc, &CreateAPIKeyInput{Name: "ci", Scopes: []string{"stacks.view"}})
	for i := 0; i < MaxLiveChildren-10; i++ {
		mustExchange(t, svc, parent.ID, now)
	}

	const callers = 30
	var wg sync.WaitGroup
	results := make(chan error, callers)
	start := make(chan struct{})
	for i := 0; i < callers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			_, err := svc.Exchange(context.Background(), parent.ID, &ExchangeAPIKeyInput{}, now)
			results <- err
		}()
	}
	close(start)
	wg.Wait()
	close(results)
	granted, refused := 0, 0
	for err := range results {
		switch {
		case err == nil:
			granted++
		case errors.Is(err, ErrExchangeTooMany):
			refused++
		default:
			t.Errorf("an exchange failed for another reason: %v", err)
		}
	}
	var live int
	if err := database.QueryRow(`SELECT COUNT(*) FROM api_keys WHERE parent_id = ? AND is_active = 1`, parent.ID).Scan(&live); err != nil {
		t.Fatal(err)
	}
	if granted != 10 || refused != callers-10 || live != MaxLiveChildren {
		t.Fatalf("granted %d refused %d live %d, want 10 granted, %d refused and exactly %d live", granted, refused, live, callers-10, MaxLiveChildren)
	}
}

// TestEphemeralKeysCannotBeEditedOrRotated: editing a child could widen it past its parent.
func TestEphemeralKeysCannotBeEditedOrRotated(t *testing.T) {
	_, svc := exchangeFixture(t)
	ctx := context.Background()
	parent := mustCreate(t, svc, &CreateAPIKeyInput{Name: "ci", Scopes: []string{"stacks.view"}})
	child, err := svc.Exchange(ctx, parent.ID, &ExchangeAPIKeyInput{}, time.Now().UTC())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Rotate(ctx, mustGet(t, svc, child.ID)); !errors.Is(err, ErrNotRotatable) {
		t.Fatalf("rotate child: %v, want ErrNotRotatable", err)
	}
	if _, err := svc.Update(ctx, child.ID, &UpdateAPIKeyInput{Scopes: []string{"*"}}); !errors.Is(err, ErrEphemeralImmutable) {
		t.Fatalf("update child: %v, want ErrEphemeralImmutable", err)
	}
}

// TestRevokingOrRotatingTheParentRevokesItsChildren guards the cascade at rest.
func TestRevokingOrRotatingTheParentRevokesItsChildren(t *testing.T) {
	database, svc := exchangeFixture(t)
	ctx := context.Background()
	now := time.Now().UTC()
	for _, how := range []string{"revoke", "rotate", "delete"} {
		parent := mustCreate(t, svc, &CreateAPIKeyInput{Name: how, Scopes: []string{"stacks.view"}})
		child, err := svc.Exchange(ctx, parent.ID, &ExchangeAPIKeyInput{}, now)
		if err != nil {
			t.Fatal(err)
		}
		switch how {
		case "revoke":
			err = svc.Revoke(ctx, parent.ID)
		case "rotate":
			_, err = svc.Rotate(ctx, mustGet(t, svc, parent.ID))
		case "delete":
			if err = svc.Revoke(ctx, parent.ID); err == nil {
				err = svc.Delete(ctx, parent.ID)
			}
		}
		if err != nil {
			t.Fatalf("%s: %v", how, err)
		}
		var active int
		err = database.QueryRow(`SELECT is_active FROM api_keys WHERE id = ?`, child.ID).Scan(&active)
		if how == "delete" {
			if !errors.Is(err, sql.ErrNoRows) {
				t.Fatalf("delete: child row still present (%v)", err)
			}
			// The delete trigger archives every row; a child must not linger as a tombstone.
			var tombstones int
			if err := database.QueryRow(`SELECT COUNT(*) FROM api_key_tombstones WHERE id = ?`, child.ID).Scan(&tombstones); err != nil || tombstones != 0 {
				t.Fatalf("delete: child left %d tombstones (%v)", tombstones, err)
			}
			continue
		}
		if err != nil || active != 0 {
			t.Fatalf("%s: child is_active = %d (%v), want 0", how, active, err)
		}
	}
}

// TestPurgeEphemeralDeletesOnlyChildrenExpiredOver24h guards the housekeeping job.
func TestPurgeEphemeralDeletesOnlyChildrenExpiredOver24h(t *testing.T) {
	database, svc := exchangeFixture(t)
	ctx := context.Background()
	now := time.Now().UTC()
	parent := mustCreate(t, svc, &CreateAPIKeyInput{Name: "ci", Scopes: []string{"stacks.view"}})
	old := mustExchange(t, svc, parent.ID, now.Add(-26*time.Hour))
	recent := mustExchange(t, svc, parent.ID, now.Add(-23*time.Hour))
	past := now.Add(-48 * time.Hour).Format(time.RFC3339)
	longLived := mustCreate(t, svc, &CreateAPIKeyInput{Name: "expired-normal", Scopes: []string{"stacks.view"}})
	if _, err := database.Exec(`UPDATE api_keys SET expires_at = ? WHERE id = ?`, past, longLived.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := database.Exec(`INSERT INTO api_key_usage_events (id, api_key_id, occurred_at, method, route_pattern, status_code, auth_outcome, created_at, updated_at)
		VALUES ('ev1', ?, ?, 'GET', '/x', 200, 'accepted', ?, ?)`, old.ID, past, past, past); err != nil {
		t.Fatal(err)
	}

	n, err := svc.PurgeEphemeral(ctx, now)
	if err != nil || n != 1 {
		t.Fatalf("PurgeEphemeral = %d, %v; want 1", n, err)
	}
	for id, want := range map[string]bool{old.ID: false, recent.ID: true, longLived.ID: true, parent.ID: true} {
		var c int
		if err := database.QueryRow(`SELECT COUNT(*) FROM api_keys WHERE id = ?`, id).Scan(&c); err != nil {
			t.Fatal(err)
		}
		if (c == 1) != want {
			t.Errorf("key %s present = %v, want %v", id, c == 1, want)
		}
	}
	var events int
	if err := database.QueryRow(`SELECT COUNT(*) FROM api_key_usage_events WHERE api_key_id = ?`, old.ID).Scan(&events); err != nil || events != 0 {
		t.Fatalf("purged child left %d usage events (%v)", events, err)
	}
	// The delete trigger archives every key; a purged CI key must not fill the list with tombstones.
	var tombstones int
	if err := database.QueryRow(`SELECT COUNT(*) FROM api_key_tombstones WHERE id = ?`, old.ID).Scan(&tombstones); err != nil || tombstones != 0 {
		t.Fatalf("purged child left %d tombstones (%v)", tombstones, err)
	}
}
