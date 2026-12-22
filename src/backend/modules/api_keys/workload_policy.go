// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package apikeys

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"regexp"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/rs/xid"

	"github.com/therealmcsparrow/mcharbor/core/auth"
	"github.com/therealmcsparrow/mcharbor/core/db"
	"github.com/therealmcsparrow/mcharbor/core/rbac"
	"github.com/therealmcsparrow/mcharbor/modules/api_keys/workloadjwt"
)

// Issuer presets. A preset fills the issuer when none is given and names the claims that pin a
// token to one repository or project, at least one of which a policy must constrain.
const (
	PresetGitHub = "github"
	PresetGitLab = "gitlab"
	PresetCustom = "custom"

	GitHubIssuer = "https://token.actions.githubusercontent.com"
	GitLabIssuer = "https://gitlab.com"

	maxPolicyNameRunes = 100
	// DefaultMaxTokenAgeMinutes is how old a CI token may be when exchanged unless the policy says
	// otherwise; MaxTokenAgeCapMinutes is the most a policy may allow, for long GitLab jobs.
	DefaultMaxTokenAgeMinutes = 60
	MaxTokenAgeCapMinutes     = int(workloadjwt.MaxTokenAgeCap / time.Minute)
	maxDescriptionRunes       = 500
	maxIssuerLength           = 190
	maxAudienceLength         = 200
	maxClaimRules             = 16
	maxPatternLength          = 256
	workloadPrincipalTag      = "workload-"
)

// bindingClaims are, per preset, the claims whose rule ties a token to its owner. A custom issuer
// has no list, since its claim names are unknown; contextClaims are excluded there instead.
var bindingClaims = map[string]map[string]bool{
	PresetGitHub: {"sub": true, "repository": true, "repository_owner": true, "repository_id": true, "repository_owner_id": true},
	PresetGitLab: {"sub": true, "project_path": true, "namespace_path": true, "project_id": true, "namespace_id": true},
}

// contextClaims never identify an owner on a custom issuer: registered JWT claims and the CI
// context (branch, event, deployment environment) that any repository can produce. A claim
// starting with "ref" is excluded too.
var contextClaims = map[string]bool{
	"iss": true, "aud": true, "jti": true, "iat": true, "exp": true, "nbf": true,
	"event_name": true, "environment": true,
}

// subjectOwnerRE are, per preset, the subject forms whose literal start names the owner:
// GitHub's repo:<owner>/..., repository_owner:<owner>:... and repository_owner_id:<n>:...
// customisations, and GitLab's project_path:<group>/....
var subjectOwnerRE = map[string][]*regexp.Regexp{
	PresetGitHub: {
		regexp.MustCompile(`^repo:[^/:*?]+/`),
		regexp.MustCompile(`^repository_owner:[^:*?]+:`),
		regexp.MustCompile(`^repository_owner_id:[0-9]+:`),
	},
	PresetGitLab: {regexp.MustCompile(`^project_path:[^/:*?]+/`)},
}

var claimNameRE = regexp.MustCompile(`^[A-Za-z0-9_.:-]{1,64}$`)

// presetForIssuer names the preset a hosted issuer must use: GitHub's (with or without a
// /<enterprise> path) and gitlab.com. Any other issuer may pick its preset.
func presetForIssuer(issuer string) string {
	u, err := url.Parse(issuer)
	if err != nil {
		return ""
	}
	switch strings.ToLower(u.Hostname()) {
	case "token.actions.githubusercontent.com":
		return PresetGitHub
	case "gitlab.com":
		return PresetGitLab
	}
	return ""
}

// Validation errors of a trust policy; the handler maps each to an i18n code.
var (
	ErrWorkloadNameRequired     = errors.New("trust policy name is required")
	ErrWorkloadNameTaken        = errors.New("a trust policy with this name exists")
	ErrWorkloadIssuerInvalid    = errors.New("trust policy issuer must be an https URL")
	ErrWorkloadPresetInvalid    = errors.New("trust policy issuer preset is unknown")
	ErrWorkloadAudienceInvalid  = errors.New("trust policy audience is invalid")
	ErrWorkloadRulesInvalid     = errors.New("trust policy claim rules are malformed")
	ErrWorkloadRulesUnbound     = errors.New("trust policy claim rules do not pin a repository or project")
	ErrWorkloadRolesRequired    = errors.New("trust policy grants no role")
	ErrWorkloadScopeOutsideRole = errors.New("trust policy scope is not carried by its roles")
	ErrWorkloadTTLInvalid       = errors.New("trust policy lifetime must be 1 to 60 minutes")
	ErrWorkloadMaxAgeInvalid    = errors.New("trust policy maximum token age must be 1 to 360 minutes")
	ErrWorkloadPolicyNotFound   = errors.New("trust policy not found")
)

// ClaimRule requires the token's claim to match Pattern, a glob where * matches any run of
// characters (slashes included) and ? matches one.
type ClaimRule struct {
	Claim   string `json:"claim"`
	Pattern string `json:"pattern"`
}

// TrustPolicy says which CI tokens may be exchanged for a short-lived key, and what that key gets.
// Each policy owns one service principal, holding its roles, that the minted keys belong to.
type TrustPolicy struct {
	ID             string      `json:"id"`
	Name           string      `json:"name"`
	Description    string      `json:"description"`
	IssuerPreset   string      `json:"issuerPreset"`
	Issuer         string      `json:"issuer"`
	Audience       string      `json:"audience"`
	ClaimRules     []ClaimRule `json:"claimRules"`
	RoleIDs        []string    `json:"roleIds"`
	Scopes         []string    `json:"scopes"`
	EnvironmentIDs []string    `json:"environmentIds"`
	TTLMinutes     int         `json:"ttlMinutes"`
	// MaxTokenAgeMinutes is how long after its iat a token may still be exchanged.
	MaxTokenAgeMinutes int  `json:"maxTokenAgeMinutes"`
	Enabled            bool `json:"enabled"`
	// Revision grows on every edit; a key is minted only under the revision that matched it.
	Revision          int    `json:"revision"`
	PrincipalID       string `json:"principalId"`
	PrincipalUsername string `json:"principalUsername"`
	CreatedBy         string `json:"createdBy"`
	// CreatedByUsername names the creator; empty once that account is gone.
	CreatedByUsername string  `json:"createdByUsername"`
	LastExchangeAt    *string `json:"lastExchangeAt"`
	CreatedAt         string  `json:"createdAt"`
	UpdatedAt         string  `json:"updatedAt"`
}

// TrustPolicyInput is the create and replace body. Enabled nil means enabled.
type TrustPolicyInput struct {
	Name           string      `json:"name"`
	Description    string      `json:"description"`
	IssuerPreset   string      `json:"issuerPreset"`
	Issuer         string      `json:"issuer"`
	Audience       string      `json:"audience"`
	ClaimRules     []ClaimRule `json:"claimRules"`
	RoleIDs        []string    `json:"roleIds"`
	Scopes         []string    `json:"scopes"`
	EnvironmentIDs []string    `json:"environmentIds"`
	TTLMinutes     int         `json:"ttlMinutes"`
	// MaxTokenAgeMinutes is 60 when zero, at most 360.
	MaxTokenAgeMinutes int   `json:"maxTokenAgeMinutes"`
	Enabled            *bool `json:"enabled"`
}

// NormalizePolicyInput trims and defaults in, then checks everything that needs no database:
// the issuer, audience, rules and lifetime. Grants are checked by ValidatePolicyGrants.
func NormalizePolicyInput(in *TrustPolicyInput) error {
	in.Name = strings.TrimSpace(in.Name)
	if in.Name == "" || utf8.RuneCountInString(in.Name) > maxPolicyNameRunes || hasControl(in.Name) {
		return ErrWorkloadNameRequired
	}
	in.Description = strings.TrimSpace(in.Description)
	if utf8.RuneCountInString(in.Description) > maxDescriptionRunes {
		in.Description = string([]rune(in.Description)[:maxDescriptionRunes])
	}
	in.IssuerPreset = strings.TrimSpace(in.IssuerPreset)
	in.Issuer = strings.TrimSpace(in.Issuer)
	switch in.IssuerPreset {
	case PresetGitHub:
		if in.Issuer == "" {
			in.Issuer = GitHubIssuer
		}
	case PresetGitLab:
		if in.Issuer == "" {
			in.Issuer = GitLabIssuer
		}
	case PresetCustom, "":
	default:
		return ErrWorkloadPresetInvalid
	}
	if err := checkIssuer(in.Issuer); err != nil {
		return err
	}
	// The preset decides which claims pin an owner, so for the two hosted issuers it is derived
	// here and never taken from the client: custom rules on GitHub's issuer would let "ref" or
	// "environment" stand in for the repository.
	if derived := presetForIssuer(in.Issuer); derived != "" {
		if in.IssuerPreset != "" && in.IssuerPreset != derived {
			return ErrWorkloadPresetInvalid
		}
		in.IssuerPreset = derived
	} else if in.IssuerPreset == "" {
		in.IssuerPreset = PresetCustom
	}
	in.Audience = strings.TrimSpace(in.Audience)
	if in.Audience == "" || len(in.Audience) > maxAudienceLength || strings.ContainsFunc(in.Audience, unicode.IsSpace) || hasControl(in.Audience) {
		return ErrWorkloadAudienceInvalid
	}
	rules, err := normalizeRules(in.ClaimRules, in.IssuerPreset)
	if err != nil {
		return err
	}
	in.ClaimRules = rules
	if in.TTLMinutes == 0 {
		in.TTLMinutes = DefaultExchangeTTLMinutes
	}
	if in.TTLMinutes < 1 || in.TTLMinutes > MaxExchangeTTLMinutes {
		return ErrWorkloadTTLInvalid
	}
	if in.MaxTokenAgeMinutes == 0 {
		in.MaxTokenAgeMinutes = DefaultMaxTokenAgeMinutes
	}
	if in.MaxTokenAgeMinutes < 1 || in.MaxTokenAgeMinutes > MaxTokenAgeCapMinutes {
		return ErrWorkloadMaxAgeInvalid
	}
	in.RoleIDs = dedupe(in.RoleIDs)
	in.Scopes = dedupe(in.Scopes)
	in.EnvironmentIDs = dedupe(in.EnvironmentIDs)
	if len(in.RoleIDs) == 0 {
		return ErrWorkloadRolesRequired
	}
	return nil
}

// checkIssuer accepts an absolute https URL without query, fragment or user info. The issuer is
// compared to the token's iss byte for byte, so it is stored exactly as entered.
func checkIssuer(issuer string) error {
	if issuer == "" || len(issuer) > maxIssuerLength || hasControl(issuer) {
		return ErrWorkloadIssuerInvalid
	}
	u, err := url.Parse(issuer)
	if err != nil || workloadjwt.CheckHTTPSURL(u) != nil || u.RawQuery != "" || u.ForceQuery {
		return ErrWorkloadIssuerInvalid
	}
	return nil
}

// normalizeRules checks each rule and that at least one pins the token's owner: a rule on a
// binding claim that is either fully literal or has a literal prefix reaching past a "/".
func normalizeRules(in []ClaimRule, preset string) ([]ClaimRule, error) {
	if len(in) == 0 || len(in) > maxClaimRules {
		return nil, ErrWorkloadRulesInvalid
	}
	out := make([]ClaimRule, 0, len(in))
	bound := false
	for _, r := range in {
		r.Claim = strings.TrimSpace(r.Claim)
		r.Pattern = strings.TrimSpace(r.Pattern)
		if !claimNameRE.MatchString(r.Claim) || r.Pattern == "" || len(r.Pattern) > maxPatternLength || hasControl(r.Pattern) {
			return nil, ErrWorkloadRulesInvalid
		}
		if pinsOwner(r, preset) {
			bound = true
		}
		out = append(out, r)
	}
	if !bound {
		return nil, ErrWorkloadRulesUnbound
	}
	return out, nil
}

// pinsOwner reports whether r alone narrows tokens to one owner. "*/app", "repo:*" and, on a
// custom issuer, any context claim do not.
func pinsOwner(r ClaimRule, preset string) bool {
	if claims, ok := bindingClaims[preset]; ok && !claims[r.Claim] {
		return false
	}
	if preset == PresetCustom && (contextClaims[r.Claim] || strings.HasPrefix(r.Claim, "ref")) {
		return false
	}
	prefix, literal := literalPrefix(r.Pattern)
	if forms, ok := subjectOwnerRE[preset]; ok && r.Claim == "sub" {
		subject := prefix
		if literal {
			// A whole subject may end right after the owner, as in "repository_owner_id:123".
			subject += ":"
		}
		for _, re := range forms {
			if re.MatchString(subject) {
				return true
			}
		}
		return false
	}
	if literal {
		return true
	}
	// "acme/*" pins the owner acme; "acme*" would also match "acme-evil/app".
	return strings.Index(prefix, "/") > 0
}

// literalPrefix returns the pattern up to its first wildcard, and whether it has none.
func literalPrefix(pattern string) (string, bool) {
	i := strings.IndexAny(pattern, "*?")
	if i < 0 {
		return pattern, true
	}
	return pattern[:i], false
}

// globMatch matches s against pattern, where * is any run of characters and ? one character.
func globMatch(pattern, s string) bool {
	p, str := []rune(pattern), []rune(s)
	pi, si := 0, 0
	star, mark := -1, 0
	for si < len(str) {
		switch {
		case pi < len(p) && (p[pi] == '?' || p[pi] == str[si]):
			pi++
			si++
		case pi < len(p) && p[pi] == '*':
			star, mark = pi, si
			pi++
		case star >= 0:
			pi = star + 1
			mark++
			si = mark
		default:
			return false
		}
	}
	for pi < len(p) && p[pi] == '*' {
		pi++
	}
	return pi == len(p)
}

// rulesMatch reports whether every rule matches its claim; a missing or non-scalar claim fails.
func rulesMatch(rules []ClaimRule, claims workloadjwt.Claims) bool {
	if len(rules) == 0 {
		return false
	}
	for _, r := range rules {
		v, ok := claims.Value(r.Claim)
		if !ok || !globMatch(r.Pattern, v) {
			return false
		}
	}
	return true
}

func hasControl(s string) bool {
	return strings.ContainsFunc(s, unicode.IsControl)
}

// ValidatePolicyGrants checks the grant against the caller, as for any key the caller mints, and
// that every scope is carried by the policy's roles: the roles are what the service principal
// holds, so a scope outside them would grant nothing and only mislead.
func (s *Service) ValidatePolicyGrants(ctx context.Context, callerID string, in *TrustPolicyInput) error {
	if err := s.ValidateGrants(ctx, callerID, in.RoleIDs, in.Scopes, in.EnvironmentIDs, true); err != nil {
		return err
	}
	if len(in.Scopes) == 0 {
		return nil
	}
	perms, err := s.rolePermissions(ctx, in.RoleIDs)
	if err != nil {
		return err
	}
	held := make(map[string]bool, len(perms))
	for _, p := range perms {
		held[p] = true
	}
	for _, scope := range in.Scopes {
		if !held["*"] && !held[scope] {
			return ErrWorkloadScopeOutsideRole
		}
	}
	return nil
}

const selectPolicy = `SELECT p.id, p.name, p.description, p.issuer_preset, p.issuer, p.audience, p.claim_rules,
        p.role_ids, p.scopes, p.environment_ids, p.ttl_minutes, p.max_token_age_minutes, p.enabled, p.revision, p.principal_id,
        COALESCE(u.username, ''), p.created_by, COALESCE(cb.username, ''), p.last_exchange_at, p.created_at, p.updated_at
   FROM api_key_trust_policies p
   LEFT JOIN users u ON u.id = p.principal_id
   LEFT JOIN users cb ON cb.id = p.created_by`

func scanPolicy(row scannable) (*TrustPolicy, error) {
	var p TrustPolicy
	var rules, roles, scopes, envs string
	var enabled int
	var last sql.NullString
	if err := row.Scan(&p.ID, &p.Name, &p.Description, &p.IssuerPreset, &p.Issuer, &p.Audience, &rules,
		&roles, &scopes, &envs, &p.TTLMinutes, &p.MaxTokenAgeMinutes, &enabled, &p.Revision, &p.PrincipalID, &p.PrincipalUsername,
		&p.CreatedBy, &p.CreatedByUsername, &last, &p.CreatedAt, &p.UpdatedAt); err != nil {
		return nil, err
	}
	p.Enabled = enabled == 1
	p.ClaimRules = decodeJSON(rules, []ClaimRule{})
	p.RoleIDs = decodeJSON(roles, []string{})
	p.Scopes = decodeJSON(scopes, []string{})
	p.EnvironmentIDs = decodeJSON(envs, []string{})
	if last.Valid {
		p.LastExchangeAt = &last.String
	}
	return &p, nil
}

// ListPolicies returns every trust policy, newest first.
func (s *Service) ListPolicies(ctx context.Context) ([]TrustPolicy, error) {
	return s.queryPolicies(ctx, selectPolicy+` ORDER BY p.created_at DESC LIMIT 1000`)
}

// enabledPoliciesFor returns the enabled policies of one issuer, the only ones a token may use.
func (s *Service) enabledPoliciesFor(ctx context.Context, issuer string) ([]TrustPolicy, error) {
	return s.queryPolicies(ctx, selectPolicy+` WHERE p.issuer = ? AND p.enabled = 1 ORDER BY p.created_at LIMIT 1000`, issuer)
}

func (s *Service) queryPolicies(ctx context.Context, query string, args ...any) ([]TrustPolicy, error) {
	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("querying trust policies: %w", err)
	}
	defer func() { logCloseErr(rows.Close()) }()
	out := []TrustPolicy{}
	for rows.Next() {
		p, err := scanPolicy(rows)
		if err != nil {
			return nil, fmt.Errorf("scanning trust policy: %w", err)
		}
		out = append(out, *p)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterating trust policies: %w", err)
	}
	return out, nil
}

// Policy returns one trust policy, or ErrWorkloadPolicyNotFound.
func (s *Service) Policy(ctx context.Context, id string) (*TrustPolicy, error) {
	p, err := scanPolicy(s.db.QueryRowContext(ctx, selectPolicy+` WHERE p.id = ?`, id))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrWorkloadPolicyNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("querying trust policy: %w", err)
	}
	return p, nil
}

// policyJSON is the encoded list columns of one policy row.
type policyJSON struct{ rules, roles, scopes, envs string }

func encodePolicy(in *TrustPolicyInput) (policyJSON, error) {
	var out policyJSON
	for _, f := range []struct {
		dst *string
		v   any
	}{{&out.rules, in.ClaimRules}, {&out.roles, nonNil(in.RoleIDs)}, {&out.scopes, nonNil(in.Scopes)}, {&out.envs, nonNil(in.EnvironmentIDs)}} {
		raw, err := json.Marshal(f.v)
		if err != nil {
			return out, fmt.Errorf("encoding trust policy: %w", err)
		}
		*f.dst = string(raw)
	}
	return out, nil
}

// nameTaken reports whether another policy already uses name.
func nameTaken(ctx context.Context, tx *sql.Tx, name, exceptID string) error {
	var n int
	if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM api_key_trust_policies WHERE name = ? AND id <> ?`, name, exceptID).Scan(&n); err != nil {
		return fmt.Errorf("checking trust policy name: %w", err)
	}
	if n > 0 {
		return ErrWorkloadNameTaken
	}
	return nil
}

// CreatePolicy stores a normalized, grant-checked policy with its own service principal, which
// is given the policy's roles globally. The principal never signs in and owns only workload keys.
func (s *Service) CreatePolicy(ctx context.Context, callerID string, in *TrustPolicyInput) (*TrustPolicy, error) {
	enc, err := encodePolicy(in)
	if err != nil {
		return nil, err
	}
	id, principalID := xid.New().String(), xid.New().String()
	now := time.Now().UTC().Format(time.RFC3339)
	enabled := in.Enabled == nil || *in.Enabled
	err = inTx(ctx, s.db, func(tx *sql.Tx) error {
		if err := nameTaken(ctx, tx, in.Name, ""); err != nil {
			return err
		}
		roleName, err := firstRoleName(ctx, tx, in.RoleIDs)
		if err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx,
			`INSERT INTO users (id, username, password_hash, display_name, role, auth_provider, principal_kind, is_active, created_at, updated_at)
			 VALUES (?, ?, '', ?, ?, ?, ?, 1, ?, ?)`,
			principalID, workloadPrincipalTag+id, principalDisplayName(in.Name), roleName, auth.AuthProviderWorkload, rbac.PrincipalKindService, now, now); err != nil {
			return fmt.Errorf("creating workload service principal: %w", err)
		}
		if err := replacePrincipalRoles(ctx, tx, principalID, in.RoleIDs, now); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx,
			`INSERT INTO api_key_trust_policies (id, name, description, issuer_preset, issuer, audience, claim_rules,
			        role_ids, scopes, environment_ids, ttl_minutes, max_token_age_minutes, enabled, principal_id, created_by, created_at, updated_at)
			 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			id, in.Name, in.Description, in.IssuerPreset, in.Issuer, in.Audience, enc.rules, enc.roles, enc.scopes, enc.envs,
			in.TTLMinutes, in.MaxTokenAgeMinutes, boolInt(enabled), principalID, callerID, now, now); err != nil {
			return fmt.Errorf("inserting trust policy: %w", err)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	s.rbac.InvalidateCache(principalID)
	return s.Policy(ctx, id)
}

// UpdatePolicy replaces a policy, re-grants its principal and revokes every live key it minted,
// so no key outlives the grant, fence or rules it was issued under. actorID is recorded because
// whoever edits the rules can point the policy at their own CI job.
func (s *Service) UpdatePolicy(ctx context.Context, id, actorID string, in *TrustPolicyInput) (*TrustPolicy, error) {
	current, err := s.Policy(ctx, id)
	if err != nil {
		return nil, err
	}
	enc, err := encodePolicy(in)
	if err != nil {
		return nil, err
	}
	now := time.Now().UTC().Format(time.RFC3339)
	enabled := in.Enabled == nil || *in.Enabled
	var revoked []string
	err = inTx(ctx, s.db, func(tx *sql.Tx) error {
		if err := nameTaken(ctx, tx, in.Name, id); err != nil {
			return err
		}
		res, err := tx.ExecContext(ctx,
			`UPDATE api_key_trust_policies SET name = ?, description = ?, issuer_preset = ?, issuer = ?, audience = ?,
			        claim_rules = ?, role_ids = ?, scopes = ?, environment_ids = ?, ttl_minutes = ?, max_token_age_minutes = ?, enabled = ?, revision = revision + 1, updated_by = ?, updated_at = ?
			  WHERE id = ?`,
			in.Name, in.Description, in.IssuerPreset, in.Issuer, in.Audience, enc.rules, enc.roles, enc.scopes, enc.envs,
			in.TTLMinutes, in.MaxTokenAgeMinutes, boolInt(enabled), actorID, now, id)
		if err != nil {
			return fmt.Errorf("updating trust policy: %w", err)
		}
		if db.RowsAffected(res) == 0 {
			return ErrWorkloadPolicyNotFound
		}
		roleName, err := firstRoleName(ctx, tx, in.RoleIDs)
		if err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `UPDATE users SET display_name = ?, role = ?, updated_at = ? WHERE id = ?`,
			principalDisplayName(in.Name), roleName, now, current.PrincipalID); err != nil {
			return fmt.Errorf("updating workload service principal: %w", err)
		}
		if err := replacePrincipalRoles(ctx, tx, current.PrincipalID, in.RoleIDs, now); err != nil {
			return err
		}
		revoked, err = revokeWorkloadKeys(ctx, tx, id, now)
		return err
	})
	if err != nil {
		return nil, err
	}
	s.rbac.InvalidateCache(current.PrincipalID)
	s.invalidate(revoked)
	return s.Policy(ctx, id)
}

// DeletePolicy removes a policy, revokes its live keys and disables its service principal, whose
// row stays so the audit trail of what it did keeps a name.
func (s *Service) DeletePolicy(ctx context.Context, id string) (*TrustPolicy, error) {
	current, err := s.Policy(ctx, id)
	if err != nil {
		return nil, err
	}
	now := time.Now().UTC().Format(time.RFC3339)
	var revoked []string
	err = inTx(ctx, s.db, func(tx *sql.Tx) error {
		var err error
		if revoked, err = revokeWorkloadKeys(ctx, tx, id, now); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `DELETE FROM api_key_trust_policies WHERE id = ?`, id); err != nil {
			return fmt.Errorf("deleting trust policy: %w", err)
		}
		if _, err := tx.ExecContext(ctx, `DELETE FROM user_roles WHERE user_id = ?`, current.PrincipalID); err != nil {
			return fmt.Errorf("clearing workload principal roles: %w", err)
		}
		if _, err := tx.ExecContext(ctx, `UPDATE users SET is_active = 0, updated_at = ? WHERE id = ?`, now, current.PrincipalID); err != nil {
			return fmt.Errorf("disabling workload service principal: %w", err)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	s.rbac.InvalidateCache(current.PrincipalID)
	s.invalidate(revoked)
	return current, nil
}

// revokeWorkloadKeys deactivates the live keys a policy minted and returns their ids.
func revokeWorkloadKeys(ctx context.Context, tx *sql.Tx, policyID, now string) ([]string, error) {
	ids, err := txIDs(ctx, tx, `SELECT id FROM api_keys WHERE workload_policy_id = ? AND is_active = 1 LIMIT 1000`, policyID)
	if err != nil {
		return nil, err
	}
	if _, err := tx.ExecContext(ctx, `UPDATE api_keys SET is_active = 0, updated_at = ? WHERE workload_policy_id = ? AND is_active = 1`, now, policyID); err != nil {
		return nil, fmt.Errorf("revoking workload keys: %w", err)
	}
	return ids, nil
}

// replacePrincipalRoles makes roleIDs the principal's only, global, role assignments.
func replacePrincipalRoles(ctx context.Context, tx *sql.Tx, principalID string, roleIDs []string, now string) error {
	if _, err := tx.ExecContext(ctx, `DELETE FROM user_roles WHERE user_id = ?`, principalID); err != nil {
		return fmt.Errorf("clearing workload principal roles: %w", err)
	}
	for _, roleID := range dedupe(roleIDs) {
		if _, err := tx.ExecContext(ctx,
			`INSERT INTO user_roles (id, user_id, role_id, environment_id, stack_name, created_at, updated_at)
			 VALUES (?, ?, ?, NULL, NULL, ?, ?)`, xid.New().String(), principalID, roleID, now, now); err != nil {
			return fmt.Errorf("assigning workload principal role: %w", err)
		}
	}
	return nil
}

// firstRoleName is the legacy users.role label of the principal; authorization never reads it.
func firstRoleName(ctx context.Context, tx *sql.Tx, roleIDs []string) (string, error) {
	if len(roleIDs) == 0 {
		return "", ErrWorkloadRolesRequired
	}
	var name string
	err := tx.QueryRowContext(ctx, `SELECT name FROM roles WHERE id = ?`, roleIDs[0]).Scan(&name)
	if errors.Is(err, sql.ErrNoRows) {
		return "", ErrGrantInvalid
	}
	if err != nil {
		return "", fmt.Errorf("reading role name: %w", err)
	}
	return name, nil
}

func principalDisplayName(policyName string) string {
	return "Workload: " + policyName
}

func boolInt(b bool) int {
	if b {
		return 1
	}
	return 0
}

// IsWorkloadPrincipal reports whether userID is the service principal of a trust policy.
func (s *Service) IsWorkloadPrincipal(ctx context.Context, userID string) (bool, error) {
	var n int
	if err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM users WHERE id = ? AND auth_provider = ?`, userID, auth.AuthProviderWorkload).Scan(&n); err != nil {
		return false, fmt.Errorf("reading principal provider: %w", err)
	}
	return n > 0, nil
}

// IsWorkloadKeyID reports whether keyID was minted by a trust policy.
func (s *Service) IsWorkloadKeyID(ctx context.Context, keyID string) (bool, error) {
	var n int
	if err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM api_keys WHERE id = ? AND workload_policy_id IS NOT NULL`, keyID).Scan(&n); err != nil {
		return false, fmt.Errorf("reading api key origin: %w", err)
	}
	return n > 0, nil
}
