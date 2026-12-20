// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package environments

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/base64"
	"log/slog"
	"path/filepath"
	"testing"

	_ "modernc.org/sqlite"

	"github.com/therealmcsparrow/mcharbor/core/db"
	"github.com/therealmcsparrow/mcharbor/core/docker"
	"github.com/therealmcsparrow/mcharbor/core/encryption"
)

// TestUpdateKeepsTLSVaultLinksItDoesNotRewrite: the TLS columns are linkable, so an edit that
// leaves the certificate alone must keep its vault link, and rewriting one value drops only
// that value's link, so it is never shadowed by a stale vault copy.
func TestUpdateKeepsTLSVaultLinksItDoesNotRewrite(t *testing.T) {
	database, err := sql.Open("sqlite", "file:"+filepath.Join(t.TempDir(), "links.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := database.Close(); err != nil {
			t.Errorf("closing db: %v", err)
		}
	})
	database.SetMaxOpenConns(1)
	if err := db.Migrate(database, db.DriverSQLite); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	mustExec(t, database, `PRAGMA foreign_keys = OFF`)
	mustExec(t, database, `INSERT INTO environments (id, name, connection_type, host, port,
		tls_ca_secret_id, tls_cert_secret_id, tls_key_secret_id, ssh_key_secret_id)
		VALUES ('e1', 'prod', 'tls', 'daemon', 2376, 'sec-ca', 'sec-cert', 'sec-key', 'sec-ssh')`)
	enc, err := encryption.New(t.TempDir(), base64.StdEncoding.EncodeToString(bytes.Repeat([]byte{9}, 32)))
	if err != nil {
		t.Fatal(err)
	}
	svc := NewService(database, docker.NewClientPool(database, nil, slog.Default()), nil, enc)

	pointers := func() [4]string {
		t.Helper()
		var out [4]sql.NullString
		if err := database.QueryRowContext(context.Background(), `SELECT tls_ca_secret_id, tls_cert_secret_id,
			tls_key_secret_id, ssh_key_secret_id FROM environments WHERE id = 'e1'`).Scan(&out[0], &out[1], &out[2], &out[3]); err != nil {
			t.Fatal(err)
		}
		return [4]string{out[0].String, out[1].String, out[2].String, out[3].String}
	}

	renamed := "prod-1"
	if _, err := svc.Update(context.Background(), "e1", UpdateRequest{Name: &renamed}); err != nil {
		t.Fatal(err)
	}
	if got := pointers(); got != [4]string{"sec-ca", "sec-cert", "sec-key", "sec-ssh"} {
		t.Fatalf("an edit that left the TLS material alone dropped links: %v", got)
	}

	key := "-----BEGIN PRIVATE KEY-----\nnew\n-----END PRIVATE KEY-----"
	if _, err := svc.Update(context.Background(), "e1", UpdateRequest{TLSKey: &key}); err != nil {
		t.Fatal(err)
	}
	if got := pointers(); got != [4]string{"sec-ca", "sec-cert", "", "sec-ssh"} {
		t.Fatalf("rewriting the key: pointers = %v, want only the key link dropped", got)
	}
}
