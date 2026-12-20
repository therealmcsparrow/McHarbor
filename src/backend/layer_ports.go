// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package main

import (
	"context"
	"database/sql"
	"net/http"

	"github.com/therealmcsparrow/mcharbor/core/db"
	coredemo "github.com/therealmcsparrow/mcharbor/core/demo"
	"github.com/therealmcsparrow/mcharbor/core/docker"
	"github.com/therealmcsparrow/mcharbor/core/encryption"
	"github.com/therealmcsparrow/mcharbor/core/nodelink"
	coresecrets "github.com/therealmcsparrow/mcharbor/core/secrets"
)

// nodeRelay adapts the node link to the port core/docker declares, so the Docker pool
// never imports core/nodelink.
type nodeRelay struct{ link *nodelink.Link }

// Transport routes envID's Docker calls through the link.
func (r nodeRelay) Transport(envID string) http.RoundTripper { return r.link.Transport(envID) }

// RemoteNode names the node holding envID's agent, when another node holds it.
func (r nodeRelay) RemoteNode(ctx context.Context, envID string) (string, bool) {
	owner, ok := r.link.RemoteOwner(ctx, envID)
	return owner.NodeID, ok
}

// dockerRelay returns the pool option for link, or none when there is no link.
func dockerRelay(link *nodelink.Link) docker.PoolOption {
	if link == nil {
		return nil
	}
	return docker.WithNodeRelay(nodeRelay{link: link})
}

// dockerCredentials opens a TLS environment's certificate and key through the vault, which
// follows a link to a vault secret or decrypts the stored value, so core/docker never imports it.
func dockerCredentials(database *sql.DB, enc *encryption.Service) docker.PoolOption {
	if database == nil || enc == nil {
		return nil
	}
	vault := coresecrets.NewService(database, enc, nil)
	return docker.WithCredentialReader(func(ctx context.Context, envID, envName, column string, pointer sql.NullString, stored string) (string, error) {
		return vault.ReadCredential(ctx, coresecrets.LinkTarget{
			Table: "environments", RowID: envID, Field: column, RowName: envName, EnvironmentID: envID,
		}, pointer, stored)
	})
}

// demoBootDatabase is the boot override every dbconfig.Resolve call passes: a demo.json
// marker pins demo.db ahead of every other database source.
func demoBootDatabase(dataDir string) (db.Config, bool, error) {
	marker, err := coredemo.Load(dataDir)
	if err != nil || marker == nil {
		return db.Config{}, false, err
	}
	if err := coredemo.PrepareDatabase(dataDir); err != nil {
		return db.Config{}, true, err
	}
	return db.Config{Driver: db.DriverSQLite, Path: coredemo.DatabasePath(dataDir)}, true, nil
}

var _ docker.NodeRelay = nodeRelay{}
