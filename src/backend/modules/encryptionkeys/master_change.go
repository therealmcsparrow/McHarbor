// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package encryptionkeys

import (
	"context"
	"database/sql"
	"encoding/base64"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"os"
	"slices"
	"time"

	"github.com/therealmcsparrow/mcharbor/core/audit"
	clusterc "github.com/therealmcsparrow/mcharbor/core/contracts/cluster"
	"github.com/therealmcsparrow/mcharbor/core/db"
	"github.com/therealmcsparrow/mcharbor/core/dbconfig"
	"github.com/therealmcsparrow/mcharbor/core/encryption"
	"github.com/therealmcsparrow/mcharbor/core/unseal"
)

// Audit actions of a master key change made in the interface, all at warning severity.
const (
	ActionMasterPrepare = "encryption.master_prepare"
	ActionMasterCancel  = "encryption.master_cancel"
	ActionMasterChanged = "encryption.master_changed"
)

// Refusals of a master key change; the handler gives each its own code.
var (
	ErrMasterSealOn        = errors.New("encryptionkeys: the vault seal is on; it replaces the master key itself")
	ErrMasterDemo          = errors.New("encryptionkeys: the master key cannot be changed in demo mode")
	ErrMasterPending       = errors.New("encryptionkeys: a master key change is already waiting")
	ErrMasterNoPending     = errors.New("encryptionkeys: there is no master key change to cancel")
	ErrMasterInUse         = errors.New("encryptionkeys: a server already runs on the new master key")
	ErrMasterPreviousInUse = errors.New("encryptionkeys: stored values still need the previous master key")
	ErrMasterNodesOffline  = errors.New("encryptionkeys: a server of this install is offline")
	ErrMasterBusy          = errors.New("encryptionkeys: another change of the master key is running")
	ErrMasterUnavailable   = errors.New("encryptionkeys: this build cannot change the master key")
)

// masterFollowInterval is how often a server looks at a waiting change.
const masterFollowInterval = 15 * time.Second

// masterForgetAfter is how long a silent server still counts as part of the install.
const masterForgetAfter = 24 * time.Hour

// masterPruneInterval spaces the check whether the old key can go: it reads every sealed column.
const masterPruneInterval = 5 * time.Minute

// masterSlotWait bounds the wait for a vault seal operation that is running on this node.
const masterSlotWait = 5 * time.Second

// MasterChangerDeps is what a master key change needs from the platform.
type MasterChangerDeps struct {
	DB      *sql.DB
	Enc     *encryption.Service
	Ring    *Reloader
	Rekeyer *Rekeyer
	Control *unseal.Controller
	NodeID  string
	Source  string
	// Previous reports what still needs an older master; such a key would be lost by another change.
	Previous func(context.Context) (PreviousReport, error)
	// Members lists the servers on this database; nil means this one alone.
	Members func(context.Context) ([]clusterc.Instance, error)
	Demo    func() bool
	Audit   func(context.Context, audit.Entry)
	// Rewrapped runs once this node moved the ring to the new master.
	Rewrapped func(context.Context)
	Logger    *slog.Logger
}

// MasterChanger changes the master key while the vault seal is off. The old master is kept only sealed
// under the new one, in the vault seal's previous-master envelope, which every boot already loads: a
// restart on the new key re-wraps the ring from it, and a restart on the old key finds nothing changed.
type MasterChanger struct {
	d     MasterChangerDeps
	store *Store
	now   func() time.Time
	// pruned is when this node last checked whether the old key can go.
	pruned time.Time
	// afterStep is a test seam: an error stops a live change after the named step, like a crash.
	afterStep func(step string) error
}

// NewMasterChanger returns a MasterChanger over d.
func NewMasterChanger(d MasterChangerDeps) *MasterChanger {
	if d.Logger == nil {
		d.Logger = slog.Default()
	}
	return &MasterChanger{d: d, store: NewStore(d.DB), now: time.Now}
}

// MasterNode is one server of the install and whether it runs on the new master key yet.
type MasterNode struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	Alive bool   `json:"alive"`
	Done  bool   `json:"done"`
}

// MasterChangeStatus is the waiting change as the status page shows it, and how the next would run.
type MasterChangeStatus struct {
	// Supported is false with the vault seal on, in demo mode, or in a build without the seal.
	Supported bool `json:"supported"`
	// Live means McHarbor owns the key file and replaces it without a restart.
	Live      bool         `json:"live"`
	Pending   bool         `json:"pending"`
	StartedAt string       `json:"startedAt,omitempty"`
	Nodes     []MasterNode `json:"nodes"`
}

// MasterChangeInput starts a change; AcceptOffline goes on while a known server is offline.
type MasterChangeInput struct {
	AcceptOffline bool `json:"acceptOffline,omitempty"`
}

// MasterChangeResult carries the new key once, base64, when the operator has to put it in place.
type MasterChangeResult struct {
	Live      bool   `json:"live"`
	MasterKey string `json:"masterKey,omitempty"`
}

// members lists the servers that take part. SQLite has one by definition, and a recreated container gets a
// new id, so its old row must not count; on a shared database a server silent for masterForgetAfter is gone.
func (m *MasterChanger) members(ctx context.Context) ([]clusterc.Instance, error) {
	if driver := m.d.Control.Driver(); m.d.Members != nil && driver != "" && driver != string(db.DriverSQLite) {
		list, err := m.d.Members(ctx)
		if err != nil {
			return nil, fmt.Errorf("listing the servers: %w", err)
		}
		list = slices.DeleteFunc(list, func(i clusterc.Instance) bool {
			seen, err := time.Parse(time.RFC3339Nano, i.HeartbeatAt)
			return !i.Alive && !i.Self && err == nil && m.now().Sub(seen) > masterForgetAfter
		})
		if len(list) > 0 {
			return list, nil
		}
	}
	return []clusterc.Instance{{ID: m.d.NodeID, Hostname: m.d.NodeID, Alive: true, Self: true}}, nil
}

func (m *MasterChanger) live(members []clusterc.Instance) bool {
	if m.d.Source != MasterSourceDataDir {
		return false
	}
	for _, i := range members {
		if !i.Self {
			return false
		}
	}
	return true
}

func (m *MasterChanger) sealOff(ctx context.Context) (bool, error) {
	cfg, err := m.d.Control.Store().Config(ctx)
	if err != nil {
		return false, err
	}
	return !cfg.Enabled() && cfg.State != unseal.ConfigDisabling && !m.d.Enc.Sealed(), nil
}

// Status reports the waiting change, if any, and how a new one would run.
func (m *MasterChanger) Status(ctx context.Context) (*MasterChangeStatus, error) {
	st := &MasterChangeStatus{Nodes: []MasterNode{}}
	if m == nil || m.d.Control == nil || m.d.Demo != nil && m.d.Demo() {
		return st, nil
	}
	off, err := m.sealOff(ctx)
	if err != nil || !off {
		return st, err
	}
	st.Supported = true
	members, err := m.members(ctx)
	if err != nil {
		return nil, err
	}
	st.Live = m.live(members)
	row, err := m.store.latestMasterChange(ctx)
	if err != nil {
		return nil, err
	}
	states := map[string]string{}
	if row != nil && row.Status == masterChangePending {
		st.Pending, st.StartedAt = true, row.CreatedAt
		if states, err = m.store.masterNodes(ctx, row.ID); err != nil {
			return nil, err
		}
	}
	for _, i := range members {
		st.Nodes = append(st.Nodes, MasterNode{ID: i.ID, Name: i.Hostname, Alive: i.Alive, Done: states[i.ID] == masterNodeDone})
	}
	return st, nil
}

// begin takes the slot and lock the vault seal's own operations take, so neither runs into the other.
func (m *MasterChanger) begin(ctx context.Context) (func(), error) {
	if m == nil || m.d.Control == nil || m.d.Ring == nil {
		return nil, ErrMasterUnavailable
	}
	if m.d.Demo != nil && m.d.Demo() {
		return nil, ErrMasterDemo
	}
	release, ok := m.d.Control.AcquireKDF(ctx, masterSlotWait)
	if !ok {
		return nil, ErrMasterBusy
	}
	unlock := m.d.Control.Lock()
	return func() { unlock(); release() }, nil
}

func (m *MasterChanger) ready(ctx context.Context, members []clusterc.Instance, in MasterChangeInput) error {
	if off, err := m.sealOff(ctx); err != nil {
		return err
	} else if !off {
		return ErrMasterSealOn
	}
	if m.d.Ring.PendingSwitch() {
		return ErrPendingSwitch
	}
	if m.d.Enc.ActiveKid() == "" {
		return encryption.ErrNoRing
	}
	if row, err := m.store.latestMasterChange(ctx); err != nil {
		return err
	} else if row != nil && row.Status == masterChangePending {
		return ErrMasterPending
	}
	if run, err := m.store.RunningRun(ctx); err != nil {
		return err
	} else if run != nil {
		return ErrRunActive
	}
	stored, err := m.d.Control.PreviousEnvelopePresent(ctx)
	if err != nil {
		return err
	}
	if stored && !m.d.Enc.HasPreviousMaster() {
		return ErrMasterPreviousInUse
	}
	report, err := m.d.Previous(ctx)
	if err != nil {
		return err
	}
	if report.Needed {
		return ErrMasterPreviousInUse
	}
	for _, i := range members {
		if !i.Alive && !i.Self && !in.AcceptOffline {
			return ErrMasterNodesOffline
		}
	}
	return nil
}

func (m *MasterChanger) step(name string) error {
	if m.afterStep == nil {
		return nil
	}
	return m.afterStep(name)
}

// Change makes a new master key. With the key file in the data directory and one server it takes effect
// at once; otherwise the stored data is prepared and the key returned, and the old one works until the restart.
func (m *MasterChanger) Change(ctx context.Context, actor string, in MasterChangeInput) (MasterChangeResult, error) {
	done, err := m.begin(ctx)
	if err != nil {
		return MasterChangeResult{}, err
	}
	defer done()
	members, err := m.members(ctx)
	if err != nil {
		return MasterChangeResult{}, err
	}
	if err := m.ready(ctx, members, in); err != nil {
		return MasterChangeResult{}, err
	}
	oldMaster := m.d.Enc.KeyMaterial()
	defer clear(oldMaster)
	newMaster, err := unseal.RandomKey()
	if err != nil {
		return MasterChangeResult{}, err
	}
	defer clear(newMaster)
	res := MasterChangeResult{Live: m.live(members)}
	row := masterChangeRow{ID: unseal.NewID(), Mode: MasterChangePrepared, Status: masterChangePending, CreatedAt: m.now().UTC().Format(time.RFC3339Nano)}
	if res.Live {
		row.Mode = MasterChangeLive
	}
	if row.Check, err = unseal.MasterCheck(newMaster, row.ID); err != nil {
		return MasterChangeResult{}, err
	}
	env, err := unseal.SealPreviousMaster(row.ID, unseal.NewID(), newMaster, oldMaster)
	if err != nil {
		return MasterChangeResult{}, err
	}
	if err := m.databaseConfigToBoot(); err != nil {
		return MasterChangeResult{}, err
	}
	store := m.d.Control.Store()
	if err := store.Tx(ctx, func(tx *sql.Tx) error {
		// With the seal off only a previous master nothing needs any more can be left here.
		if err := store.DeleteEnvelopesTx(ctx, tx, ""); err != nil {
			return err
		}
		if err := store.InsertEnvelopeTx(ctx, tx, env, "", actor); err != nil {
			return err
		}
		return m.store.insertMasterChangeTx(ctx, tx, row, actor)
	}); err != nil {
		return MasterChangeResult{}, err
	}
	if !res.Live {
		res.MasterKey = base64.StdEncoding.EncodeToString(newMaster)
		if err := m.store.markMasterNode(ctx, m.d.NodeID, row.ID, masterNodeReady, m.now()); err != nil {
			m.d.Logger.Warn("recording this server for the master key change failed; the next pass retries", "error", err)
		}
		return res, nil
	}
	// From here a request that goes away must not stop half way.
	return res, m.replaceLive(context.WithoutCancel(ctx), row, newMaster, oldMaster)
}

// replaceLive swaps the key file and moves this process to the new master. A crash before the rename
// leaves the old key and an unused envelope; one after it leaves a restart on the new key, which finishes.
func (m *MasterChanger) replaceLive(ctx context.Context, row masterChangeRow, newMaster, oldMaster []byte) error {
	if err := m.step("stored"); err != nil {
		return err
	}
	if err := encryption.ReplaceKeyFile(m.d.Control.DataDir(), newMaster); err != nil {
		if cerr := m.drop(ctx, row); cerr != nil {
			m.d.Logger.Warn("dropping the master key change that could not write its key file failed; the next pass retries", "error", cerr)
		}
		return fmt.Errorf("writing the master key file: %w", err)
	}
	if err := m.step("file"); err != nil {
		return err
	}
	if err := m.d.Enc.InstallMaster(newMaster); err != nil {
		return err
	}
	if err := m.d.Enc.SetPreviousMaster(oldMaster); err != nil {
		return err
	}
	if err := m.d.Ring.AdoptMaster(ctx); err != nil {
		return fmt.Errorf("moving the key ring to the new master key; a restart finishes it: %w", err)
	}
	if err := m.databaseConfigToMaster(); err != nil {
		m.d.Logger.Warn("moving database.json back to the master key failed; the next start finishes it", "error", err)
	}
	if m.d.Rewrapped != nil {
		m.d.Rewrapped(ctx)
	}
	return nil
}

// drop closes row as cancelled and removes the envelope only its key opens.
func (m *MasterChanger) drop(ctx context.Context, row masterChangeRow) error {
	store := m.d.Control.Store()
	if err := store.Tx(ctx, func(tx *sql.Tx) error {
		closed, err := closeMasterChange(ctx, tx, row.ID, masterChangeCancelled, m.now())
		if err != nil || !closed {
			return err
		}
		return store.DeleteEnvelopesTx(ctx, tx, row.ID, unseal.KindPreviousMaster)
	}); err != nil {
		return err
	}
	return m.databaseConfigToMaster()
}

// Cancel drops a prepared change while every server still runs on the old key.
func (m *MasterChanger) Cancel(ctx context.Context) error {
	done, err := m.begin(ctx)
	if err != nil {
		return err
	}
	defer done()
	row, err := m.store.latestMasterChange(ctx)
	if err != nil {
		return err
	}
	if row == nil || row.Status != masterChangePending {
		return ErrMasterNoPending
	}
	states, err := m.store.masterNodes(ctx, row.ID)
	if err != nil {
		return err
	}
	for _, state := range states {
		if state == masterNodeDone {
			return ErrMasterInUse
		}
	}
	keys, err := m.store.Keys(ctx)
	if err != nil {
		return err
	}
	// A server that restarted on the new key re-wrapped the ring before it reported itself.
	if m.onNewMaster(*row) || m.d.Enc.KeysNotOnCurrentMaster(keys) > 0 {
		return ErrMasterInUse
	}
	return m.drop(ctx, *row)
}

func (m *MasterChanger) onNewMaster(row masterChangeRow) bool {
	key := m.d.Enc.KeyMaterial()
	defer clear(key)
	return key != nil && unseal.VerifyMasterCheck(key, row.ID, row.Check)
}

// databaseConfigToBoot seals a stored connection string with the boot key, so this server still finds
// its database when it restarts on a master that did not seal it; Boot moves it back.
func (m *MasterChanger) databaseConfigToBoot() error {
	dir := m.d.Control.DataDir()
	if _, err := os.Stat(dbconfig.FilePath(dir)); errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if sealed, err := dbconfig.BootSealed(dir); err != nil || sealed {
		return err
	}
	if err := dbconfig.ConvertToBoot(dir, m.d.Enc); err != nil {
		return fmt.Errorf("sealing database.json with the boot key: %w", err)
	}
	return nil
}

func (m *MasterChanger) databaseConfigToMaster() error {
	if !dbconfig.BootKeyExists(m.d.Control.DataDir()) {
		return nil
	}
	return dbconfig.ConvertToMaster(m.d.Control.DataDir(), m.d.Enc)
}

// Follow is one pass of this server over a waiting change: it reports which key it runs on, keeps its
// database configuration readable for the restart, and closes the change once every live server followed.
func (m *MasterChanger) Follow(ctx context.Context) error {
	done, err := m.begin(ctx)
	if errors.Is(err, ErrMasterBusy) || errors.Is(err, ErrMasterDemo) || errors.Is(err, ErrMasterUnavailable) {
		return nil
	}
	if err != nil {
		return err
	}
	defer done()
	row, err := m.store.latestMasterChange(ctx)
	if err != nil || row == nil {
		return err
	}
	off, err := m.sealOff(ctx)
	if err != nil {
		return err
	}
	if !off {
		// The seal made its own master and replaced every envelope, so this change can never complete.
		_, err := closeMasterChange(ctx, m.d.DB, row.ID, masterChangeCancelled, m.now())
		return err
	}
	if row.Status != masterChangePending {
		if m.d.Control.State() != unseal.StateDisabled {
			return nil
		}
		if err := m.databaseConfigToMaster(); err != nil || row.Status != masterChangeDone {
			return err
		}
		return m.prunePrevious(ctx, *row)
	}
	if !m.onNewMaster(*row) {
		if row.Mode == MasterChangeLive {
			// The key file was never replaced: the process stopped first, and nobody holds that key.
			return m.drop(ctx, *row)
		}
		if err := m.databaseConfigToBoot(); err != nil {
			return err
		}
		return m.store.markMasterNode(ctx, m.d.NodeID, row.ID, masterNodeReady, m.now())
	}
	if err := m.store.markMasterNode(ctx, m.d.NodeID, row.ID, masterNodeDone, m.now()); err != nil {
		return err
	}
	return m.finish(ctx, *row)
}

// prunePrevious deletes the old master's envelope once nothing stored needs that key.
func (m *MasterChanger) prunePrevious(ctx context.Context, row masterChangeRow) error {
	if !m.d.Enc.HasPreviousMaster() || m.now().Sub(m.pruned) < masterPruneInterval {
		return nil
	}
	if run, err := m.store.RunningRun(ctx); err != nil || run != nil {
		return err
	}
	stored, err := m.d.Control.PreviousEnvelopePresent(ctx)
	if err != nil || !stored {
		return err
	}
	m.pruned = m.now()
	report, err := m.d.Previous(ctx)
	if err != nil || report.Needed {
		return err
	}
	store := m.d.Control.Store()
	return store.Tx(ctx, func(tx *sql.Tx) error {
		return store.DeleteEnvelopesTx(ctx, tx, row.ID, unseal.KindPreviousMaster)
	})
}

// finish closes the change once every live server runs on the new key, and then makes a new data key:
// an earlier one would reach servers that cannot open it.
func (m *MasterChanger) finish(ctx context.Context, row masterChangeRow) error {
	members, err := m.members(ctx)
	if err != nil {
		return err
	}
	states, err := m.store.masterNodes(ctx, row.ID)
	if err != nil {
		return err
	}
	for _, i := range members {
		if i.Alive && !i.Self && states[i.ID] != masterNodeDone {
			return nil
		}
	}
	if run, err := m.store.RunningRun(ctx); err != nil || run != nil {
		return err
	}
	closed, err := closeMasterChange(ctx, m.d.DB, row.ID, masterChangeDone, m.now())
	if err != nil || !closed {
		return err
	}
	if m.d.Audit != nil {
		m.d.Audit(ctx, audit.Entry{Action: ActionMasterChanged, Severity: "warning", EntityType: "encryption_key", EntityID: row.ID,
			Details: "every running server uses the new master key"})
	}
	if m.d.Rekeyer == nil {
		return nil
	}
	if _, err := m.d.Rekeyer.RotateDataKey(ctx); err != nil {
		m.d.Logger.Warn("rotating the data key after the master key change failed; rotate it on the Encryption page", "error", err)
	}
	return nil
}

// Run follows a waiting change until ctx ends.
func (m *MasterChanger) Run(ctx context.Context) {
	t := time.NewTicker(masterFollowInterval)
	defer t.Stop()
	for {
		if err := m.Follow(ctx); err != nil && ctx.Err() == nil {
			m.d.Logger.Warn("following the master key change failed; the next pass retries", "error", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
	}
}
