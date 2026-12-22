// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package unseal

import (
	"context"
	"crypto/subtle"
	"errors"
	"fmt"
	"log/slog"
	"sync"
	"sync/atomic"
	"time"

	"github.com/therealmcsparrow/mcharbor/core/audit"
	"github.com/therealmcsparrow/mcharbor/core/encryption"
	"github.com/therealmcsparrow/mcharbor/core/module"
)

// State is this node's view of the seal.
type State string

// StateDisabled means the seal is off: the master comes from today's key sources.
const StateDisabled State = "disabled"

// StateSealed means the seal is on and this node holds no master.
const StateSealed State = "sealed"

// StateUnsealed means the seal is on and this node holds the master.
const StateUnsealed State = "unsealed"

// Gate is the sealed state every consumer asks: user actions refuse while sealed, background work
// waits for Wait or registers an OnUnseal hook.
type Gate interface {
	Sealed() bool
	State() State
	// Wait blocks until the node is not sealed or ctx ends.
	Wait(ctx context.Context) error
	// OnUnseal registers fn to run, in registration order, after every unseal.
	OnUnseal(name string, fn func(ctx context.Context))
	// OnSeal registers fn to run, in registration order, after every seal.
	OnSeal(name string, fn func())
}

// Key names the Gate in a module plan; the platform supplies it.
var Key = module.NewKey[Gate]("unseal")

// ControllerKey names the Controller for the unseal module, which drives unseal, enable and the rest.
var ControllerKey = module.NewKey[*Controller]("unseal.controller")

// SudoScopeManage is the step-up scope every seal change needs; modules/auth lists it.
const SudoScopeManage = "seal.manage"

// ErrRingRefused means the master was unsealed but the key ring does not open with it; the node seals
// again, because a master that opens no data key would make every write unreadable.
var ErrRingRefused = errors.New("unseal: the key ring does not open with the unsealed master")

// Auditor is the part of the audit log the controller writes through; the audit chain is keyed by
// MCHARBOR_SECRET, so it works while sealed.
type Auditor interface {
	RecordContext(ctx context.Context, userID, username string, e audit.Entry) error
}

type unsealHook struct {
	name string
	fn   func(ctx context.Context)
}

type sealHook struct {
	name string
	fn   func()
}

// Controller owns this node's seal state: it installs and drops the master, runs the post-unseal
// sequence and the hooks, and mirrors the state to seal_node_state.
type Controller struct {
	enc          *encryption.Service
	store        *Store
	dataDir      string
	nodeID       string
	driver       string
	logger       *slog.Logger
	masterSource encryption.MasterSource
	// ignoredMaterial records that a master was configured while the seal is on; it opens nothing
	// current, and the status page asks the operator to remove it.
	ignoredMaterial bool
	postUnseal      func(ctx context.Context) error

	// opMu serialises every change of the master (unseal, seal, enable, disable, rekey).
	opMu sync.Mutex
	// unsealSem admits one seal operation (and so one Argon2id derivation) per node at a time.
	unsealSem chan struct{}
	waiters   atomic.Int32
	// currentKeyOnDisk records that the seal is on while a configured master passes the master check:
	// the current master sits in plain form outside the seal.
	currentKeyOnDisk bool

	mu          sync.Mutex
	state       State
	since       time.Time
	method      string
	changed     chan struct{}
	unsealHooks []unsealHook
	sealHooks   []sealHook
	auditor     Auditor
	bootSealed  bool
	// autoProblem is why the auto-unseal file was refused at start-up.
	autoProblem string
	// generation is the seal generation this node's master belongs to; a higher one in the database means
	// another node sealed the install or replaced the master.
	generation int64
	nodeKey    *NodeKey
	// pending holds audit rows written before the platform built the audit log; SetAuditor writes them.
	pending []audit.Entry
	// stop ends running unseal hooks at shutdown; Close closes it once.
	stop     chan struct{}
	stopOnce sync.Once
	hooksWG  sync.WaitGroup
}

var _ Gate = (*Controller)(nil)

func newController(d BootDeps) (*Controller, error) {
	logger := d.Logger
	if logger == nil {
		logger = slog.Default()
	}
	key, err := NewNodeKey(d.NodeID, d.Secret)
	if err != nil {
		return nil, err
	}
	return &Controller{
		nodeKey: key, enc: d.Enc, store: NewStore(d.DB), dataDir: d.DataDir, nodeID: d.NodeID, driver: d.Driver, logger: logger,
		masterSource: d.MasterSource, postUnseal: d.PostUnseal, unsealSem: make(chan struct{}, 1),
		changed: make(chan struct{}), stop: make(chan struct{}), since: time.Now().UTC(),
	}, nil
}

// Sealed reports whether this node holds no master while the seal is on; nil-safe.
func (c *Controller) Sealed() bool {
	return c != nil && c.State() == StateSealed
}

// State returns this node's seal state; a nil Controller is a node without the seal.
func (c *Controller) State() State {
	if c == nil {
		return StateDisabled
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.state
}

// Since returns when the current state began and the unseal method that ended the last sealed period.
func (c *Controller) Since() (time.Time, string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.since, c.method
}

// Wait blocks until the node is not sealed or ctx ends.
func (c *Controller) Wait(ctx context.Context) error {
	if c == nil {
		return nil
	}
	for {
		c.mu.Lock()
		if c.state != StateSealed {
			c.mu.Unlock()
			return nil
		}
		ch := c.changed
		c.mu.Unlock()
		select {
		case <-ch:
		case <-ctx.Done():
			return ctx.Err()
		}
	}
}

// OnUnseal registers fn to run, in registration order, in the background after every unseal.
func (c *Controller) OnUnseal(name string, fn func(ctx context.Context)) {
	if c == nil || fn == nil {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	c.unsealHooks = append(c.unsealHooks, unsealHook{name: name, fn: fn})
}

// OnSeal registers fn to run, in registration order, right after every seal.
func (c *Controller) OnSeal(name string, fn func()) {
	if c == nil || fn == nil {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	c.sealHooks = append(c.sealHooks, sealHook{name: name, fn: fn})
}

// Close cancels the context of running unseal hooks and waits for them, at shutdown.
func (c *Controller) Close() {
	c.stopOnce.Do(func() { close(c.stop) })
	c.hooksWG.Wait()
}

// WaitHooks waits for unseal hooks already started, for tests.
func (c *Controller) WaitHooks() { c.hooksWG.Wait() }

// SetAuditor installs the audit log once the platform has built it, and writes the boot's sealed row.
func (c *Controller) SetAuditor(ctx context.Context, a Auditor) {
	c.mu.Lock()
	c.auditor = a
	boot := c.bootSealed
	c.bootSealed = false
	exposed := c.currentKeyOnDisk
	pending := c.pending
	c.pending = nil
	c.mu.Unlock()
	if boot {
		c.Audit(ctx, "", "", audit.Entry{Action: ActionSealed, Severity: "warning", EntityType: "seal_node", EntityID: c.nodeID,
			Details: "node started sealed"})
	}
	if exposed {
		c.Audit(ctx, "", "", audit.Entry{Action: ActionKeyExposed, Severity: "error", EntityType: "seal_node", EntityID: c.nodeID,
			Details: "the vault seal is on, but the current master key is configured in plain form (" + string(c.masterSource) + ")"})
	}
	for _, e := range pending {
		c.Audit(ctx, "", "", e)
	}
}

// Audit writes e through the installed audit log; a failure is logged, never returned.
func (c *Controller) Audit(ctx context.Context, userID, username string, e audit.Entry) {
	c.mu.Lock()
	a := c.auditor
	if a == nil && len(c.pending) < 16 {
		c.pending = append(c.pending, e)
	}
	c.mu.Unlock()
	if a == nil {
		return
	}
	if err := a.RecordContext(ctx, userID, username, e); err != nil {
		c.logger.Warn("writing a seal audit row failed", "action", e.Action, "error", err)
	}
}

// Store returns the seal tables' store.
func (c *Controller) Store() *Store { return c.store }

// Encryption returns the encryption service the controller installs the master into.
func (c *Controller) Encryption() *encryption.Service { return c.enc }

// DataDir returns the data directory the key file and the boot key live in.
func (c *Controller) DataDir() string { return c.dataDir }

// NodeID returns this node's id.
func (c *Controller) NodeID() string { return c.nodeID }

// Driver returns the database driver this node opened.
func (c *Controller) Driver() string { return c.driver }

// MasterSource says where a configured master came from, or MasterSourceNone.
func (c *Controller) MasterSource() encryption.MasterSource { return c.masterSource }

// IgnoredMaterial reports whether a master is configured that the seal ignores.
func (c *Controller) IgnoredMaterial() bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.ignoredMaterial
}

// Lock serialises one change of the master; the unseal module holds it for enable, disable and the rest.
func (c *Controller) Lock() func() {
	c.opMu.Lock()
	return c.opMu.Unlock
}

// MaxSlotWaiters bounds the queue for the node's operation slot; a request past it is refused at once.
const MaxSlotWaiters = 4

// AcquireKDF takes the node's one operation slot (every seal operation and every Argon2id run), waiting
// at most wait in a queue of at most MaxSlotWaiters; ok false means busy, which the route answers 429.
// Callers take it before Lock and re-read the config after, so a lockout written while they waited holds.
func (c *Controller) AcquireKDF(ctx context.Context, wait time.Duration) (release func(), ok bool) {
	if c.waiters.Add(1) > MaxSlotWaiters {
		c.waiters.Add(-1)
		return nil, false
	}
	defer c.waiters.Add(-1)
	t := time.NewTimer(wait)
	defer t.Stop()
	select {
	case c.unsealSem <- struct{}{}:
		return func() { <-c.unsealSem }, true
	case <-t.C:
		return nil, false
	case <-ctx.Done():
		return nil, false
	}
}

func (c *Controller) setState(s State, method string) {
	c.mu.Lock()
	c.state = s
	c.since = time.Now().UTC()
	if s == StateUnsealed {
		c.method = method
	}
	close(c.changed)
	c.changed = make(chan struct{})
	c.mu.Unlock()
}

// SetEnabled marks the seal turned on with this node holding the master of generation, after enable or
// rekey committed.
func (c *Controller) SetEnabled(method string, generation int64) {
	c.setGeneration(generation)
	c.setState(StateUnsealed, method)
}

func (c *Controller) setGeneration(g int64) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.generation = g
}

// Generation returns the seal generation this node's master belongs to.
func (c *Controller) Generation() int64 {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.generation
}

// NodeKey returns this process's key pair for handovers.
func (c *Controller) NodeKey() *NodeKey { return c.nodeKey }

// SetDisabled marks the seal turned off after disable committed.
func (c *Controller) SetDisabled() { c.setState(StateDisabled, "") }

// Install is the post-unseal sequence, with the caller holding Lock: install master, install the
// previous master from its envelope, run the platform's step (the key ring boot), then mark the node
// unsealed and start the OnUnseal hooks. A ring that does not open seals the node again.
func (c *Controller) Install(ctx context.Context, master []byte, method string) error {
	cfg, err := c.store.Config(ctx)
	if err != nil {
		return err
	}
	if !VerifyMasterCheck(master, cfg.SealID, cfg.MasterCheck) {
		return ErrEnvelopeOpen // the seal was replaced while the credential was being checked
	}
	if err := c.enc.InstallMaster(master); err != nil {
		return err
	}
	c.installPrevious(ctx, master)
	if c.postUnseal != nil {
		if err := c.postUnseal(ctx); err != nil {
			c.enc.Seal()
			return fmt.Errorf("%w: %w", ErrRingRefused, err)
		}
	}
	c.setGeneration(cfg.SealGeneration)
	c.setState(StateUnsealed, method)
	c.recordNode(ctx, "")
	c.runUnsealHooks() //nolint:contextcheck // the hooks outlive the unseal request; Close cancels them
	return nil
}

// installPrevious loads the previous-master envelope (whatever seal id it carries) with master, so values
// sealed before the seal keep opening, and finishes Enable's removal of a key file that holds exactly that
// previous master (step 5, retried at every unseal). A failure is logged: the disable guard refuses later.
func (c *Controller) installPrevious(ctx context.Context, master []byte) {
	env, ok, err := c.store.EnvelopeOfAnySeal(ctx, KindPreviousMaster)
	if err != nil {
		c.logger.Warn("reading the previous-master envelope failed; values sealed before the seal stay unreadable until it is", "error", err)
		return
	}
	if !ok {
		return
	}
	prev, err := OpenPreviousMaster(env.Envelope, master)
	if err != nil {
		c.logger.Warn("the previous-master envelope does not open with this master", "error", err)
		return
	}
	defer clear(prev)
	if err := c.enc.SetPreviousMaster(prev); err != nil {
		c.logger.Warn("installing the previous master failed", "error", err)
		return
	}
	if c.State() == StateDisabled {
		return
	}
	onDisk, src, err := encryption.LoadMaster(c.dataDir, "")
	if err != nil || src != encryption.MasterSourceDataDir {
		return
	}
	defer clear(onDisk)
	if subtle.ConstantTimeCompare(onDisk, prev) == 1 {
		if err := encryption.RemoveKeyFile(c.dataDir); err != nil {
			c.logger.Warn("removing the pre-seal key file failed; remove it by hand", "error", err)
		} else {
			c.logger.Warn("removed the pre-seal master key file left by an interrupted enable")
		}
	}
}

// PreviousEnvelopePresent reports whether a previous-master envelope is stored.
func (c *Controller) PreviousEnvelopePresent(ctx context.Context) (bool, error) {
	_, ok, err := c.store.EnvelopeOfAnySeal(ctx, KindPreviousMaster)
	return ok, err
}

// CurrentKeyOnDisk reports whether the seal is on while the current master is configured in plain form.
func (c *Controller) CurrentKeyOnDisk() bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.currentKeyOnDisk
}

// Seal drops the master on this node and runs the OnSeal hooks; reason is recorded in the node row.
func (c *Controller) Seal(ctx context.Context, reason string) {
	c.enc.Seal()
	c.setState(StateSealed, "")
	c.recordNode(ctx, reason)
	c.mu.Lock()
	hooks := append([]sealHook(nil), c.sealHooks...)
	c.mu.Unlock()
	for _, h := range hooks {
		h.fn()
	}
}

func (c *Controller) runUnsealHooks() {
	c.mu.Lock()
	hooks := append([]unsealHook(nil), c.unsealHooks...)
	c.mu.Unlock()
	if len(hooks) == 0 {
		return
	}
	c.hooksWG.Add(1)
	// goroutine lifecycle: runs the hooks once and ends; Close cancels its context and joins it.
	go func() {
		defer c.hooksWG.Done()
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()
		go func() { // goroutine lifecycle: ends when the hooks finish (ctx done) or Close stops them.
			select {
			case <-c.stop:
				cancel()
			case <-ctx.Done():
			}
		}()
		for _, h := range hooks {
			if ctx.Err() != nil {
				return
			}
			c.logger.Info("running after unseal", "hook", h.name)
			h.fn(ctx)
		}
	}()
}

func (c *Controller) recordNode(ctx context.Context, reason string) {
	state, method := c.State(), ""
	if state == StateUnsealed {
		_, method = c.Since()
	}
	if err := c.store.UpsertNode(ctx, c.nodeID, state, method, reason); err != nil {
		c.logger.Warn("recording this node's seal state failed", "error", err)
	}
}

// RunNowOrOnUnseal runs fn now unless gate is sealed, in which case fn runs after the next unseal; a
// nil gate (seal not linked) runs it now, so boot sweeps behave as before.
func RunNowOrOnUnseal(ctx context.Context, gate Gate, name string, fn func(ctx context.Context)) {
	if gate != nil && gate.Sealed() {
		gate.OnUnseal(name, fn)
		return
	}
	fn(ctx)
}
