// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package unseal

import (
	"context"
	"errors"
	"strings"
	"sync"
	"time"
	"unicode"

	"github.com/therealmcsparrow/mcharbor/core/audit"
	core "github.com/therealmcsparrow/mcharbor/core/unseal"
	"github.com/therealmcsparrow/mcharbor/core/unseal/shamir"
)

// shareSessionTTL is how long the holders have to bring a quorum together.
const shareSessionTTL = 15 * time.Minute

// MethodShares is a quorum of shares, and MethodRekey a node that kept running through a rekey.
const (
	MethodShares = "shares"
	MethodRekey  = "rekey"
)

var (
	// errShareStale is a share of an older set: a reshare or a rekey voided it.
	errShareStale = errors.New("unseal: the share belongs to an older set")
	// errShareDuplicate is a share number this session already has.
	errShareDuplicate = errors.New("unseal: this share was already entered")
	// errNoSession is an approval id that is unknown, expired, used, incomplete or another person's.
	errNoSession = errors.New("unseal: no completed share session")
	// errSessionActive refuses a second request for a quorum while one is open.
	errSessionActive = errors.New("unseal: a share session is already open")
)

// shareSession collects one quorum in this node's memory. A sealed node opens one with the first share
// and unseals itself at the threshold. On an unsealed node an administrator opens it; the completed
// quorum is then that administrator's one-time credential for one operation.
type shareSession struct {
	id        string
	sealID    string
	initiator string
	shares    map[byte]shamir.Share
	expires   time.Time
	quorumKey []byte
}

type shareBox struct {
	mu  sync.Mutex
	cur *shareSession
}

func (b *shareBox) resetLocked() {
	if b.cur != nil {
		for _, sh := range b.cur.shares {
			clear(sh.Value)
		}
		clear(b.cur.quorumKey)
	}
	b.cur = nil
}

func (b *shareBox) reset() {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.resetLocked()
}

// live returns the open session, dropping one that expired or belongs to a replaced seal.
func (b *shareBox) live(now time.Time, sealID string) *shareSession {
	if b.cur != nil && (!now.Before(b.cur.expires) || b.cur.sealID != sealID) {
		b.resetLocked()
	}
	return b.cur
}

// ShareProgress is how far a quorum is; it names no holder and no share.
type ShareProgress struct {
	ID        string `json:"id,omitempty"`
	Purpose   string `json:"purpose"`
	Have      int    `json:"have"`
	Need      int    `json:"need"`
	ExpiresAt string `json:"expiresAt"`
	Complete  bool   `json:"complete"`
}

// Purposes of a share session.
const (
	PurposeUnseal  = "unseal"
	PurposeApprove = "approve"
)

func (ss *shareSession) progress(cfg core.Config) *ShareProgress {
	p := &ShareProgress{Purpose: PurposeUnseal, Have: len(ss.shares), Need: cfg.ShareThreshold,
		ExpiresAt: ss.expires.UTC().Format(time.RFC3339), Complete: ss.quorumKey != nil}
	if ss.initiator != "" {
		p.Purpose = PurposeApprove
	}
	return p
}

// shareStatus is the progress the public status shows, or nil without an open session; on a shared
// database it is the same on every node.
func (s *Service) shareStatus(ctx context.Context, cfg core.Config) (*ShareProgress, error) {
	if cfg.Mode != core.ModeShamir {
		return nil, nil
	}
	if s.shared() {
		row, ok, err := s.store().OpenShareSession(ctx, cfg.SealID, nil)
		if err != nil || !ok {
			return nil, err
		}
		return rowProgress(row), nil
	}
	s.shares.mu.Lock()
	defer s.shares.mu.Unlock()
	if ss := s.shares.live(s.now(), cfg.SealID); ss != nil {
		return ss.progress(cfg), nil
	}
	return nil, nil
}

func rowProgress(row core.ShareSession) *ShareProgress {
	return &ShareProgress{Purpose: row.Purpose, Have: row.Have, Need: row.Need,
		ExpiresAt: row.ExpiresAt.UTC().Format(time.RFC3339), Complete: row.Have >= row.Need}
}

// ShareResult is what one accepted share led to; Index goes into the audit row.
type ShareResult struct {
	Progress ShareProgress
	Index    int
	Unsealed bool
	Opened   Opened
}

// SubmitShare takes one holder's share. Each is checked against its stored verifier at once, so garbage
// is refused by itself and counts toward the lockout instead of spoiling the quorum. A typo is caught by
// the share's own checksum and does not count.
func (s *Service) SubmitShare(ctx context.Context, text string) (ShareResult, error) {
	sealID, share, err := core.ParseShare(text)
	if err != nil {
		return ShareResult{}, err
	}
	keep := false
	defer func() {
		if !keep {
			clear(share.Value)
		}
	}()
	done, err := s.begin(ctx)
	if err != nil {
		return ShareResult{}, err
	}
	defer done()
	cfg, err := s.store().Config(ctx)
	if err != nil {
		return ShareResult{}, err
	}
	if !cfg.Enabled() || cfg.Mode != core.ModeShamir {
		return ShareResult{}, errNotEnabled
	}
	sealed := s.ctl().Sealed()
	progress, err := s.shareStatus(ctx, cfg)
	if err != nil {
		return ShareResult{}, err
	}
	if !sealed && progress == nil {
		return ShareResult{}, errAlreadyUnsealed
	}
	if cfg.LockedUntil.After(s.now()) {
		return ShareResult{}, &lockedError{Until: cfg.LockedUntil}
	}
	if sealID != cfg.SealID {
		return ShareResult{}, errShareStale
	}
	index := int(share.Index)
	if index > len(cfg.ShareVerifiers) || !core.VerifyShare(sealID, share, cfg.ShareVerifiers[index-1]) {
		return ShareResult{}, s.fail(ctx)
	}
	if s.shared() {
		row, err := s.claimShareSession(ctx, cfg)
		if err != nil {
			return ShareResult{}, err
		}
		if row.Owner != s.ctl().NodeID() {
			return s.relayShare(ctx, cfg, row, share)
		}
	}
	res, added, err := s.addShare(ctx, cfg, share, sealed)
	keep = added
	return res, err
}

// addShare puts a verified share into this node's session and, at the threshold on a sealed node, unseals.
// added reports that the session now owns the share's bytes. The caller holds the operation lock.
func (s *Service) addShare(ctx context.Context, cfg core.Config, share shamir.Share, sealed bool) (res ShareResult, added bool, err error) {
	index := int(share.Index)
	s.shares.mu.Lock()
	ss := s.shares.live(s.now(), cfg.SealID)
	if ss == nil {
		ss = &shareSession{id: core.NewID(), sealID: cfg.SealID, shares: map[byte]shamir.Share{}, expires: s.now().Add(shareSessionTTL)}
		s.shares.cur = ss
	}
	if _, dup := ss.shares[share.Index]; dup || ss.quorumKey != nil {
		s.shares.mu.Unlock()
		return ShareResult{}, false, errShareDuplicate
	}
	ss.shares[share.Index] = share
	res = ShareResult{Index: index}
	if len(ss.shares) >= cfg.ShareThreshold {
		all := make([]shamir.Share, 0, len(ss.shares))
		for _, sh := range ss.shares {
			all = append(all, sh)
		}
		if ss.quorumKey, err = core.CombineKey(all); err != nil {
			s.shares.resetLocked()
			s.shares.mu.Unlock()
			return ShareResult{}, true, err
		}
	}
	res.Progress = *ss.progress(cfg)
	quorumKey := append([]byte(nil), ss.quorumKey...)
	s.shares.mu.Unlock()
	defer clear(quorumKey)
	if s.shared() {
		if err := s.store().CountShares(ctx, cfg.SealID, res.Progress.Have); err != nil {
			return res, true, err
		}
	}
	if !res.Progress.Complete || !sealed {
		return res, true, nil
	}

	defer s.endShares(ctx, cfg)
	master, envID, err := s.openQuorum(ctx, cfg, quorumKey)
	if err != nil {
		return res, true, err
	}
	defer clear(master)
	if err := s.ctl().Install(ctx, master, MethodShares); err != nil {
		return res, true, err
	}
	s.opened(ctx, envID)
	res.Unsealed, res.Opened = true, Opened{Method: MethodShares, EnvelopeID: envID}
	return res, true, nil
}

// endShares drops the session everywhere once its quorum was used, or failed.
func (s *Service) endShares(ctx context.Context, cfg core.Config) {
	s.shares.reset()
	if !s.shared() {
		return
	}
	if err := s.store().CloseShareSession(ctx, cfg.SealID); err != nil {
		s.d.Logger.Warn("closing the share session failed; it expires by itself", "error", err)
	}
}

// claimShareSession returns the open session, with this node as its owner when there was none or when the
// owner is gone, since the shares it held in memory went with it.
func (s *Service) claimShareSession(ctx context.Context, cfg core.Config) (core.ShareSession, error) {
	want := core.ShareSession{Purpose: PurposeUnseal, Owner: s.ctl().NodeID(), Need: cfg.ShareThreshold, ExpiresAt: s.now().Add(shareSessionTTL)}
	row, ok, err := s.store().OpenShareSession(ctx, cfg.SealID, &want)
	if err != nil {
		return core.ShareSession{}, err
	}
	if ok && s.ownerLives(ctx, row) {
		return row, nil
	}
	if err := s.store().CloseShareSession(ctx, cfg.SealID); err != nil {
		return core.ShareSession{}, err
	}
	if row, ok, err = s.store().OpenShareSession(ctx, cfg.SealID, &want); err == nil && !ok {
		err = errNoSession
	}
	return row, err
}

func (s *Service) ownerLives(ctx context.Context, row core.ShareSession) bool {
	if row.Owner == s.ctl().NodeID() {
		return true // after a restart the count starts over with the next share
	}
	_, ok := s.peer(ctx, row.Owner)
	return ok
}

func (s *Service) peer(ctx context.Context, id string) (core.NodeRow, bool) {
	nodes, err := s.store().Nodes(ctx)
	if err != nil {
		return core.NodeRow{}, false
	}
	for _, n := range nodes {
		if n.ID == id && n.Alive(s.now()) && s.ctl().NodeKey().Trusts(n) {
			return n, true
		}
	}
	return core.NodeRow{}, false
}

// relayShare encrypts a share to the node that collects the quorum; it opens nowhere else.
func (s *Service) relayShare(ctx context.Context, cfg core.Config, row core.ShareSession, share shamir.Share) (ShareResult, error) {
	owner, ok := s.peer(ctx, row.Owner)
	if !ok {
		return ShareResult{}, errNoSession
	}
	text, err := core.FormatShare(cfg.SealID, share)
	if err != nil {
		return ShareResult{}, err
	}
	key := s.ctl().NodeKey()
	payload, err := key.SealTo(core.HandoverShare, cfg.SealID, cfg.SealGeneration, owner.ID, owner.Pub, []byte(text))
	if err != nil {
		return ShareResult{}, err
	}
	if err := s.store().SendShare(ctx, cfg.SealID, int(share.Index), key.Public(), payload, key.NodeID); err != nil {
		if errors.Is(err, core.ErrShareUnderway) {
			return ShareResult{}, errShareDuplicate
		}
		return ShareResult{}, err
	}
	row.Have++
	return ShareResult{Index: int(share.Index), Progress: *rowProgress(row)}, nil
}

// collectShares adds the shares other nodes sent to this one, the owner of the open session.
func (s *Service) collectShares(ctx context.Context, cfg core.Config) error {
	if cfg.Mode != core.ModeShamir {
		return nil
	}
	row, ok, err := s.store().OpenShareSession(ctx, cfg.SealID, nil)
	if err != nil || !ok || row.Owner != s.ctl().NodeID() {
		return err
	}
	sent, err := s.store().CollectShares(ctx, cfg.SealID)
	if err != nil || len(sent) == 0 {
		return err
	}
	defer s.ctl().Lock()()
	for _, one := range sent {
		if err := s.store().DropShare(ctx, one.ID); err != nil {
			return err
		}
		if err := s.addSent(ctx, cfg, one); err != nil && !errors.Is(err, errShareDuplicate) {
			s.d.Logger.Warn("a share sent by another node was refused", "error", err)
		}
	}
	return nil
}

func (s *Service) addSent(ctx context.Context, cfg core.Config, one core.SentShare) error {
	raw, err := s.ctl().NodeKey().OpenFrom(core.HandoverShare, cfg.SealID, cfg.SealGeneration, one.SenderPub, one.Payload)
	if err != nil {
		return err
	}
	defer clear(raw)
	sealID, share, err := core.ParseShare(string(raw))
	if err != nil {
		return err
	}
	index := int(share.Index)
	if sealID != cfg.SealID || index > len(cfg.ShareVerifiers) || !core.VerifyShare(sealID, share, cfg.ShareVerifiers[index-1]) {
		return errBadCredential
	}
	res, _, err := s.addShare(ctx, cfg, share, s.ctl().Sealed())
	if err == nil && res.Unsealed {
		s.ctl().Audit(ctx, "", "", audit.Entry{Action: core.ActionUnsealed, Severity: "warning", EntityType: "seal_node",
			EntityID: s.ctl().NodeID(), Details: "unsealed with a quorum of shares (envelope " + res.Opened.EnvelopeID + ")"})
	}
	return err
}

func (s *Service) openQuorum(ctx context.Context, cfg core.Config, quorumKey []byte) (master []byte, envID string, err error) {
	env, found, err := s.store().EnvelopeOfKind(ctx, cfg.SealID, core.KindShamir)
	if err != nil {
		return nil, "", err
	}
	if !found {
		return nil, "", errBadCredential
	}
	if master, err = core.OpenEnvelope(env.Envelope, quorumKey); err != nil {
		return nil, "", errBadCredential
	}
	if !core.VerifyMasterCheck(master, cfg.SealID, cfg.MasterCheck) {
		clear(master)
		return nil, "", errBadCredential
	}
	return master, env.ID, nil
}

// StartSession asks the holders for a quorum on this unsealed node; the completed one is actor's alone.
func (s *Service) StartSession(ctx context.Context, actor string) (ShareProgress, error) {
	if err := s.refuseChange(); err != nil {
		return ShareProgress{}, err
	}
	cfg, err := s.requireUnsealedEnabled(ctx)
	if err != nil {
		return ShareProgress{}, err
	}
	if cfg.Mode != core.ModeShamir {
		return ShareProgress{}, errWrongMode
	}
	if s.shared() {
		if _, open, err := s.store().OpenShareSession(ctx, cfg.SealID, nil); err != nil {
			return ShareProgress{}, err
		} else if open {
			return ShareProgress{}, errSessionActive
		}
		row, _, err := s.store().OpenShareSession(ctx, cfg.SealID, &core.ShareSession{Purpose: PurposeApprove, Owner: s.ctl().NodeID(),
			Need: cfg.ShareThreshold, ExpiresAt: s.now().Add(shareSessionTTL)})
		if err != nil {
			return ShareProgress{}, err
		}
		if row.Owner != s.ctl().NodeID() || row.Purpose != PurposeApprove {
			return ShareProgress{}, errSessionActive // another node opened one at the same moment
		}
	}
	s.shares.mu.Lock()
	defer s.shares.mu.Unlock()
	if s.shares.live(s.now(), cfg.SealID) != nil {
		return ShareProgress{}, errSessionActive
	}
	ss := &shareSession{id: core.NewID(), sealID: cfg.SealID, initiator: actor, shares: map[byte]shamir.Share{}, expires: s.now().Add(shareSessionTTL)}
	s.shares.cur = ss
	p := ss.progress(cfg)
	p.ID = ss.id
	return *p, nil
}

// CancelSession drops the open session and every share in it.
func (s *Service) CancelSession(ctx context.Context) error {
	cfg, err := s.store().Config(ctx)
	if err != nil {
		return err
	}
	open, err := s.shareStatus(ctx, cfg)
	if err != nil {
		return err
	}
	if open == nil {
		return errNoSession
	}
	s.endShares(ctx, cfg)
	return nil
}

// takeQuorum returns the quorum key of actor's completed session, once.
func (s *Service) takeQuorum(ctx context.Context, cfg core.Config, actor, id string) ([]byte, error) {
	key, err := s.takeQuorumLocal(cfg, actor, id)
	if err == nil {
		s.endShares(ctx, cfg)
	}
	return key, err
}

func (s *Service) takeQuorumLocal(cfg core.Config, actor, id string) ([]byte, error) {
	s.shares.mu.Lock()
	defer s.shares.mu.Unlock()
	ss := s.shares.live(s.now(), cfg.SealID)
	if ss == nil || ss.id != id || ss.initiator == "" || ss.initiator != actor || ss.quorumKey == nil {
		return nil, errNoSession
	}
	key := append([]byte(nil), ss.quorumKey...)
	s.shares.resetLocked()
	return key, nil
}

// opened records a successful unseal: the failure counter starts over and the envelope shows its use.
func (s *Service) opened(ctx context.Context, envID string) {
	if err := s.store().ResetFailures(ctx); err != nil {
		s.d.Logger.Warn("resetting the seal failure counter failed", "error", err)
	}
	if err := s.store().TouchEnvelope(ctx, envID); err != nil {
		s.d.Logger.Warn("recording the envelope use failed", "error", err)
	}
}

func cleanLabel(v string) (string, bool) {
	v = strings.TrimSpace(v)
	if v == "" || len([]rune(v)) > maxAutoLabel || strings.ContainsFunc(v, unicode.IsControl) {
		return "", false
	}
	return v, true
}
