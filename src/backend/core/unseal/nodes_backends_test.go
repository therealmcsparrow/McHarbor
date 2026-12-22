// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package unseal

import (
	"context"
	"database/sql"
	sqldriver "database/sql/driver"
	"errors"
	"os"
	"testing"
	"time"

	"github.com/therealmcsparrow/mcharbor/core/db"
	"github.com/therealmcsparrow/mcharbor/core/sqldialect"
	"github.com/therealmcsparrow/mcharbor/core/telemetry"
)

// TestNodeStoreOnEveryBackend runs what nodes say to each other against each database a cluster can use;
// a server is used only when its DSN variable is set.
func TestNodeStoreOnEveryBackend(t *testing.T) {
	for driver, env := range map[db.Driver]string{db.DriverSQLite: "", db.DriverPostgres: "MCHARBOR_TEST_PG_DSN", db.DriverMySQL: "MCHARBOR_TEST_MYSQL_DSN", db.DriverMSSQL: "MCHARBOR_TEST_MSSQL_DSN"} {
		t.Run(string(driver), func(t *testing.T) {
			cfg := db.Config{Driver: driver, DSN: os.Getenv(env), Path: t.TempDir() + "/n.db", Wrap: asInProduction}
			if env != "" && cfg.DSN == "" {
				t.Skip(env + " not set")
			}
			database, err := db.Open(cfg)
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() {
				if err := database.Close(); err != nil {
					t.Error(err)
				}
			})
			if err := db.Migrate(database, driver); err != nil {
				t.Fatal(err)
			}
			exerciseNodes(t, database)
		})
	}
}

// asInProduction rewrites the queries for the server, as main_wiring.go does.
func asInProduction(c sqldriver.Connector, backend db.Driver) sqldriver.Connector {
	d, ok := map[db.Driver]telemetry.Dialect{
		db.DriverPostgres: {Rewrite: sqldialect.Postgres, Args: sqldialect.PostgresArgs, Value: sqldialect.PostgresValue},
		db.DriverMySQL:    {Rewrite: sqldialect.MySQL, Args: sqldialect.MySQLArgs, Retry: sqldialect.MySQLRetry},
		db.DriverMSSQL:    {Rewrite: sqldialect.MSSQL, Args: sqldialect.MSSQLArgs, Value: sqldialect.MSSQLValue},
	}[backend]
	if !ok {
		return c
	}
	return telemetry.WrapDBConnectorWithDialect(c, string(backend), d)
}

func exerciseNodes(t *testing.T, database *sql.DB) {
	t.Helper()
	ctx, s := context.Background(), NewStore(database)
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	if _, err := database.Exec(`DELETE FROM seal_config`); err != nil { // left by an earlier run on a server
		t.Fatal(err)
	}
	cfg := Config{State: ConfigEnabled, Mode: ModeShamir, SealID: NewID(), MasterCheck: "mc", ShareThreshold: 2, ShareCount: 2,
		ShareVerifiers: []string{"a", "b"}, SealGeneration: 7, PeerHandover: PeerHandoverAutomatic, ResetWithoutPassphrase: ResetAllowed}
	must(s.Tx(ctx, func(tx *sql.Tx) error { return s.SaveConfigTx(ctx, tx, &cfg) }))
	outdated := cfg
	must(s.Tx(ctx, func(tx *sql.Tx) error { return s.SaveConfigTx(ctx, tx, &cfg) }))
	if err := s.Tx(ctx, func(tx *sql.Tx) error { return s.SaveConfigTx(ctx, tx, &outdated) }); !errors.Is(err, ErrSealChanged) {
		t.Fatalf("writing an outdated seal record = %v, want ErrSealChanged", err)
	}
	a, err := NewNodeKey("a-"+NewID(), "secret")
	must(err)
	b, err := NewNodeKey("b-"+NewID(), "secret")
	must(err)
	must(s.Beat(ctx, a, StateUnsealed))
	must(s.Beat(ctx, b, StateSealed))
	must(s.Beat(ctx, b, StateSealed))
	var peer NodeRow
	nodes, err := s.Nodes(ctx)
	must(err)
	for _, n := range nodes {
		if n.ID == b.NodeID {
			peer = n
		}
	}
	if !a.Trusts(peer) || !peer.Alive(time.Now()) || peer.State != StateSealed {
		t.Fatalf("peer row = %+v", peer)
	}
	stale := cfg
	stale.SealGeneration--
	if left, err := s.LeaveHandover(ctx, peer, a.NodeID, a.Public(), "p", stale); err != nil || left {
		t.Fatalf("a handover for an older generation was stored: %v, %v", left, err)
	}
	if left, err := s.LeaveHandover(ctx, peer, a.NodeID, a.Public(), "payload", cfg); err != nil || !left {
		t.Fatalf("LeaveHandover = %v, %v", left, err)
	}
	must(s.Beat(ctx, b, StateSealed))
	if row, ok, err := s.TakeHandover(ctx, b); err != nil || !ok || row.Payload != "payload" || row.PayloadFrom != a.Public() {
		t.Fatalf("TakeHandover = %+v, %v, %v", row, ok, err)
	}
	if _, ok, err := s.TakeHandover(ctx, b); err != nil || ok {
		t.Fatalf("a handover was taken twice: %v, %v", ok, err)
	}

	want := func(owner string) *ShareSession {
		return &ShareSession{Purpose: "unseal", Owner: owner, Need: 2, ExpiresAt: time.Now().Add(time.Minute)}
	}
	if got, ok, err := s.OpenShareSession(ctx, cfg.SealID, want("a")); err != nil || !ok || got.Owner != "a" {
		t.Fatalf("OpenShareSession = %+v, %v, %v", got, ok, err)
	}
	if got, _, err := s.OpenShareSession(ctx, cfg.SealID, want("b")); err != nil || got.Owner != "a" {
		t.Fatalf("a second node took the session over: %+v, %v", got, err)
	}
	must(s.CountShares(ctx, cfg.SealID, 1))
	must(s.SendShare(ctx, cfg.SealID, 2, b.Public(), "x", "b"))
	if err := s.SendShare(ctx, cfg.SealID, 2, b.Public(), "x", "b"); !errors.Is(err, ErrShareUnderway) {
		t.Fatalf("the same share number twice = %v", err)
	}
	if got, ok, err := s.OpenShareSession(ctx, cfg.SealID, nil); err != nil || !ok || got.Have != 2 {
		t.Fatalf("progress = %+v, %v, %v", got, ok, err)
	}
	sent, err := s.CollectShares(ctx, cfg.SealID)
	if err != nil || len(sent) != 1 {
		t.Fatalf("CollectShares = %d, %v", len(sent), err)
	}
	must(s.DropShare(ctx, sent[0].ID))
	must(s.CloseShareSession(ctx, cfg.SealID))
	if _, ok, err := s.OpenShareSession(ctx, cfg.SealID, nil); err != nil || ok {
		t.Fatalf("a closed session is still open: %v, %v", ok, err)
	}
}
