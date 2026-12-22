// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package unseal

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/base64"
	"errors"
	"fmt"
	"testing"
	"time"

	clusterc "github.com/therealmcsparrow/mcharbor/core/contracts/cluster"
	"github.com/therealmcsparrow/mcharbor/core/encryption"
	core "github.com/therealmcsparrow/mcharbor/core/unseal"
)

const clusterSecret = "one secret for every node"

// node is one McHarbor process on the fixture's database, with its own memory and data dir.
func (f *fixture) node(t *testing.T, id, secret, dataDir string, enc *encryption.Service) *Service {
	t.Helper()
	ring := &fakeRing{loaded: true, enc: enc, shared: f.ring}
	ctl, err := core.Boot(context.Background(), core.BootDeps{DB: f.db, Enc: enc, DataDir: dataDir, NodeID: id, Driver: "postgres", Secret: secret,
		MasterSource: encryption.MasterSourceDataDir, PostUnseal: func(ctx context.Context) error { return ring.Reload(ctx) }})
	if err != nil {
		t.Fatal(err)
	}
	return NewService(Deps{Controller: ctl, Ring: ring, Driver: "postgres"})
}

func pass(t *testing.T, nodes ...*Service) {
	t.Helper()
	// Two rounds: one node leaves something in the database, the other picks it up.
	for range 2 {
		for _, n := range nodes {
			if err := n.nodeOnce(context.Background()); err != nil {
				t.Fatalf("%s: %v", n.ctl().NodeID(), err)
			}
		}
	}
}

func (f *fixture) opens(t *testing.T, n *Service) {
	t.Helper()
	if got, err := n.enc().Decrypt(f.v2); err != nil || got != "v2 value" {
		t.Fatalf("%s: stored value = %q, %v", n.ctl().NodeID(), got, err)
	}
}

// twoNodes is an install on a shared database with the seal turned on from node a while b runs.
func twoNodes(t *testing.T, openers Openers) (*fixture, *Service, *Service, EnableResult) {
	t.Helper()
	f := newFixture(t)
	bEnc := encryption.NewSealed()
	if err := bEnc.InstallMaster(f.enc.KeyMaterial()); err != nil {
		t.Fatal(err)
	}
	if err := bEnc.LoadRing(f.ring.snapshot()); err != nil {
		t.Fatal(err)
	}
	bDir := t.TempDir()
	if err := encryption.ReplaceKeyFile(bDir, f.enc.KeyMaterial()); err != nil {
		t.Fatal(err)
	}
	a, b := f.node(t, "a", clusterSecret, f.dataDir, f.enc), f.node(t, "b", clusterSecret, bDir, bEnc)
	a.d.Cluster = fakeCluster{peers: []clusterc.Instance{{ID: "a", Alive: true, Self: true}, {ID: "b", Alive: true}}}
	if _, err := a.Enable(context.Background(), "admin", EnableInput{Openers: openers}); !errors.Is(err, errClusterUnsupported) {
		t.Fatalf("enable while node b never reported its seal state = %v", err)
	}
	pass(t, a, b)
	res, err := a.Enable(context.Background(), "admin", EnableInput{Openers: openers})
	if err != nil {
		t.Fatal(err)
	}
	return f, a, b, res
}

// TestClusterFollowsTheSeal guards a cluster through the seal's life: turning it on, sealing and unsealing
// on one node reach the other, a restarted node is unsealed by its peer, and turning it off reaches both.
func TestClusterFollowsTheSeal(t *testing.T) {
	f, a, b, _ := twoNodes(t, Openers{Passphrase: pass1})
	ctx := context.Background()
	pass(t, a, b)
	if b.ctl().State() != core.StateUnsealed || encryption.KeyFileExists(b.ctl().DataDir()) {
		t.Fatalf("after enable on a: b is %s, its old key file present %v", b.ctl().State(), encryption.KeyFileExists(b.ctl().DataDir()))
	}
	f.opens(t, b)

	if err := a.SealNow(ctx); err != nil {
		t.Fatal(err)
	}
	pass(t, b, a, b)
	if !a.ctl().Sealed() || !b.ctl().Sealed() {
		t.Fatalf("after seal now on a: a %s, b %s; b must seal and never hand the key back", a.ctl().State(), b.ctl().State())
	}
	if _, err := b.Unseal(ctx, Credential{Passphrase: pass1}); err != nil {
		t.Fatal(err)
	}
	pass(t, a, b)
	if a.ctl().Sealed() {
		t.Fatal("unsealing b must unseal a")
	}
	f.opens(t, a)

	restarted := f.node(t, "b", clusterSecret, b.ctl().DataDir(), encryption.NewSealed())
	pass(t, restarted, a)
	if restarted.ctl().Sealed() {
		t.Fatal("a restarted node was not unsealed by its peer")
	}
	f.opens(t, restarted)
	_, method := restarted.ctl().Since()
	if method != MethodHandover {
		t.Fatalf("method = %q", method)
	}

	if _, err := a.Rekey(ctx, "admin", RekeyInput{Credential: Credential{Passphrase: pass1}, New: Openers{Passphrase: pass2}, Confirm: ConfirmRekey}); err != nil {
		t.Fatal(err)
	}
	pass(t, a, restarted)
	if restarted.ctl().Sealed() || !bytes.Equal(restarted.enc().KeyMaterial(), a.enc().KeyMaterial()) {
		t.Fatal("after a rekey on a, b must hold the new master")
	}
	if _, err := a.Disable(ctx, "admin", DisableInput{Credential: Credential{Passphrase: pass2}, Confirm: ConfirmDisable}); err != nil {
		t.Fatal(err)
	}
	pass(t, a, restarted)
	if restarted.ctl().State() != core.StateDisabled {
		t.Fatalf("after disable on a: b is %s", restarted.ctl().State())
	}
	f.opens(t, restarted)
}

// TestAStaleWriteNeverOverwritesANewSeal: "seal now", a settings change or a new passphrase on one node
// reads the seal, works for a moment and writes. If another node replaced the master in between, writing
// the old record back would leave a seal that no credential opens.
func TestAStaleWriteNeverOverwritesANewSeal(t *testing.T) {
	_, a, b, _ := twoNodes(t, Openers{Passphrase: pass1})
	ctx := context.Background()
	stale, err := b.store().Config(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := a.Rekey(ctx, "admin", RekeyInput{Credential: Credential{Passphrase: pass1}, Confirm: ConfirmRekey,
		New: Openers{Passphrase: "another passphrase of length"}, KeepDataKey: true}); err != nil {
		t.Fatal(err)
	}
	err = b.store().Tx(ctx, func(tx *sql.Tx) error { return b.store().SaveConfigTx(ctx, tx, &stale) })
	if !errors.Is(err, core.ErrSealChanged) {
		t.Fatalf("a write from before the rekey = %v, want ErrSealChanged", err)
	}
	now, err := b.store().Config(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if _, found, err := b.store().EnvelopeOfKind(ctx, now.SealID, core.KindPassphrase); err != nil || !found || now.SealID == stale.SealID {
		t.Fatalf("the new seal was damaged: found %v, %v", found, err)
	}
}

// TestOnlyTrustedNodesGetTheKey guards the handover: a node that does not know MCHARBOR_SECRET gets nothing,
// a payload opens only in the process it was made for, and the master is never readable in the database.
func TestOnlyTrustedNodesGetTheKey(t *testing.T) {
	f, a, b, _ := twoNodes(t, Openers{Passphrase: pass1})
	stranger := f.node(t, "stranger", "a guessed secret", t.TempDir(), encryption.NewSealed())
	pass(t, a, b, stranger)
	if !stranger.ctl().Sealed() {
		t.Fatal("a node without the install's secret was handed the key")
	}

	peer := f.node(t, "c", clusterSecret, t.TempDir(), encryption.NewSealed())
	if err := peer.nodeOnce(context.Background()); err != nil {
		t.Fatal(err)
	}
	if err := a.nodeOnce(context.Background()); err != nil {
		t.Fatal(err)
	}
	var payload, from string
	if err := f.db.QueryRow(`SELECT handover_payload, handover_pub_from FROM seal_node_state WHERE id = 'c'`).Scan(&payload, &from); err != nil || payload == "" {
		t.Fatalf("no payload was left for c: %v", err)
	}
	master := a.enc().KeyMaterial()
	for _, form := range []string{string(master), base64.StdEncoding.EncodeToString(master), fmt.Sprintf("%x", master)} {
		if bytes.Contains([]byte(payload), []byte(form)) {
			t.Fatal("the master is readable in the handover row")
		}
	}
	cfg := f.configOf(t, a)
	for name, key := range map[string]*core.NodeKey{"another node": b.ctl().NodeKey(), "another process of c": f.node(t, "c", clusterSecret, t.TempDir(), encryption.NewSealed()).ctl().NodeKey()} {
		if _, err := key.OpenFrom(core.HandoverMaster, cfg.SealID, cfg.SealGeneration, from, payload); !errors.Is(err, core.ErrHandover) {
			t.Fatalf("%s opened the payload: %v", name, err)
		}
	}
	if _, err := peer.ctl().NodeKey().OpenFrom(core.HandoverMaster, cfg.SealID, cfg.SealGeneration+1, from, payload); !errors.Is(err, core.ErrHandover) {
		t.Fatalf("a payload from before a seal-now opened after it: %v", err)
	}
}

func (f *fixture) configOf(t *testing.T, n *Service) core.Config {
	t.Helper()
	cfg, err := n.store().Config(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	return cfg
}

// TestPairingNeedsTheCode guards the stricter setting: a restarted node waits until an administrator names
// it with the code it shows.
func TestPairingNeedsTheCode(t *testing.T) {
	f, a, b, _ := twoNodes(t, Openers{Passphrase: pass1})
	ctx := context.Background()
	pass(t, a, b)
	if _, err := a.UpdateSettings(ctx, "admin", SettingsInput{Credential: Credential{Passphrase: pass1}, PeerHandover: core.PeerHandoverPairing, ResetWithoutPassphrase: core.ResetAllowed}); err != nil {
		t.Fatal(err)
	}
	c := f.node(t, "c", clusterSecret, t.TempDir(), encryption.NewSealed())
	pass(t, c, a, b)
	st, err := c.Status(ctx)
	if err != nil || !c.ctl().Sealed() || len(st.PairingCode) != 8 {
		t.Fatalf("in pairing mode: sealed %v, status %+v, %v", c.ctl().Sealed(), st, err)
	}
	if err := a.Handover(ctx, "c", "00000000"); !errors.Is(err, errPairing) {
		t.Fatalf("a wrong code = %v", err)
	}
	if err := a.Handover(ctx, "nobody", st.PairingCode); !errors.Is(err, errNoPeer) {
		t.Fatalf("an unknown node = %v", err)
	}
	if err := a.Handover(ctx, "c", " "+st.PairingCode[:4]+"-"+st.PairingCode[4:]); err != nil {
		t.Fatal(err)
	}
	pass(t, c)
	if c.ctl().Sealed() {
		t.Fatal("the right code did not unseal the node")
	}
}

// TestSharesMayArriveOnDifferentNodes guards a quorum behind a load balancer: each holder may reach another
// node, a share is never readable in the database, and a lost collector does not block the next try.
func TestSharesMayArriveOnDifferentNodes(t *testing.T) {
	f, a, b, res := twoNodes(t, Openers{Mode: core.ModeShamir, ShareThreshold: 2, ShareCount: 3})
	ctx := context.Background()
	pass(t, a, b)
	if err := a.SealNow(ctx); err != nil {
		t.Fatal(err)
	}
	pass(t, a, b)
	if _, err := a.SubmitShare(ctx, res.Shares[0]); err != nil {
		t.Fatal(err)
	}
	st, err := b.Status(ctx)
	if err != nil || st.Shares == nil || st.Shares.Have != 1 || st.Shares.Need != 2 {
		t.Fatalf("progress on the other node = %+v, %v", st.Shares, err)
	}
	got, err := b.SubmitShare(ctx, res.Shares[1])
	if err != nil || got.Progress.Have != 2 {
		t.Fatalf("a share on the other node = %+v, %v", got, err)
	}
	if _, err := b.SubmitShare(ctx, res.Shares[1]); !errors.Is(err, errShareDuplicate) {
		t.Fatalf("the same share twice = %v", err)
	}
	var payload string
	if err := f.db.QueryRow(`SELECT payload FROM seal_share_submissions`).Scan(&payload); err != nil {
		t.Fatal(err)
	}
	if raw, err := base64.StdEncoding.DecodeString(payload); err != nil || bytes.Contains(raw, []byte("MHS1")) {
		t.Fatal("a share is readable in the database")
	}
	pass(t, a, b)
	if a.ctl().Sealed() || b.ctl().Sealed() {
		t.Fatalf("after the quorum: a %s, b %s", a.ctl().State(), b.ctl().State())
	}

	if err := b.SealNow(ctx); err != nil {
		t.Fatal(err)
	}
	pass(t, a, b)
	if _, err := a.SubmitShare(ctx, res.Shares[0]); err != nil {
		t.Fatal(err)
	}
	reborn := f.node(t, "a", clusterSecret, t.TempDir(), encryption.NewSealed())
	pass(t, reborn, b)
	if got, err := reborn.SubmitShare(ctx, res.Shares[1]); err != nil || got.Progress.Have != 1 {
		t.Fatalf("after the collecting node restarted = %+v, %v; want a new session", got, err)
	}
	// Now the collecting node stops for good: the next holder's node takes over instead of sending a share
	// to nobody.
	if _, err := f.db.Exec(`UPDATE seal_node_state SET heartbeat_at = ? WHERE id = 'a'`, time.Now().Add(-time.Hour).UTC().Format(time.RFC3339Nano)); err != nil {
		t.Fatal(err)
	}
	if got, err := b.SubmitShare(ctx, res.Shares[1]); err != nil || got.Progress.Have != 1 {
		t.Fatalf("after the collecting node died = %+v, %v; want a new session here", got, err)
	}
	if got, err := b.SubmitShare(ctx, res.Shares[2]); err != nil || !got.Unsealed {
		t.Fatalf("the new session = %+v, %v", got, err)
	}
}
