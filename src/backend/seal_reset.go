// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package main

import (
	"context"
	"database/sql"
	"flag"
	"fmt"
	"io"
	"os"
	"sort"

	"github.com/therealmcsparrow/mcharbor/core/apppaths"
	"github.com/therealmcsparrow/mcharbor/core/audit"
	"github.com/therealmcsparrow/mcharbor/core/bootstrapfs"
	"github.com/therealmcsparrow/mcharbor/core/db"
	"github.com/therealmcsparrow/mcharbor/core/dbconfig"
	"github.com/therealmcsparrow/mcharbor/core/encryption"
	"github.com/therealmcsparrow/mcharbor/core/unseal"
	"github.com/therealmcsparrow/mcharbor/modules/encryptionkeys"
)

// runSealReset is the last resort when every seal credential is lost: it throws away everything the lost
// key protects and starts over with a new key and the seal off. It is a local command on a stopped
// instance, never a route, so a hijacked session cannot destroy an install's secrets.
func runSealReset(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("seal-reset", flag.ContinueOnError)
	fs.SetOutput(stderr)
	understood := fs.Bool("i-understand-data-loss", false, "required: every stored secret, credential, second factor and workflow definition is lost")
	whileRunning := fs.String("while-running", "", "reset even though McHarbor answers on this host; must name the instance id")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if !*understood {
		sayln(stderr, "seal-reset destroys every stored secret, credential, second factor and workflow definition of this install.")
		sayln(stderr, "Try the recovery key, a node that is still unsealed, an auto-unseal file or the spare shares first.")
		sayln(stderr, "To go ahead, take a copy of the database and the data directory and add --i-understand-data-loss.")
		return 2
	}
	fail := func(what string, err error) int {
		sayln(stderr, "seal-reset: "+what+":", err)
		return 1
	}
	dataDir := apppaths.DataDir()
	if !secretFromOperator() {
		s, err := bootstrapfs.EnsureSecret(dataDir)
		if err != nil {
			return fail("reading the instance secret", err)
		}
		if err := os.Setenv("MCHARBOR_SECRET", s); err != nil {
			return fail("reading the instance secret", err)
		}
	}
	cfg, err := loadConfig()
	if err != nil {
		return fail("loading configuration", err)
	}
	dbCfg, _, err := dbconfig.Resolve(cfg, encryption.NewSealed(), demoBootDatabase)
	if err != nil {
		return fail("resolving the database", err)
	}
	database, err := db.Open(dbCfg)
	if err != nil {
		return fail("opening the database", err)
	}
	defer func() {
		if err := database.Close(); err != nil {
			sayln(stderr, "seal-reset: closing the database:", err)
		}
	}()
	if err := db.Migrate(database, dbCfg.Driver); err != nil {
		return fail("bringing the schema up to date", err)
	}
	ctx := context.Background()
	store := unseal.NewStore(database)
	seal, err := store.Config(ctx)
	if err != nil {
		return fail("reading the seal", err)
	}
	if !seal.Enabled() {
		sayln(stderr, "seal-reset: the vault seal is not turned on; nothing was changed")
		return 1
	}
	if code := refuseWhileRunning(ctx, cfg, database, *whileRunning, stderr); code != 0 {
		return code
	}
	if !confirm(stdin, stderr, "Type RESET to destroy every stored secret of this install: ", "RESET") {
		sayln(stderr, "seal-reset: not confirmed; nothing was changed")
		return 1
	}

	key, err := newMasterFor(dataDir, cfg.EncryptionKey)
	if err != nil {
		return fail("making a new key", err)
	}
	defer clear(key)
	cleared, err := resetSeal(ctx, database, dbCfg.Driver, store, seal)
	if err != nil {
		if cfg.EncryptionKey == "" { // the new key belongs to a reset that did not happen
			if rmErr := encryption.RemoveKeyFile(dataDir); rmErr != nil {
				sayln(stderr, "seal-reset: removing the unused new key file:", rmErr)
			}
		}
		return fail("the database is unchanged", err)
	}
	enc := encryption.NewSealed()
	if err := enc.InstallMaster(key); err != nil {
		return fail("installing the new key", err)
	}
	if err := dbconfig.ConvertToMaster(dataDir, enc); err != nil {
		sayln(stderr, "seal-reset: moving database.json to the new key failed; the next start finishes it:", err)
	}
	if err := audit.NewLogger(database, cfg.Secret).RecordContext(ctx, "", localActor(), audit.Entry{
		Action: unseal.ActionReset, Severity: "error", EntityType: "seal", EntityID: unseal.ConfigRowID,
		Details: fmt.Sprintf("the vault seal was reset from the host and %d kinds of sealed values were destroyed", len(cleared)),
	}); err != nil {
		sayln(stderr, "seal-reset: writing the audit row failed:", err)
	}
	names := make([]string, 0, len(cleared))
	for name, n := range cleared {
		if n > 0 {
			names = append(names, name)
		}
	}
	sort.Strings(names)
	for _, name := range names {
		sayf(stdout, "  %-50s %d\n", name, cleared[name])
	}
	sayln(stdout, "The vault seal is off and McHarbor has a new key. Start it, then enter every credential again.")
	sayln(stdout, "Vault secrets are still listed, and each stays unreadable until you give it a new value.")
	sayln(stdout, "Agents need a new token, and users who had two-factor sign-in must set it up again.")
	return 0
}

// newMasterFor returns the key the next start will load: the operator's own, or a new key file.
func newMasterFor(dataDir, envKey string) ([]byte, error) {
	if envKey != "" {
		key, _, err := encryption.LoadMaster(dataDir, envKey)
		return key, err
	}
	key, err := unseal.RandomKey()
	if err != nil {
		return nil, err
	}
	return key, encryption.ReplaceKeyFile(dataDir, key)
}

func resetSeal(ctx context.Context, database *sql.DB, driver db.Driver, store *unseal.Store, seal unseal.Config) (map[string]int64, error) {
	registry, err := encryptionkeys.LiveRegistry(ctx, database, driver)
	if err != nil {
		return nil, err
	}
	// Without the plugins' declarations their JSON cells are cleared whole, which loses settings beside a
	// secret but never leaves one unreadable.
	found, err := encryptionkeys.DiscoverPluginRules(ctx, database, driver, registry, nil)
	if err != nil {
		return nil, err
	}
	for _, r := range found.Rules {
		found.Skipped = append(found.Skipped, encryptionkeys.SkippedTable{Table: r.Table, Columns: []string{r.Value}})
	}
	var cleared map[string]int64
	err = store.Tx(ctx, func(tx *sql.Tx) error {
		if cleared, err = encryptionkeys.WipeSealedValues(ctx, tx, driver, registry, found.Skipped); err != nil {
			return err
		}
		// The key check compares every start's key with the one the database was written with.
		if _, err := tx.ExecContext(ctx, `DELETE FROM cluster_state WHERE name = ?`, "encryption_key_check"); err != nil {
			return fmt.Errorf("clearing the key check: %w", err)
		}
		if err := store.DeleteEnvelopesTx(ctx, tx, ""); err != nil {
			return err
		}
		return store.FinishDisableTx(ctx, tx, seal)
	})
	return cleared, err
}
