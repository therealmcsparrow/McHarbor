// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package unseal

import (
	"context"
	"errors"
	"time"

	"github.com/therealmcsparrow/mcharbor/core/audit"
	"github.com/therealmcsparrow/mcharbor/core/dbconfig"
	core "github.com/therealmcsparrow/mcharbor/core/unseal"
)

// nodeTick is how often a node on a shared database looks at the seal: the longest a "seal now" elsewhere
// takes to reach it.
const nodeTick = 2 * time.Second

// beatEvery is how often a node reports that it runs, well within core.NodeAlive.
const beatEvery = 15 * time.Second

// MethodHandover is a node that got the master from an unsealed peer.
const MethodHandover = "handover"

var (
	// errPairing is a pairing code that does not belong to the node.
	errPairing = errors.New("unseal: the pairing code does not match the node")
	// errNoPeer is a node that is unknown, not running, not sealed, or whose key is not from this install.
	errNoPeer = errors.New("unseal: no such sealed node")
)

// shared reports whether other nodes can use this install's database.
func (s *Service) shared() bool { return s.d.Driver != "" && s.d.Driver != "sqlite" }

// RunNode follows the seal on a shared database until ctx ends: it reports this node, takes a master
// handed to it, hands this node's to restarted peers, and seals when the install was sealed elsewhere.
func (s *Service) RunNode(ctx context.Context) {
	t := time.NewTicker(nodeTick)
	defer t.Stop()
	for {
		if err := s.nodeOnce(ctx); err != nil && ctx.Err() == nil {
			s.d.Logger.Warn("following the vault seal on the shared database failed; the next pass retries", "error", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
	}
}

func (s *Service) nodeOnce(ctx context.Context) error {
	cfg, err := s.store().Config(ctx)
	if err != nil {
		return err
	}
	if err := s.follow(ctx, cfg); err != nil {
		return err
	}
	state := s.ctl().State()
	if s.now().Sub(s.lastBeat) >= beatEvery || state != s.lastState {
		if err := s.store().Beat(ctx, s.ctl().NodeKey(), state); err != nil {
			return err
		}
		s.lastBeat, s.lastState = s.now(), state
	}
	if !cfg.Enabled() {
		return nil
	}
	if err := s.collectShares(ctx, cfg); err != nil {
		return err
	}
	if state == core.StateSealed {
		return s.takeMaster(ctx, cfg)
	}
	if state == core.StateUnsealed && cfg.PeerHandover == core.PeerHandoverAutomatic {
		return s.handToPeers(ctx, cfg)
	}
	return nil
}

// follow makes this node's state match the shared configuration another node changed.
func (s *Service) follow(ctx context.Context, cfg core.Config) error {
	stale := func(cfg core.Config) string {
		master := s.enc().KeyMaterial()
		defer clear(master)
		switch state := s.ctl().State(); {
		case !cfg.Enabled() && cfg.State != core.ConfigDisabling && state == core.StateUnsealed:
			return "off"
		case !cfg.Enabled() || state == core.StateSealed:
			return ""
		case !core.VerifyMasterCheck(master, cfg.SealID, cfg.MasterCheck):
			return "the master key was replaced on another node"
		case state == core.StateUnsealed && cfg.SealGeneration > s.ctl().Generation():
			return "sealed from another node"
		}
		return ""
	}
	if stale(cfg) == "" {
		return nil
	}
	defer s.ctl().Lock()()
	// An operation on this node may have been the change; look again now that it is done.
	cfg, err := s.store().Config(ctx)
	if err != nil {
		return err
	}
	switch reason := stale(cfg); reason {
	case "":
		return nil
	case "off":
		s.ctl().SetDisabled()
		if err := dbconfig.ConvertToMaster(s.ctl().DataDir(), s.enc()); err != nil {
			s.d.Logger.Warn("moving database.json back to the master key failed; the next start finishes it", "error", err)
		}
		s.d.Logger.Warn("the vault seal was turned off on another node; configure its master key here (ENCRYPTION_KEY_FILE) before the next restart")
		return nil
	default:
		if s.ctl().State() == core.StateDisabled {
			// The connection must open at the next start, when this node has no master.
			if err := dbconfig.ConvertToBoot(s.ctl().DataDir(), s.enc()); err != nil {
				return err
			}
		}
		s.shares.reset()
		s.ctl().Seal(ctx, reason)
		s.d.Logger.Warn("this node sealed itself", "reason", reason)
		s.ctl().Audit(ctx, "", "", audit.Entry{Action: core.ActionSealed, Severity: "warning", EntityType: "seal_node",
			EntityID: s.ctl().NodeID(), Details: reason})
		return nil
	}
}

func (s *Service) takeMaster(ctx context.Context, cfg core.Config) error {
	key := s.ctl().NodeKey()
	row, ok, err := s.store().TakeHandover(ctx, key)
	if err != nil || !ok {
		return err
	}
	master, err := key.OpenFrom(core.HandoverMaster, cfg.SealID, cfg.SealGeneration, row.PayloadFrom, row.Payload)
	if err != nil {
		s.d.Logger.Warn("a key handed to this node was refused; it was not made for this node and seal", "error", err)
		return nil
	}
	defer clear(master)
	defer s.ctl().Lock()()
	if !s.ctl().Sealed() {
		return nil
	}
	if err := s.ctl().Install(ctx, master, MethodHandover); err != nil {
		return err
	}
	s.shares.reset()
	s.d.Logger.Info("unsealed with the key handed over by another node")
	s.ctl().Audit(ctx, "", "", audit.Entry{Action: core.ActionUnsealed, Severity: "warning", EntityType: "seal_node",
		EntityID: s.ctl().NodeID(), Details: "unsealed with the key handed over by another node"})
	return nil
}

// waiting reports whether peer is a running sealed node of this install without a key on its way.
func (s *Service) waiting(peer core.NodeRow) bool {
	return peer.ID != s.ctl().NodeID() && peer.State == core.StateSealed && peer.Payload == "" &&
		peer.Alive(s.now()) && s.ctl().NodeKey().Trusts(peer)
}

func (s *Service) handToPeers(ctx context.Context, cfg core.Config) error {
	nodes, err := s.store().Nodes(ctx)
	if err != nil {
		return err
	}
	for _, peer := range nodes {
		if !s.waiting(peer) {
			continue
		}
		if err := s.handTo(ctx, cfg, peer); err != nil {
			return err
		}
	}
	return nil
}

func (s *Service) handTo(ctx context.Context, cfg core.Config, peer core.NodeRow) error {
	master := s.enc().KeyMaterial()
	defer clear(master)
	if !core.VerifyMasterCheck(master, cfg.SealID, cfg.MasterCheck) {
		return nil
	}
	key := s.ctl().NodeKey()
	payload, err := key.SealTo(core.HandoverMaster, cfg.SealID, cfg.SealGeneration, peer.ID, peer.Pub, master)
	if err != nil {
		return err
	}
	left, err := s.store().LeaveHandover(ctx, peer, key.NodeID, key.Public(), payload, cfg)
	if err != nil || !left {
		return err
	}
	s.d.Logger.Info("handed the vault key to a sealed node", "node", peer.ID)
	s.ctl().Audit(ctx, "", "", audit.Entry{Action: core.ActionHandover, Severity: "warning", EntityType: "seal_node",
		EntityID: peer.ID, Details: "the vault key was handed to this node by " + key.NodeID})
	return nil
}

// Handover hands the key to one sealed node an administrator names with its pairing code.
func (s *Service) Handover(ctx context.Context, nodeID, code string) error {
	if err := s.refuseChange(); err != nil {
		return err
	}
	cfg, err := s.requireUnsealedEnabled(ctx)
	if err != nil {
		return err
	}
	nodes, err := s.store().Nodes(ctx)
	if err != nil {
		return err
	}
	for _, peer := range nodes {
		if peer.ID != nodeID || !s.waiting(peer) {
			continue
		}
		if !core.SamePairingCode(code, peer.Pub) {
			return errPairing
		}
		return s.handTo(ctx, cfg, peer)
	}
	return errNoPeer
}

// NodeInfo is one node as the settings panel lists it.
type NodeInfo struct {
	ID     string `json:"id"`
	State  string `json:"state"`
	Method string `json:"method,omitempty"`
	Since  string `json:"since"`
	Alive  bool   `json:"alive"`
	Self   bool   `json:"self"`
}

func (s *Service) nodeInfos(ctx context.Context) ([]NodeInfo, error) {
	out := []NodeInfo{}
	if !s.shared() {
		return out, nil
	}
	nodes, err := s.store().Nodes(ctx)
	if err != nil {
		return nil, err
	}
	for _, n := range nodes {
		out = append(out, NodeInfo{ID: n.ID, State: string(n.State), Method: n.Method, Since: n.Since.Format(time.RFC3339),
			Alive: n.Alive(s.now()), Self: n.ID == s.ctl().NodeID()})
	}
	return out, nil
}

// peersReady refuses a new master while a live node does not report its seal state: it runs a version that
// would keep using the old key.
func (s *Service) peersReady(ctx context.Context) error {
	if s.d.Cluster == nil || s.d.Cluster.Info() == nil || s.d.Cluster.Info().Membership() == nil {
		return nil
	}
	members, err := s.d.Cluster.Info().Membership().List(ctx)
	if err != nil {
		return err
	}
	nodes, err := s.store().Nodes(ctx)
	if err != nil {
		return err
	}
	reporting := map[string]bool{}
	for _, n := range nodes {
		reporting[n.ID] = n.Alive(s.now()) && s.ctl().NodeKey().Trusts(n)
	}
	for _, m := range members {
		if m.Alive && !m.Self && !reporting[m.ID] {
			return errClusterUnsupported
		}
	}
	return nil
}
