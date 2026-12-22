// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package apikeys

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/rs/xid"

	"github.com/therealmcsparrow/mcharbor/core/db"
	"github.com/therealmcsparrow/mcharbor/modules/api_keys/workloadjwt"
)

// MaxLiveWorkloadKeys caps the unexpired keys one trust policy may have at a time, so a burst of
// CI tokens cannot mint an unbounded number of live credentials.
const MaxLiveWorkloadKeys = 100

// Exchange refusals. Token faults are one error each for the log; the handler collapses them
// into a few client codes, and none of them ever carries the token.
var (
	ErrWorkloadTokenInvalid   = errors.New("workload token is invalid")
	ErrWorkloadTokenExpired   = errors.New("workload token is expired or not yet valid")
	ErrWorkloadNoPolicy       = errors.New("no enabled trust policy accepts this token")
	ErrWorkloadAmbiguous      = errors.New("more than one trust policy accepts this token")
	ErrWorkloadReplay         = errors.New("workload token was already exchanged")
	ErrWorkloadTTL            = errors.New("requested lifetime exceeds the trust policy's")
	ErrWorkloadTooMany        = errors.New("trust policy already has the maximum number of live keys")
	ErrWorkloadKeysUnreadable = errors.New("issuer signing keys are unavailable")
)

// WorkloadExchangeInput is the body of POST /auth/workload/exchange.
type WorkloadExchangeInput struct {
	// Token is the CI system's OIDC ID token (a compact JWS).
	Token string `json:"token"`
	// Policy names one trust policy by id or name, for a token several policies accept.
	Policy string `json:"policy"`
	// TTLMinutes shortens the key's lifetime below the policy's; zero takes the policy's.
	TTLMinutes int `json:"ttlMinutes"`
}

// WorkloadExchangeResult is the minted key, shown once, and the policy that granted it.
type WorkloadExchangeResult struct {
	CreateAPIKeyResult
	PolicyID   string `json:"policyId"`
	PolicyName string `json:"policyName"`
}

// WorkloadExchangeOutcome is the result plus what the audit row records about the token.
type WorkloadExchangeOutcome struct {
	Result       *WorkloadExchangeResult
	Policy       *TrustPolicy
	ClaimSummary string
}

// WorkloadExchange verifies a CI token and mints a short-lived key owned by the matching policy's
// service principal. Only issuers some enabled policy names are ever fetched, so a token cannot
// point the server at an address of its choosing. The token's jti is spent before the key exists.
func (s *Service) WorkloadExchange(ctx context.Context, keys workloadjwt.KeySource, in *WorkloadExchangeInput, now time.Time) (*WorkloadExchangeOutcome, error) {
	tok, err := workloadjwt.Parse(in.Token)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrWorkloadTokenInvalid, err)
	}
	issuer := tok.Issuer()
	if issuer == "" {
		return nil, fmt.Errorf("%w: no iss claim", ErrWorkloadTokenInvalid)
	}
	policies, err := s.enabledPoliciesFor(ctx, issuer)
	if err != nil {
		return nil, err
	}
	// The database may compare case-insensitively (MySQL, SQL Server collations), so only a
	// stored issuer equal byte for byte counts, and Verify checks the token against that value.
	policies = exactIssuer(policies, issuer)
	if len(policies) == 0 {
		// Until a signature verifies, an unknown issuer reads exactly like a bad signature, so
		// the route does not tell an unauthenticated caller which issuers are trusted.
		return nil, fmt.Errorf("%w: no enabled trust policy names this issuer", ErrWorkloadTokenInvalid)
	}
	if err := workloadjwt.Verify(ctx, tok, keys, policies[0].Issuer, now); err != nil {
		return nil, classifyVerifyError(err)
	}
	claims := tok.Claims()
	policy, err := pickPolicy(policies, claims, strings.TrimSpace(in.Policy), now)
	if err != nil {
		jti, _ := claims["jti"].(string)
		return nil, &WorkloadRefusal{Err: err, ClaimSummary: claimSummary(issuer, nil, claims, replayKey(issuer, jti))}
	}
	ttl := in.TTLMinutes
	if ttl == 0 {
		ttl = policy.TTLMinutes
	}
	if ttl < 1 || ttl > policy.TTLMinutes {
		return nil, ErrWorkloadTTL
	}

	jti, _ := claims["jti"].(string)
	replayID := replayKey(issuer, jti)
	if err := s.spendJTI(ctx, replayID, policy.ID, claims.Expiry().Add(workloadjwt.ClockSkew), now); err != nil {
		return nil, err
	}
	result, err := s.mintWorkloadKey(ctx, policy, ttl, now)
	if err != nil {
		// The key was never issued, so the token may be retried; a GitLab job has only one.
		s.unspendJTI(ctx, replayID)
		return nil, err
	}
	return &WorkloadExchangeOutcome{
		Result:       &WorkloadExchangeResult{CreateAPIKeyResult: *result, PolicyID: policy.ID, PolicyName: policy.Name},
		Policy:       policy,
		ClaimSummary: claimSummary(issuer, policy, claims, replayID),
	}, nil
}

// WorkloadRefusal is a refusal of a token whose signature verified, carrying what the audit row
// records about it; Unwrap gives the sentinel the handler maps to a response.
type WorkloadRefusal struct {
	Err          error
	ClaimSummary string
}

func (e *WorkloadRefusal) Error() string { return e.Err.Error() }
func (e *WorkloadRefusal) Unwrap() error { return e.Err }

// exactIssuer keeps the policies whose stored issuer equals issuer byte for byte.
func exactIssuer(policies []TrustPolicy, issuer string) []TrustPolicy {
	out := policies[:0]
	for _, p := range policies {
		if p.Issuer == issuer {
			out = append(out, p)
		}
	}
	return out
}

// classifyVerifyError maps the verifier's sentinels onto the exchange's.
func classifyVerifyError(err error) error {
	switch {
	case errors.Is(err, workloadjwt.ErrJWKSUnavailable):
		return fmt.Errorf("%w: %w", ErrWorkloadKeysUnreadable, err)
	case errors.Is(err, workloadjwt.ErrExpired), errors.Is(err, workloadjwt.ErrNotYetValid),
		errors.Is(err, workloadjwt.ErrTooOld), errors.Is(err, workloadjwt.ErrLifetime):
		return fmt.Errorf("%w: %w", ErrWorkloadTokenExpired, err)
	default:
		return fmt.Errorf("%w: %w", ErrWorkloadTokenInvalid, err)
	}
}

// pickPolicy keeps the policies whose audience and every rule accept the claims and whose maximum
// token age the token is within, narrowed to the one named. Exactly one must remain; a token only
// too old for the policies that would accept it is refused as expired.
func pickPolicy(policies []TrustPolicy, claims workloadjwt.Claims, named string, now time.Time) (*TrustPolicy, error) {
	var hits []*TrustPolicy
	tooOld := false
	age := now.Sub(claims.IssuedAt())
	for i := range policies {
		p := &policies[i]
		if named != "" && named != p.ID && named != p.Name {
			continue
		}
		if !claims.HasAudience(p.Audience) || !rulesMatch(p.ClaimRules, claims) {
			continue
		}
		if age > time.Duration(p.MaxTokenAgeMinutes)*time.Minute+workloadjwt.ClockSkew {
			tooOld = true
			continue
		}
		hits = append(hits, p)
	}
	switch len(hits) {
	case 0:
		if tooOld {
			return nil, fmt.Errorf("%w: older than the trust policy's maximum token age", ErrWorkloadTokenExpired)
		}
		return nil, ErrWorkloadNoPolicy
	case 1:
		return hits[0], nil
	default:
		return nil, ErrWorkloadAmbiguous
	}
}

// replayKey is the stored identity of a token: issuer and jti hashed, so neither is kept in clear.
func replayKey(issuer, jti string) string {
	sum := sha256.Sum256([]byte(issuer + "\n" + jti))
	return hex.EncodeToString(sum[:])
}

// spendJTI records the token as used until expiresAt. The primary key makes a second insert fail
// on every engine, which is the replay refusal, also between nodes racing on one token.
func (s *Service) spendJTI(ctx context.Context, id, policyID string, expiresAt, now time.Time) error {
	stamp := now.UTC().Format(time.RFC3339)
	if _, err := s.db.ExecContext(ctx, `DELETE FROM api_key_workload_jtis WHERE id = ? AND expires_at < ?`, id, stamp); err != nil {
		return fmt.Errorf("clearing a stale replay record: %w", err)
	}
	_, insertErr := s.db.ExecContext(ctx,
		`INSERT INTO api_key_workload_jtis (id, policy_id, expires_at, created_at, updated_at) VALUES (?, ?, ?, ?, ?)`,
		id, policyID, expiresAt.UTC().Format(time.RFC3339), stamp, stamp)
	if insertErr == nil {
		return nil
	}
	var n int
	if err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM api_key_workload_jtis WHERE id = ?`, id).Scan(&n); err != nil {
		return fmt.Errorf("recording workload token: %w", insertErr)
	}
	if n > 0 {
		return ErrWorkloadReplay
	}
	return fmt.Errorf("recording workload token: %w", insertErr)
}

// unspendJTI forgets a token whose key could not be minted.
func (s *Service) unspendJTI(ctx context.Context, id string) {
	if _, err := s.db.ExecContext(context.WithoutCancel(ctx), `DELETE FROM api_key_workload_jtis WHERE id = ?`, id); err != nil {
		slog.Warn("workload exchange: releasing an unspent token failed", "error", err)
	}
}

// PurgeWorkloadJTIs deletes replay records of tokens that have expired, at most 1000 per call.
func (s *Service) PurgeWorkloadJTIs(ctx context.Context, now time.Time) (int64, error) {
	cutoff := now.UTC().Format(time.RFC3339)
	var deleted int64
	err := inTx(ctx, s.db, func(tx *sql.Tx) error {
		ids, err := txIDs(ctx, tx, `SELECT id FROM api_key_workload_jtis WHERE expires_at < ? LIMIT 1000`, cutoff)
		if err != nil || len(ids) == 0 {
			return err
		}
		res, err := tx.ExecContext(ctx, `DELETE FROM api_key_workload_jtis WHERE id IN (`+placeholders(len(ids))+`)`, anyArgs(ids)...) // SQL identifier: placeholders() emits only "?" markers
		if err != nil {
			return fmt.Errorf("deleting expired workload token records: %w", err)
		}
		deleted = db.RowsAffected(res)
		return nil
	})
	return deleted, err
}

// mintWorkloadKey inserts the ephemeral key. With scopes the key carries only them, so it is the
// scopes intersected with the principal's roles; without, it carries the roles themselves.
func (s *Service) mintWorkloadKey(ctx context.Context, p *TrustPolicy, ttl int, now time.Time) (*CreateAPIKeyResult, error) {
	plain, hash, display, err := newKeyMaterial()
	if err != nil {
		return nil, err
	}
	roleIDs, scopes := p.RoleIDs, []string{}
	if len(p.Scopes) > 0 {
		roleIDs, scopes = nil, p.Scopes
	}
	id := xid.New().String()
	stamp := now.UTC().Format(time.RFC3339)
	expiresAt := now.Add(time.Duration(ttl) * time.Minute).UTC().Format(time.RFC3339)
	row := keyRow{
		id: id, userID: p.PrincipalID, name: workloadKeyName(p.Name), hash: hash, display: display,
		scopes: scopes, cidrs: []string{}, expiresAt: &expiresAt, ephemeral: true, workloadPolicyID: p.ID, now: stamp,
	}
	err = inTx(ctx, s.db, func(tx *sql.Tx) error {
		if err := capLiveWorkloadKeys(ctx, tx, p.ID, p.Revision, stamp); err != nil {
			return err
		}
		if err := insertKeyRow(ctx, tx, &row); err != nil {
			return err
		}
		if err := replaceRoles(ctx, tx, id, roleIDs, stamp); err != nil {
			return err
		}
		return replaceEnvironments(ctx, tx, id, p.EnvironmentIDs, stamp)
	})
	if err != nil {
		return nil, err
	}
	return s.resultFor(ctx, id, plain)
}

// capLiveWorkloadKeys stamps the policy row first, which locks it until commit on every engine,
// so concurrent exchanges count one after another. A policy disabled, deleted or edited since it
// matched the token (its revision moved) refuses, so no key is minted under rules that changed.
func capLiveWorkloadKeys(ctx context.Context, tx *sql.Tx, policyID string, revision int, now string) error {
	res, err := tx.ExecContext(ctx,
		`UPDATE api_key_trust_policies SET last_exchange_at = ? WHERE id = ? AND enabled = 1 AND revision = ?`, now, policyID, revision)
	if err != nil {
		return fmt.Errorf("locking trust policy: %w", err)
	}
	if db.RowsAffected(res) == 0 {
		return ErrWorkloadNoPolicy
	}
	var live int
	if err := tx.QueryRowContext(ctx,
		`SELECT COUNT(*) FROM api_keys WHERE workload_policy_id = ? AND is_active = 1 AND expires_at > ?`,
		policyID, now).Scan(&live); err != nil {
		return fmt.Errorf("counting live workload keys: %w", err)
	}
	if live >= MaxLiveWorkloadKeys {
		return ErrWorkloadTooMany
	}
	return nil
}

func workloadKeyName(policyName string) string {
	name := "workload: " + policyName
	if utf8.RuneCountInString(name) > maxKeyNameRunes {
		name = string([]rune(name)[:maxKeyNameRunes])
	}
	return name
}

// summaryClaims are reported for every issuer when present; the policy's own rule claims follow.
var summaryClaims = []string{"sub", "repository", "ref", "environment", "workflow", "run_id", "project_path", "ref_type", "pipeline_id", "job_id"}

// claimSummary is the audit description of an exchange: the issuer, the policy (none for a refused
// token), the identifying claims and a short digest of the jti. It never holds the token or signature.
func claimSummary(issuer string, p *TrustPolicy, claims workloadjwt.Claims, replayID string) string {
	parts := []string{"policy=none", "iss=" + clip(issuer)}
	seen := map[string]bool{}
	names := append([]string{}, summaryClaims...)
	if p != nil {
		parts = append([]string{"policy=" + p.ID, "policy_name=" + clip(p.Name)}, parts[1:]...)
		for _, r := range p.ClaimRules {
			names = append(names, r.Claim)
		}
	}
	for _, name := range names {
		if seen[name] {
			continue
		}
		seen[name] = true
		if v, ok := claims.Value(name); ok {
			parts = append(parts, name+"="+clip(v))
		}
	}
	return strings.Join(append(parts, "jti_sha256="+replayID[:16]), " ")
}

// clip removes control characters and spaces and caps a claim value for the audit line.
func clip(v string) string {
	v = strings.Map(func(r rune) rune {
		if r < 0x20 || r == 0x7f || r == ' ' {
			return '_'
		}
		return r
	}, v)
	if utf8.RuneCountInString(v) > 200 {
		v = string([]rune(v)[:200])
	}
	return v
}

// IsWorkloadKey is the rbac workload check: keyID is an ephemeral key owned by ownerID that an
// enabled trust policy minted for exactly that principal.
func (s *Service) IsWorkloadKey(ctx context.Context, keyID, ownerID string) (bool, error) {
	ctx, cancel := context.WithTimeout(ctx, admissionQueryTimeout)
	defer cancel()
	var n int
	err := s.db.QueryRowContext(ctx,
		`SELECT COUNT(*) FROM api_keys ak
		  INNER JOIN api_key_trust_policies p ON p.id = ak.workload_policy_id
		  WHERE ak.id = ? AND ak.user_id = ? AND ak.ephemeral = 1 AND p.principal_id = ak.user_id AND p.enabled = 1`,
		keyID, ownerID).Scan(&n)
	if err != nil {
		return false, fmt.Errorf("checking workload key: %w", err)
	}
	return n == 1, nil
}
