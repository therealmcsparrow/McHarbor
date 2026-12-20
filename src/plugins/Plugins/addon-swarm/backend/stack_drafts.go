// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package main

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/therealmcsparrow/mcharbor/core/plugin"
)

// A stack draft is a Swarm stack recorded but not deployed: the host's stack importer hands one
// over through the stack-import capability, and the operator deploys it later from the Stacks
// page. Swarm has no "stored, not deployed" notion of its own (a stack exists only as the
// services `docker stack deploy` created), so this table is that notion and nothing more: the
// compose file as read, its env text encrypted with the host's key, and where it came from.

// draftsTable is the one table this plugin owns.
const draftsTable = "plugin_addon_swarm_stack_drafts"

// maxDraftBytes bounds a draft's compose file and its env text, each.
const maxDraftBytes = 1 << 20

// maxDrafts bounds one environment's list.
const maxDrafts = 1000

// reDraftName is the stack name a draft may carry: the host importer's grammar, which is also a
// valid `docker stack deploy` namespace.
var reDraftName = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]{0,62}$`)

// Errors a draft call is refused with.
var (
	ErrDraftNotFound = errors.New("stack draft not found")
	ErrDraftExists   = errors.New("a stack draft of that name already exists on this environment")
	ErrDraftInvalid  = errors.New("stack draft is not valid")
	ErrDraftStore    = errors.New("stack drafts are not available: the plugin has no database")
)

// StackDraft is one recorded stack as the Stacks page lists it. The env values never leave the
// plugin; EnvKeys names the variables the deploy will substitute.
type StackDraft struct {
	ID            string   `json:"id"`
	EnvironmentID string   `json:"environmentId"`
	Name          string   `json:"name"`
	Origin        string   `json:"origin"`
	EnvKeys       []string `json:"envKeys"`
	CreatedBy     string   `json:"createdBy"`
	CreatedAt     string   `json:"createdAt"`
}

// storedDraft is a draft with its compose file and decrypted env text.
type storedDraft struct {
	StackDraft
	Compose string
	Env     string
}

// draftStore owns draftsTable.
type draftStore struct {
	db  plugin.DBHandle
	enc plugin.EncryptionHandle
}

// draftsSchema is migrations/0001_stack_drafts.sql, applied again on Init because the host runs a
// plugin migration only on install, and an update into this version must find the table.
const draftsSchema = `CREATE TABLE IF NOT EXISTS ` + draftsTable + ` (
    id             TEXT PRIMARY KEY,
    environment_id TEXT NOT NULL,
    name           TEXT NOT NULL,
    compose        TEXT NOT NULL,
    env_enc        TEXT NOT NULL DEFAULT '',
    origin         TEXT NOT NULL DEFAULT '',
    created_by     TEXT NOT NULL DEFAULT '',
    created_at     TEXT NOT NULL,
    UNIQUE (environment_id, name)
)`

// ensureSchema creates the drafts table when it is missing.
func (s *draftStore) ensureSchema(ctx context.Context) error {
	if _, err := s.db.Exec(ctx, draftsSchema); err != nil {
		return fmt.Errorf("creating %s: %w", draftsTable, err)
	}
	return nil
}

func newDraftID() (string, error) {
	b := make([]byte, 12)
	if _, err := rand.Read(b); err != nil {
		return "", fmt.Errorf("generating a draft id: %w", err)
	}
	return hex.EncodeToString(b), nil
}

// validateDraft refuses a draft the deploy could never take: a bad name, an empty or oversized
// file, or one that is not YAML at all. Compose-only features are left for the deploy to name.
func validateDraft(name, compose, env string) error {
	switch {
	case !reDraftName.MatchString(name):
		return fmt.Errorf("%w: name %q", ErrDraftInvalid, name)
	case strings.TrimSpace(compose) == "":
		return fmt.Errorf("%w: empty compose file", ErrDraftInvalid)
	case len(compose) > maxDraftBytes || len(env) > maxDraftBytes:
		return fmt.Errorf("%w: larger than %d bytes", ErrDraftInvalid, maxDraftBytes)
	}
	if _, _, err := parseCompose(compose); err != nil {
		return fmt.Errorf("%w: %w", ErrDraftInvalid, err)
	}
	return nil
}

// create records a draft; a draft of the same name on the environment is refused, not replaced.
func (s *draftStore) create(ctx context.Context, envID, name, compose, env, origin, userID string) (StackDraft, error) {
	if s == nil || s.db == nil || s.enc == nil {
		return StackDraft{}, ErrDraftStore
	}
	if err := validateDraft(name, compose, env); err != nil {
		return StackDraft{}, err
	}
	sealed := ""
	if env != "" {
		var err error
		if sealed, err = s.enc.EncryptString(env); err != nil {
			return StackDraft{}, fmt.Errorf("encrypting the draft env: %w", err)
		}
	}
	id, err := newDraftID()
	if err != nil {
		return StackDraft{}, err
	}
	now := time.Now().UTC().Format(time.RFC3339)
	n, err := s.db.Exec(ctx, `INSERT INTO `+draftsTable+` (id, environment_id, name, compose, env_enc, origin, created_by, created_at)
		SELECT ?, ?, ?, ?, ?, ?, ?, ? WHERE NOT EXISTS (SELECT 1 FROM `+draftsTable+` WHERE environment_id = ? AND name = ?)`,
		id, envID, name, compose, sealed, origin, userID, now, envID, name)
	if err != nil {
		return StackDraft{}, fmt.Errorf("recording the stack draft: %w", err)
	}
	if n == 0 {
		return StackDraft{}, ErrDraftExists
	}
	return StackDraft{ID: id, EnvironmentID: envID, Name: name, Origin: origin, EnvKeys: envKeys(env), CreatedBy: userID, CreatedAt: now}, nil
}

// list returns an environment's drafts, oldest first.
func (s *draftStore) list(ctx context.Context, envID string) ([]StackDraft, error) {
	if s == nil || s.db == nil || s.enc == nil {
		return nil, ErrDraftStore
	}
	rows, err := s.db.Query(ctx, `SELECT id, name, env_enc, origin, created_by, created_at FROM `+draftsTable+`
		WHERE environment_id = ? ORDER BY created_at, name LIMIT 1000`, envID)
	if err != nil {
		return nil, fmt.Errorf("listing stack drafts: %w", err)
	}
	defer func() { _ = rows.Close() }()
	out := []StackDraft{}
	for rows.Next() {
		d := StackDraft{EnvironmentID: envID}
		var sealed string
		if err := rows.Scan(&d.ID, &d.Name, &sealed, &d.Origin, &d.CreatedBy, &d.CreatedAt); err != nil {
			return nil, fmt.Errorf("reading a stack draft: %w", err)
		}
		env, err := s.open(sealed)
		if err != nil {
			return nil, err
		}
		d.EnvKeys = envKeys(env)
		out = append(out, d)
		if len(out) == maxDrafts {
			break
		}
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("listing stack drafts: %w", err)
	}
	return out, nil
}

// get returns one draft of an environment with its file and env text.
func (s *draftStore) get(ctx context.Context, envID, id string) (storedDraft, error) {
	if s == nil || s.db == nil || s.enc == nil {
		return storedDraft{}, ErrDraftStore
	}
	rows, err := s.db.Query(ctx, `SELECT id, name, compose, env_enc, origin, created_by, created_at FROM `+draftsTable+`
		WHERE environment_id = ? AND id = ? LIMIT 1`, envID, id)
	if err != nil {
		return storedDraft{}, fmt.Errorf("reading the stack draft: %w", err)
	}
	defer func() { _ = rows.Close() }()
	if !rows.Next() {
		if err := rows.Err(); err != nil {
			return storedDraft{}, fmt.Errorf("reading the stack draft: %w", err)
		}
		return storedDraft{}, ErrDraftNotFound
	}
	d := storedDraft{StackDraft: StackDraft{EnvironmentID: envID}}
	var sealed string
	if err := rows.Scan(&d.ID, &d.Name, &d.Compose, &sealed, &d.Origin, &d.CreatedBy, &d.CreatedAt); err != nil {
		return storedDraft{}, fmt.Errorf("reading the stack draft: %w", err)
	}
	if d.Env, err = s.open(sealed); err != nil {
		return storedDraft{}, err
	}
	d.EnvKeys = envKeys(d.Env)
	return d, nil
}

// remove deletes one draft of an environment.
func (s *draftStore) remove(ctx context.Context, envID, id string) error {
	if s == nil || s.db == nil {
		return ErrDraftStore
	}
	n, err := s.db.Exec(ctx, `DELETE FROM `+draftsTable+` WHERE environment_id = ? AND id = ?`, envID, id)
	if err != nil {
		return fmt.Errorf("removing the stack draft: %w", err)
	}
	if n == 0 {
		return ErrDraftNotFound
	}
	return nil
}

func (s *draftStore) open(sealed string) (string, error) {
	if sealed == "" {
		return "", nil
	}
	plain, err := s.enc.DecryptString(sealed)
	if err != nil {
		return "", fmt.Errorf("decrypting the draft env: %w", err)
	}
	return plain, nil
}

// parseEnvText reads KEY=VALUE lines the way the host's .env import does: blank lines and
// comments skipped, an `export ` prefix allowed, one pair of matching quotes stripped.
func parseEnvText(text string) map[string]string {
	out := map[string]string{}
	for _, line := range strings.Split(text, "\n") {
		line = strings.TrimSpace(strings.TrimSuffix(line, "\r"))
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		k, v, ok := strings.Cut(strings.TrimPrefix(line, "export "), "=")
		k = strings.TrimSpace(k)
		if !ok || k == "" {
			continue
		}
		v = strings.TrimSpace(v)
		if len(v) >= 2 && (v[0] == '"' || v[0] == '\'') && v[len(v)-1] == v[0] {
			v = v[1 : len(v)-1]
		}
		out[k] = strings.ReplaceAll(v, `\n`, "\n")
	}
	return out
}

// envKeys lists the variable names of env text, sorted.
func envKeys(text string) []string {
	m := parseEnvText(text)
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

// reVarName is a variable name Compose substitutes.
var reVarName = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*`)

// interpolate substitutes the env into a compose file as `docker stack deploy` does with the
// shell's environment: $$ is a literal $, ${VAR}, $VAR, ${VAR:-default} (unset or empty) and
// ${VAR-default} (unset) are replaced, and an unset variable without a default becomes empty.
// The plugin's compose converter has no interpolation of its own, so a draft deploys through this.
func interpolate(src string, env map[string]string) (string, error) {
	var b strings.Builder
	for i := 0; i < len(src); i++ {
		c := src[i]
		if c != '$' || i+1 >= len(src) {
			b.WriteByte(c)
			continue
		}
		switch src[i+1] {
		case '$':
			b.WriteByte('$')
			i++
		case '{':
			end := strings.IndexByte(src[i+2:], '}')
			if end < 0 {
				return "", fmt.Errorf("unclosed ${ at byte %d", i)
			}
			b.WriteString(substitute(src[i+2:i+2+end], env))
			i += 2 + end
		default:
			name := reVarName.FindString(src[i+1:])
			if name == "" {
				b.WriteByte(c)
				continue
			}
			b.WriteString(env[name])
			i += len(name)
		}
	}
	return b.String(), nil
}

// substitute resolves the inside of one ${...}.
func substitute(expr string, env map[string]string) string {
	name := reVarName.FindString(expr)
	rest := expr[len(name):]
	v, set := env[name]
	switch {
	case strings.HasPrefix(rest, ":-"):
		if !set || v == "" {
			return rest[2:]
		}
	case strings.HasPrefix(rest, "-"):
		if !set {
			return rest[1:]
		}
	}
	return v
}
