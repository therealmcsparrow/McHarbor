// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package secrets

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"strings"
	"time"

	"github.com/therealmcsparrow/mcharbor/core/rbac"
)

// Reveal modes a per-secret policy can set. Default leaves the reveal gate as RBAC and the vault
// settings decide; never refuses everyone; two_person needs another person's approval per reveal.
const (
	RevealModeDefault   = "default"
	RevealModeNever     = "never"
	RevealModeTwoPerson = "two_person"
)

// What an expired secret does: warn only alerts; block refuses new references and resolutions.
const (
	OnExpiryWarn  = "warn"
	OnExpiryBlock = "block"
)

// Approval subject kinds the policy uses; each is also the approval request's category.
const (
	SubjectSecretReveal = "secret.reveal"
	SubjectSecretPolicy = "secret.policy"
)

// Policy bounds and windows.
const (
	MaxRevealApprovers   = 3
	maxPolicyPrincipals  = 100
	revealRequestExpiry  = 24 * time.Hour
	policyRequestExpiry  = 24 * time.Hour
	approvalRedeemWindow = 15 * time.Minute
)

// The keys the policy checks. The secrets module registers them; core/secrets cannot import that
// module, so it names them itself, as it does secrets.use.
const (
	PermSecretsManagePolicy  rbac.Permission = "secrets.manage_policy"
	PermSecretsApproveReveal rbac.Permission = "secrets.approve_reveal"
	permApprovalsDecide      rbac.Permission = "approvals.decide"
)

// Policy errors the handler maps to codes.
var (
	ErrPolicyInvalid = errors.New("secret policy is invalid")
	// ErrRevealNever refuses every reveal of a secret whose policy says nobody reads it.
	ErrRevealNever = errors.New("this secret's policy forbids revealing it")
	// ErrRevealApprovalRequired refuses a two-person reveal that names no approval.
	ErrRevealApprovalRequired = errors.New("revealing this secret needs an approved reveal request")
	// ErrRevealApprovalInvalid refuses an approval that is pending, denied, expired, spent, out of
	// its window, or another person's.
	ErrRevealApprovalInvalid = errors.New("the approval cannot be used for this secret")
	// ErrPolicyApprovalsUnavailable fails a two-person rule closed when no approvals engine is linked.
	ErrPolicyApprovalsUnavailable = errors.New("two-person policies need the approvals module")
	// ErrPolicyNoApprover refuses a two-person rule nobody else could approve.
	ErrPolicyNoApprover = errors.New("no other active user could approve a reveal of this secret")
	// ErrPolicyNotPending refuses an apply with no held change, or for another approval.
	ErrPolicyNotPending = errors.New("no held policy change matches this approval")
	// ErrRevealRequestNotNeeded refuses a reveal request for a secret that is not two-person.
	ErrRevealRequestNotNeeded = errors.New("this secret does not need a reveal request")
	// ErrPolicyChanged refuses applying a held change to a policy that moved since it was held.
	ErrPolicyChanged = errors.New("the secret policy changed since this change was held")
)

// SecretExpiredError refuses a new reference or resolution of an expired secret whose policy
// blocks on expiry. It names the secret, because the operator must know which one to rotate.
type SecretExpiredError struct {
	Name string
	// ID lets a caller's message check that the person asking may view the secret before naming it.
	ID string
}

func (e *SecretExpiredError) Error() string {
	return fmt.Sprintf("the vault secret %s has expired and its policy blocks its use until it is rotated", e.Name)
}

// Principal is one role or user a policy narrows to.
type Principal struct {
	Type string `json:"type"`
	ID   string `json:"id"`
}

// PolicySpec is the settable half of a per-secret policy. A nil principal list means no narrowing.
type PolicySpec struct {
	RevealMode       string      `json:"revealMode"`
	RevealApprovers  int         `json:"revealApprovers"`
	RevealPrincipals []Principal `json:"revealPrincipals"`
	UsePrincipals    []Principal `json:"usePrincipals"`
	OnExpiry         string      `json:"onExpiry"`
}

// Policy is a secret's stored policy with its held loosening, if any.
type Policy struct {
	SecretID          string      `json:"secretId"`
	RevealMode        string      `json:"revealMode"`
	RevealApprovers   int         `json:"revealApprovers"`
	RevealPrincipals  []Principal `json:"revealPrincipals"`
	UsePrincipals     []Principal `json:"usePrincipals"`
	OnExpiry          string      `json:"onExpiry"`
	Pending           *PolicySpec `json:"pending,omitempty"`
	PendingApprovalID string      `json:"pendingApprovalId,omitempty"`
	UpdatedBy         string      `json:"updatedBy,omitempty"`
	UpdatedAt         string      `json:"updatedAt,omitempty"`
	// Version counts writes to the row, so applying a held change can refuse a row that moved.
	Version int `json:"version"`
}

// loosenFingerprint binds a held loosening to the policy it starts from and the one it asks for,
// so an approval for one change can never apply another or apply over a policy that has moved.
func loosenFingerprint(from, to PolicySpec) string {
	raw, err := json.Marshal([2]PolicySpec{from, to})
	if err != nil {
		return ""
	}
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:])
}

// revealFingerprint binds a reveal request to the whole policy in force when it was asked (reveal
// mode, approver count, reveal and use principals, expiry action): any later change, a tightening
// included, leaves every older reveal approval unredeemable.
func revealFingerprint(p PolicySpec) string {
	return loosenFingerprint(p, p)
}

// Spec returns the policy's settable half.
func (p *Policy) Spec() PolicySpec {
	return PolicySpec{RevealMode: p.RevealMode, RevealApprovers: p.RevealApprovers,
		RevealPrincipals: p.RevealPrincipals, UsePrincipals: p.UsePrincipals, OnExpiry: p.OnExpiry}
}

// PolicySummary is what a list row carries about a non-default policy: no principal ids, only counts.
type PolicySummary struct {
	RevealMode       string `json:"revealMode"`
	RevealApprovers  int    `json:"revealApprovers"`
	OnExpiry         string `json:"onExpiry"`
	RevealPrincipals int    `json:"revealPrincipals"`
	UsePrincipals    int    `json:"usePrincipals"`
	Pending          bool   `json:"pending"`
}

// PolicyResult is what SetPolicy did: applied at once, or held for a second person.
type PolicyResult struct {
	Policy     *Policy `json:"policy"`
	Applied    bool    `json:"applied"`
	ApprovalID string  `json:"approvalId,omitempty"`
	ExpiresAt  string  `json:"expiresAt,omitempty"`
}

// PolicyApplyRequest is the body of POST /secrets/{id}/policy/apply.
type PolicyApplyRequest struct {
	ApprovalID string `json:"approvalId"`
}

// RevealRequestBody is the body of POST /secrets/{id}/reveal-requests.
type RevealRequestBody struct {
	Reason string `json:"reason"`
}

// RevealRequestResult is the 202 answer to a reveal request.
type RevealRequestResult struct {
	ApprovalID string `json:"approvalId"`
	ExpiresAt  string `json:"expiresAt"`
}

// Actor is the person a policy action runs for.
type Actor struct{ ID, Name string }

// ApprovalRequest is one proposal the policy puts to the approvals engine. Summary holds names only.
type ApprovalRequest struct {
	Kind, SubjectID, SubjectName, EnvironmentID string
	RequesterID, RequesterName, Reason          string
	ApproverPermission                          string
	Approvers                                   int
	ApproverPrincipals                          []string
	Expires, RedeemWindow                       time.Duration
	Summary                                     map[string]string
	// Fingerprint binds the approval to this exact change; empty for a reveal.
	Fingerprint string
}

// ApprovalSubject names the subject an approval is spent or withdrawn for, and the change it binds.
type ApprovalSubject struct{ Kind, ID, Fingerprint string }

// ApprovalPort is the approvals engine as the policy sees it. The secrets module adapts the
// approvals contract to it; a nil port means no engine is linked, and two-person rules fail closed.
type ApprovalPort interface {
	// Propose queues req, or hands back the requester's open approval for the same change, with
	// the expiry that approval really has.
	Propose(ctx context.Context, req ApprovalRequest) (ProposedApproval, error)
	// Redeem spends approval id for requesterID and the subject (and its fingerprint), once; it
	// answers ErrRevealApprovalInvalid for any approval that cannot be spent.
	Redeem(ctx context.Context, id, requesterID string, subject ApprovalSubject) error
	Cancel(ctx context.Context, id, requesterID string, subject ApprovalSubject) error
	// Supersede withdraws approval id because actor replaced the change it waits on; the approval
	// is recorded as cancelled by actor, not by its requester.
	Supersede(ctx context.Context, id string, actor Actor, subject ApprovalSubject) error
}

// ProposedApproval is the approval Propose queued or reused, and when it stops being decidable.
type ProposedApproval struct {
	ID        string
	ExpiresAt time.Time
}

// DefaultPolicy is the policy of a secret with no row: nothing narrowed.
func DefaultPolicy() PolicySpec {
	return PolicySpec{RevealMode: RevealModeDefault, RevealApprovers: 1, OnExpiry: OnExpiryWarn}
}

// NormalizePolicy validates spec and returns it in canonical form: defaults filled, principals
// trimmed, deduplicated and sorted, and an empty principal list read as no narrowing.
func NormalizePolicy(spec PolicySpec) (PolicySpec, error) {
	out := spec
	out.RevealMode = strings.TrimSpace(out.RevealMode)
	if out.RevealMode == "" {
		out.RevealMode = RevealModeDefault
	}
	switch out.RevealMode {
	case RevealModeDefault, RevealModeNever, RevealModeTwoPerson:
	default:
		return PolicySpec{}, fmt.Errorf("%w: reveal mode %q", ErrPolicyInvalid, spec.RevealMode)
	}
	if out.RevealApprovers == 0 {
		out.RevealApprovers = 1
	}
	if out.RevealApprovers < 1 || out.RevealApprovers > MaxRevealApprovers {
		return PolicySpec{}, fmt.Errorf("%w: approvers must be 1 to %d", ErrPolicyInvalid, MaxRevealApprovers)
	}
	if out.RevealMode != RevealModeTwoPerson {
		out.RevealApprovers = 1
	}
	out.OnExpiry = strings.TrimSpace(out.OnExpiry)
	if out.OnExpiry == "" {
		out.OnExpiry = OnExpiryWarn
	}
	if out.OnExpiry != OnExpiryWarn && out.OnExpiry != OnExpiryBlock {
		return PolicySpec{}, fmt.Errorf("%w: on expiry %q", ErrPolicyInvalid, spec.OnExpiry)
	}
	var err error
	if out.RevealPrincipals, err = normalizePrincipals(out.RevealPrincipals); err != nil {
		return PolicySpec{}, err
	}
	if out.UsePrincipals, err = normalizePrincipals(out.UsePrincipals); err != nil {
		return PolicySpec{}, err
	}
	return out, nil
}

func normalizePrincipals(in []Principal) ([]Principal, error) {
	if len(in) == 0 {
		return nil, nil
	}
	if len(in) > maxPolicyPrincipals {
		return nil, fmt.Errorf("%w: at most %d principals", ErrPolicyInvalid, maxPolicyPrincipals)
	}
	out := make([]Principal, 0, len(in))
	for _, p := range in {
		p.Type, p.ID = strings.TrimSpace(p.Type), strings.TrimSpace(p.ID)
		if (p.Type != "role" && p.Type != "user") || p.ID == "" || len(p.ID) > 128 || strings.Contains(p.ID, ",") {
			return nil, fmt.Errorf("%w: principal %q:%q", ErrPolicyInvalid, p.Type, p.ID)
		}
		if !slices.Contains(out, p) {
			out = append(out, p)
		}
	}
	slices.SortFunc(out, func(a, b Principal) int { return strings.Compare(a.Type+":"+a.ID, b.Type+":"+b.ID) })
	return out, nil
}

// Protected reports whether a policy holds its secret behind a second person or no reveal at all.
func (p PolicySpec) Protected() bool {
	return p.RevealMode == RevealModeTwoPerson || p.RevealMode == RevealModeNever
}

// revealRank orders reveal modes from loosest to strictest.
func revealRank(mode string) int {
	switch mode {
	case RevealModeNever:
		return 2
	case RevealModeTwoPerson:
		return 1
	}
	return 0
}

// widens reports whether next admits someone prev did not: dropping the list, or adding an entry.
func widens(prev, next []Principal) bool {
	if prev == nil {
		return false
	}
	if next == nil {
		return true
	}
	for _, p := range next {
		if !slices.Contains(prev, p) {
			return true
		}
	}
	return false
}

// Loosens reports whether next lets anyone do anything prev did not: a looser reveal mode, fewer
// approvers, wider principals, or warn instead of block. Both must be normalized.
func Loosens(prev, next PolicySpec) bool {
	if revealRank(next.RevealMode) < revealRank(prev.RevealMode) {
		return true
	}
	if prev.RevealMode == RevealModeTwoPerson && next.RevealMode == RevealModeTwoPerson && next.RevealApprovers < prev.RevealApprovers {
		return true
	}
	if widens(prev.RevealPrincipals, next.RevealPrincipals) || widens(prev.UsePrincipals, next.UsePrincipals) {
		return true
	}
	return prev.OnExpiry == OnExpiryBlock && next.OnExpiry == OnExpiryWarn
}

func samePolicy(a, b PolicySpec) bool {
	return a.RevealMode == b.RevealMode && a.RevealApprovers == b.RevealApprovers && a.OnExpiry == b.OnExpiry &&
		slices.Equal(a.RevealPrincipals, b.RevealPrincipals) && slices.Equal(a.UsePrincipals, b.UsePrincipals)
}

// missingPolicyTable reports the error of a database the secrets module's migration has not run
// on. No policy can exist without the table, so it reads as the default policy, not as a refusal.
func missingPolicyTable(err error) bool {
	msg := strings.ToLower(err.Error())
	return strings.Contains(msg, "no such table: secret_policies") ||
		(strings.Contains(msg, "secret_policies") && strings.Contains(msg, "doesn't exist"))
}

const policyColumns = `secret_id, reveal_mode, reveal_approvers, reveal_principals, use_principals, on_expiry,
	pending, pending_approval_id, updated_by, updated_at, version`

func scanPolicy(row interface{ Scan(...any) error }) (*Policy, error) {
	var p Policy
	var reveal, use, pending, pendingID sql.NullString
	if err := row.Scan(&p.SecretID, &p.RevealMode, &p.RevealApprovers, &reveal, &use, &p.OnExpiry,
		&pending, &pendingID, &p.UpdatedBy, &p.UpdatedAt, &p.Version); err != nil {
		return nil, err
	}
	var err error
	if p.RevealPrincipals, err = decodePrincipals(reveal); err != nil {
		return nil, err
	}
	if p.UsePrincipals, err = decodePrincipals(use); err != nil {
		return nil, err
	}
	if pending.Valid && pending.String != "" {
		var spec PolicySpec
		if err := json.Unmarshal([]byte(pending.String), &spec); err != nil {
			return nil, fmt.Errorf("decoding held policy: %w", err)
		}
		p.Pending = &spec
		p.PendingApprovalID = pendingID.String
	}
	return &p, nil
}

func decodePrincipals(raw sql.NullString) ([]Principal, error) {
	if !raw.Valid || raw.String == "" || raw.String == "null" {
		return nil, nil
	}
	var out []Principal
	if err := json.Unmarshal([]byte(raw.String), &out); err != nil {
		return nil, fmt.Errorf("decoding policy principals: %w", err)
	}
	if len(out) == 0 {
		// A stored empty list is not "no narrowing": it narrows to nobody, which is what the row says.
		return []Principal{}, nil
	}
	return out, nil
}

func encodePrincipals(in []Principal) (any, error) {
	if in == nil {
		return nil, nil
	}
	raw, err := json.Marshal(in)
	if err != nil {
		return nil, fmt.Errorf("encoding policy principals: %w", err)
	}
	return string(raw), nil
}

// loadPolicy reads a secret's policy row; found is false (and the policy the default) when it has none.
func (s *Service) loadPolicy(ctx context.Context, secretID string) (*Policy, bool, error) {
	p, err := scanPolicy(s.db.QueryRowContext(ctx, `SELECT `+policyColumns+` FROM secret_policies WHERE secret_id = ?`, secretID))
	if errors.Is(err, sql.ErrNoRows) || (err != nil && missingPolicyTable(err)) {
		d := DefaultPolicy()
		return &Policy{SecretID: secretID, RevealMode: d.RevealMode, RevealApprovers: d.RevealApprovers, OnExpiry: d.OnExpiry}, false, nil
	}
	if err != nil {
		return nil, false, fmt.Errorf("reading secret policy: %w", err)
	}
	return p, true, nil
}

// PolicyOf returns a secret's policy, the default when none is set.
func (s *Service) PolicyOf(ctx context.Context, secretID string) (*Policy, error) {
	p, _, err := s.loadPolicy(ctx, secretID)
	return p, err
}

// writePolicy stores spec, with a held change or none. With expect set it writes only over that
// version of the row and answers ErrPolicyChanged otherwise.
func (s *Service) writePolicy(ctx context.Context, secretID, actorID string, spec PolicySpec, pending *PolicySpec, pendingID string, expect *int) error {
	reveal, err := encodePrincipals(spec.RevealPrincipals)
	if err != nil {
		return err
	}
	use, err := encodePrincipals(spec.UsePrincipals)
	if err != nil {
		return err
	}
	var held, heldID any
	if pending != nil {
		raw, err := json.Marshal(pending)
		if err != nil {
			return fmt.Errorf("encoding held policy: %w", err)
		}
		held, heldID = string(raw), pendingID
	}
	now := time.Now().UTC().Format(time.RFC3339)
	if expect != nil {
		// Compare-and-swap: the row must still be the version the caller read.
		res, err := s.db.ExecContext(ctx, `UPDATE secret_policies SET reveal_mode = ?, reveal_approvers = ?,
			reveal_principals = ?, use_principals = ?, on_expiry = ?, pending = ?, pending_approval_id = ?,
			updated_by = ?, updated_at = ?, version = version + 1
			WHERE secret_id = ? AND version = ?`,
			spec.RevealMode, spec.RevealApprovers, reveal, use, spec.OnExpiry, held, heldID, actorID, now, secretID, *expect)
		if err != nil {
			return fmt.Errorf("writing secret policy: %w", err)
		}
		if coreRowsAffected(res) == 0 {
			return ErrPolicyChanged
		}
		return nil
	}
	if _, err := s.db.ExecContext(ctx, `INSERT INTO secret_policies (`+policyColumns+`)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, 1)
		ON CONFLICT (secret_id) DO UPDATE SET reveal_mode = excluded.reveal_mode, reveal_approvers = excluded.reveal_approvers,
		  reveal_principals = excluded.reveal_principals, use_principals = excluded.use_principals, on_expiry = excluded.on_expiry,
		  pending = excluded.pending, pending_approval_id = excluded.pending_approval_id,
		  updated_by = excluded.updated_by, updated_at = excluded.updated_at, version = secret_policies.version + 1`,
		secretID, spec.RevealMode, spec.RevealApprovers, reveal, use, spec.OnExpiry, held, heldID, actorID, now); err != nil {
		return fmt.Errorf("writing secret policy: %w", err)
	}
	return nil
}

// SetPolicy changes a secret's policy for actor. A tightening, or any change to an unprotected
// secret, applies at once. Loosening a two-person or never secret is held as pending and needs its
// own approval, so a lone administrator cannot switch the policy off, reveal, and switch it back.
// The caller has checked secrets.manage_policy; the global and folder rules are checked here.
func (s *Service) SetPolicy(ctx context.Context, port ApprovalPort, actor Actor, sec *Secret, spec PolicySpec) (*PolicyResult, error) {
	if sec == nil || sec.System {
		return nil, ErrSystemImmutable
	}
	if err := s.requireGlobalAuthority(ctx, actor.ID, secretEnv(sec), sec.Scope); err != nil {
		return nil, err
	}
	if err := s.Authorize(ctx, AccessRequest{UserID: actor.ID, Secret: sec, Action: ActionManage, RoleChecked: true}); err != nil {
		return nil, err
	}
	next, err := NormalizePolicy(spec)
	if err != nil {
		return nil, err
	}
	current, _, err := s.loadPolicy(ctx, sec.ID)
	if err != nil {
		return nil, err
	}
	prev := current.Spec()
	if next.RevealMode == RevealModeTwoPerson {
		if port == nil {
			return nil, ErrPolicyApprovalsUnavailable
		}
		if err := s.ensureApprovers(ctx, actor.ID, sec, next); err != nil {
			return nil, err
		}
	}
	if prev.Protected() && Loosens(prev, next) {
		return s.holdLoosening(ctx, port, actor, sec, current, next)
	}
	if samePolicy(prev, next) && current.Pending == nil {
		return &PolicyResult{Policy: current, Applied: true}, nil
	}
	s.cancelHeld(ctx, port, actor, sec, current)
	if err := s.writePolicy(ctx, sec.ID, actor.ID, next, nil, "", nil); err != nil {
		return nil, err
	}
	stored, err := s.PolicyOf(ctx, sec.ID)
	if err != nil {
		return nil, err
	}
	return &PolicyResult{Policy: stored, Applied: true}, nil
}

// holdLoosening stores next as pending behind a secret.policy approval bound, by its fingerprint,
// to this exact change from this exact policy.
func (s *Service) holdLoosening(ctx context.Context, port ApprovalPort, actor Actor, sec *Secret, current *Policy, next PolicySpec) (*PolicyResult, error) {
	if port == nil {
		return nil, ErrPolicyApprovalsUnavailable
	}
	s.cancelHeld(ctx, port, actor, sec, current)
	proposed, err := port.Propose(ctx, ApprovalRequest{
		Kind: SubjectSecretPolicy, SubjectID: sec.ID, SubjectName: sec.Name, EnvironmentID: secretEnv(sec),
		RequesterID: actor.ID, RequesterName: actor.Name, Reason: "loosen the secret's policy",
		ApproverPermission: string(PermSecretsManagePolicy), Approvers: 1,
		Expires: policyRequestExpiry, RedeemWindow: approvalRedeemWindow,
		Summary: map[string]string{
			"name": sec.Name, "scope": sec.Scope,
			"from": current.Spec().Label(), "to": next.Label(),
		},
		Fingerprint: loosenFingerprint(current.Spec(), next),
	})
	if err != nil {
		return nil, err
	}
	if err := s.writePolicy(ctx, sec.ID, actor.ID, current.Spec(), &next, proposed.ID, nil); err != nil {
		return nil, err
	}
	stored, err := s.PolicyOf(ctx, sec.ID)
	if err != nil {
		return nil, err
	}
	return &PolicyResult{Policy: stored, ApprovalID: proposed.ID, ExpiresAt: proposedExpiry(proposed, policyRequestExpiry)}, nil
}

// proposedExpiry is the approval's own expiry, so a reused request reports when it really lapses;
// an engine that names none falls back to a fresh request's lifetime.
func proposedExpiry(p ProposedApproval, fallback time.Duration) string {
	if p.ExpiresAt.IsZero() {
		return time.Now().UTC().Add(fallback).Format(time.RFC3339)
	}
	return p.ExpiresAt.UTC().Format(time.RFC3339)
}

// cancelHeld withdraws the approval a superseded held change waits on, recorded as cancelled by
// actor, the person whose change replaces it. Best-effort: the held change is replaced either way,
// and the fingerprint keeps an orphaned approval from applying anything else.
func (s *Service) cancelHeld(ctx context.Context, port ApprovalPort, actor Actor, sec *Secret, current *Policy) {
	if port == nil || current == nil || current.PendingApprovalID == "" || current.Pending == nil {
		return
	}
	subject := ApprovalSubject{Kind: SubjectSecretPolicy, ID: sec.ID, Fingerprint: loosenFingerprint(current.Spec(), *current.Pending)}
	if err := port.Supersede(ctx, current.PendingApprovalID, actor, subject); err != nil {
		slog.Warn("secrets: withdrawing a superseded policy approval failed", "approval_id", current.PendingApprovalID, "error", err)
	}
}

// principalList renders principals as type:id for a summary; ids, never values.
func principalList(ps []Principal) string {
	if ps == nil {
		return "any"
	}
	out := make([]string, 0, len(ps))
	for _, p := range ps {
		out = append(out, p.Type+":"+p.ID)
	}
	return strings.Join(out, ",")
}

// Label describes a policy for an approval summary or an audit row: the modes and the principal
// ids each list narrows to, so an approver sees exactly what changes.
func (p PolicySpec) Label() string {
	label := "reveal=" + p.RevealMode
	if p.RevealMode == RevealModeTwoPerson {
		label += fmt.Sprintf("(%d)", p.RevealApprovers)
	}
	return fmt.Sprintf("%s reveal_principals=%s use_principals=%s on_expiry=%s",
		label, principalList(p.RevealPrincipals), principalList(p.UsePrincipals), p.OnExpiry)
}

// ApplyPendingPolicy applies the held loosening once its approval is redeemed by the person who
// asked for it. The approval is spent only for the change it was given for (the fingerprint of the
// stored policy and the held one), and the write is a compare-and-swap on the row's version, so a
// change made meanwhile is never overwritten (ErrPolicyChanged).
func (s *Service) ApplyPendingPolicy(ctx context.Context, port ApprovalPort, actor Actor, sec *Secret, approvalID string) (*Policy, error) {
	if sec == nil {
		return nil, ErrNotFound
	}
	if err := s.requireGlobalAuthority(ctx, actor.ID, secretEnv(sec), sec.Scope); err != nil {
		return nil, err
	}
	if err := s.Authorize(ctx, AccessRequest{UserID: actor.ID, Secret: sec, Action: ActionManage, RoleChecked: true}); err != nil {
		return nil, err
	}
	current, _, err := s.loadPolicy(ctx, sec.ID)
	if err != nil {
		return nil, err
	}
	if current.Pending == nil || approvalID == "" || current.PendingApprovalID != approvalID {
		return nil, ErrPolicyNotPending
	}
	if port == nil {
		return nil, ErrPolicyApprovalsUnavailable
	}
	subject := ApprovalSubject{Kind: SubjectSecretPolicy, ID: sec.ID, Fingerprint: loosenFingerprint(current.Spec(), *current.Pending)}
	if err := port.Redeem(ctx, approvalID, actor.ID, subject); err != nil {
		return nil, err
	}
	version := current.Version
	if err := s.writePolicy(ctx, sec.ID, actor.ID, *current.Pending, nil, "", &version); err != nil {
		return nil, err
	}
	return s.PolicyOf(ctx, sec.ID)
}

// RequestReveal queues a two-person reveal of sec for actor and returns the approval and its expiry.
// The caller has settled actor's reveal authority (the same gate a reveal passes).
func (s *Service) RequestReveal(ctx context.Context, port ApprovalPort, actor Actor, sec *Secret, reason string) (*RevealRequestResult, error) {
	policy, _, err := s.loadPolicy(ctx, sec.ID)
	if err != nil {
		return nil, err
	}
	switch policy.RevealMode {
	case RevealModeNever:
		return nil, ErrRevealNever
	case RevealModeTwoPerson:
	default:
		return nil, ErrRevealRequestNotNeeded
	}
	if port == nil {
		return nil, ErrPolicyApprovalsUnavailable
	}
	principals := make([]string, 0, len(policy.RevealPrincipals))
	for _, p := range policy.RevealPrincipals {
		principals = append(principals, p.Type+":"+p.ID)
	}
	proposed, err := port.Propose(ctx, ApprovalRequest{
		Kind: SubjectSecretReveal, SubjectID: sec.ID, SubjectName: sec.Name, EnvironmentID: secretEnv(sec),
		RequesterID: actor.ID, RequesterName: actor.Name, Reason: reason,
		ApproverPermission: string(PermSecretsApproveReveal), Approvers: policy.RevealApprovers,
		ApproverPrincipals: principals, Expires: revealRequestExpiry, RedeemWindow: approvalRedeemWindow,
		Summary:     map[string]string{"name": sec.Name, "scope": sec.Scope, "requester": actor.Name},
		Fingerprint: revealFingerprint(policy.Spec()),
	})
	if err != nil {
		return nil, err
	}
	return &RevealRequestResult{ApprovalID: proposed.ID, ExpiresAt: proposedExpiry(proposed, revealRequestExpiry)}, nil
}

// CancelRevealRequest withdraws actor's own reveal request for sec; an id for anything else is not found.
func (s *Service) CancelRevealRequest(ctx context.Context, port ApprovalPort, actorID string, sec *Secret, approvalID string) error {
	if port == nil {
		return ErrPolicyApprovalsUnavailable
	}
	return port.Cancel(ctx, approvalID, actorID, ApprovalSubject{Kind: SubjectSecretReveal, ID: sec.ID})
}

// redeemedKey marks, in a context, the secret whose reveal approval was just spent.
type redeemedKey struct{}

// AuthorizeReveal applies sec's reveal mode to a reveal by actorID that has passed the reveal gate:
// default passes, never refuses, and two-person spends approvalID. The returned context carries the
// redemption, which Reveal checks again, so no other path can read a two-person secret.
func (s *Service) AuthorizeReveal(ctx context.Context, port ApprovalPort, actorID string, sec *Secret, approvalID string) (context.Context, error) {
	policy, _, err := s.loadPolicy(ctx, sec.ID)
	if err != nil {
		return ctx, err
	}
	switch policy.RevealMode {
	case RevealModeNever:
		return ctx, ErrRevealNever
	case RevealModeTwoPerson:
	default:
		return ctx, nil
	}
	if approvalID == "" {
		return ctx, ErrRevealApprovalRequired
	}
	if port == nil {
		return ctx, ErrPolicyApprovalsUnavailable
	}
	subject := ApprovalSubject{Kind: SubjectSecretReveal, ID: sec.ID, Fingerprint: revealFingerprint(policy.Spec())}
	if err := port.Redeem(ctx, approvalID, actorID, subject); err != nil {
		return ctx, err
	}
	return context.WithValue(ctx, redeemedKey{}, sec.ID), nil
}

// revealAllowed is Reveal's own check of the policy: never is refused outright, and two-person
// needs the redemption AuthorizeReveal put in ctx for this secret.
func (s *Service) revealAllowed(ctx context.Context, id string) error {
	policy, _, err := s.loadPolicy(ctx, id)
	if err != nil {
		return err
	}
	switch policy.RevealMode {
	case RevealModeNever:
		return ErrRevealNever
	case RevealModeTwoPerson:
		if redeemed, _ := ctx.Value(redeemedKey{}).(string); redeemed != id {
			return ErrRevealApprovalRequired
		}
	}
	return nil
}

// policyAllows is the per-secret half of Authorize, asked after RBAC and the folder grants: it only
// ever narrows. Use needs the caller in use_principals and an unexpired secret when the policy
// blocks on expiry; reveal needs the caller in reveal_principals.
func (s *Service) policyAllows(ctx context.Context, req AccessRequest) error {
	if req.Action != ActionUse && req.Action != ActionReveal {
		return nil
	}
	if req.UserID == systemUserID {
		return nil
	}
	policy, found, err := s.loadPolicy(ctx, req.Secret.ID)
	if err != nil || !found {
		return err
	}
	principals := policy.RevealPrincipals
	if req.Action == ActionUse {
		if policy.OnExpiry == OnExpiryBlock && s.expired(ctx, req.Secret) {
			return fmt.Errorf("%w: %s has expired", ErrAccessDenied, req.Secret.ID)
		}
		principals = policy.UsePrincipals
	}
	ok, err := s.principalMatch(ctx, req.UserID, secretEnv(req.Secret), principals)
	if err != nil {
		return err
	}
	if !ok {
		return fmt.Errorf("%w: %s on %s is narrowed by its policy", ErrAccessDenied, req.Action, req.Secret.ID)
	}
	return nil
}

// expired reports whether sec's expiry has passed, reading it when the row did not carry it.
func (s *Service) expired(ctx context.Context, sec *Secret) bool {
	at := sec.ExpiresAt
	if at == nil {
		var err error
		if at, err = s.expiryOf(ctx, sec.ID); err != nil {
			// An unreadable expiry is treated as passed: this check only ever refuses.
			return true
		}
	}
	if at == nil {
		return false
	}
	t, ok := parseStoredTime(*at)
	return ok && !t.After(time.Now())
}

// expiryOf reads a secret's expires_at.
func (s *Service) expiryOf(ctx context.Context, id string) (*string, error) {
	var at sql.NullString
	if err := s.db.QueryRowContext(ctx, "SELECT expires_at FROM secrets WHERE id = ?", id).Scan(&at); err != nil {
		return nil, fmt.Errorf("reading secret expiry: %w", err)
	}
	if !at.Valid || at.String == "" {
		return nil, nil
	}
	return &at.String, nil
}

// expiryBlocked refuses a resolution of secret id when its policy blocks on expiry and it has expired.
func (s *Service) expiryBlocked(ctx context.Context, id, name string) error {
	policy, found, err := s.loadPolicy(ctx, id)
	if err != nil {
		return err
	}
	if !found || policy.OnExpiry != OnExpiryBlock {
		return nil
	}
	if !s.expired(ctx, &Secret{ID: id}) {
		return nil
	}
	if name == "" {
		// A linked credential knows the secret only by id; the error must still name it.
		if err := s.db.QueryRowContext(ctx, "SELECT name FROM secrets WHERE id = ?", id).Scan(&name); err != nil {
			name = id
		}
	}
	return &SecretExpiredError{Name: name, ID: id}
}

// principalMatch reports whether userID is in principals, by id or by a role held at env. A nil
// list does not narrow; a role principal matches nobody when no role lister is wired (fail closed).
func (s *Service) principalMatch(ctx context.Context, userID, env string, principals []Principal) (bool, error) {
	if principals == nil {
		return true, nil
	}
	var roles []string
	rolesLoaded := false
	for _, p := range principals {
		switch p.Type {
		case "user":
			if p.ID == userID {
				return true, nil
			}
		case "role":
			if !rolesLoaded {
				lister, ok := s.auth.(RoleLister)
				if ok {
					var err error
					if roles, err = lister.RoleIDs(ctx, userID, env); err != nil {
						return false, fmt.Errorf("listing roles for a secret policy: %w", err)
					}
				}
				rolesLoaded = true
			}
			if slices.Contains(roles, p.ID) {
				return true, nil
			}
		}
	}
	return false, nil
}

// ensureApprovers refuses a two-person policy unless enough other active people could approve a
// reveal: secrets.approve_reveal at the secret's environment, approvals.decide to reach the queue,
// and a place in reveal_principals when that is set. It keeps a secret from being locked out.
func (s *Service) ensureApprovers(ctx context.Context, actorID string, sec *Secret, spec PolicySpec) error {
	if s.auth == nil {
		return ErrPolicyNoApprover
	}
	rows, err := s.db.QueryContext(ctx, `SELECT id FROM users
		WHERE is_active = 1 AND id <> ? AND COALESCE(principal_kind, 'user') = 'user' ORDER BY id LIMIT 1000`, actorID)
	if err != nil {
		return fmt.Errorf("listing possible approvers: %w", err)
	}
	var ids []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			closeRows(rows)
			return fmt.Errorf("scanning possible approver: %w", err)
		}
		ids = append(ids, id)
	}
	err = rows.Err()
	closeRows(rows)
	if err != nil {
		return fmt.Errorf("reading possible approvers: %w", err)
	}
	env := secretEnv(sec)
	found := 0
	// bounded by the active users (LIMIT 1000), and it stops at the count the policy needs
	for _, id := range ids {
		ok, err := s.canApproveReveal(ctx, id, env, spec.RevealPrincipals)
		if err != nil {
			return err
		}
		if ok {
			found++
			if found >= spec.RevealApprovers {
				return nil
			}
		}
	}
	return ErrPolicyNoApprover
}

func (s *Service) canApproveReveal(ctx context.Context, userID, env string, principals []Principal) (bool, error) {
	for _, check := range []struct {
		env  string
		perm rbac.Permission
	}{{env, PermSecretsApproveReveal}, {"", permApprovalsDecide}} {
		ok, err := s.auth.HasPermission(ctx, userID, check.env, check.perm)
		if err != nil {
			return false, fmt.Errorf("checking %s: %w", check.perm, err)
		}
		if !ok {
			return false, nil
		}
	}
	return s.principalMatch(ctx, userID, env, principals)
}

// enrichPolicies fills the policy summary of every list row whose policy is not the default.
func (s *Service) enrichPolicies(ctx context.Context, secs []Secret) error {
	if len(secs) == 0 {
		return nil
	}
	ids := make([]any, len(secs))
	marks := make([]string, len(secs))
	for i := range secs {
		ids[i] = secs[i].ID
		marks[i] = "?"
	}
	rows, err := s.db.QueryContext(ctx, `SELECT `+policyColumns+` FROM secret_policies WHERE secret_id IN (`+strings.Join(marks, ",")+`)`, ids...) // SQL identifier: a list of placeholders; No LIMIT: bounded by the page's ids
	if err != nil {
		if missingPolicyTable(err) {
			return nil
		}
		return fmt.Errorf("reading secret policies: %w", err)
	}
	byID := map[string]*Policy{}
	for rows.Next() {
		p, err := scanPolicy(rows)
		if err != nil {
			closeRows(rows)
			return fmt.Errorf("scanning secret policy: %w", err)
		}
		byID[p.SecretID] = p
	}
	err = rows.Err()
	closeRows(rows)
	if err != nil {
		return fmt.Errorf("iterating secret policies: %w", err)
	}
	for i := range secs {
		p := byID[secs[i].ID]
		if p == nil || (samePolicy(p.Spec(), DefaultPolicy()) && p.Pending == nil) {
			continue
		}
		secs[i].Policy = &PolicySummary{
			RevealMode: p.RevealMode, RevealApprovers: p.RevealApprovers, OnExpiry: p.OnExpiry,
			RevealPrincipals: len(p.RevealPrincipals), UsePrincipals: len(p.UsePrincipals), Pending: p.Pending != nil,
		}
	}
	return nil
}
