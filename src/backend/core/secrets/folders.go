// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package secrets

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/rs/xid"

	coredb "github.com/therealmcsparrow/mcharbor/core/db"
	"github.com/therealmcsparrow/mcharbor/core/rbac"
)

// Folder limits. A folder is the `/`-separated path in a secret's group_name; the column's 64
// characters bound the whole path, and four levels keep the sidebar tree readable.
const (
	folderMaxDepth   = 4
	folderSegmentMax = 32
	// maxFolderGrants bounds one folder's grant list; a longer one is a role design problem.
	maxFolderGrants = 200
)

// folderSegmentRe is one path segment: starts with a letter or digit, then letters, digits,
// spaces, dot, dash and underscore. No slash (the separator) and no LIKE wildcard surprises.
var folderSegmentRe = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9 ._-]*$`)

// Folder errors the handler maps onto i18n codes.
var (
	ErrFolderInvalid  = errors.New("invalid folder path")
	ErrFolderNotEmpty = errors.New("folder is not empty")
	ErrFolderExists   = errors.New("folder already exists")
	ErrFolderNotFound = errors.New("folder not found")
	ErrGrantInvalid   = errors.New("invalid folder grant")
)

// NormalizeFolderPath trims each segment and the slashes around the path; "" means no folder.
func NormalizeFolderPath(path string) string {
	parts := strings.Split(strings.Trim(strings.TrimSpace(path), "/"), "/")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		out = append(out, strings.TrimSpace(p))
	}
	return strings.Join(out, "/")
}

// ValidateFolderPath checks a normalized path: at most four segments, each well-formed, 64
// characters in all. The empty path (no folder) is valid.
func ValidateFolderPath(path string) error {
	if path == "" {
		return nil
	}
	if len(path) > groupMaxLength {
		return fmt.Errorf("%w: longer than %d characters", ErrFolderInvalid, groupMaxLength)
	}
	segments := strings.Split(path, "/")
	if len(segments) > folderMaxDepth {
		return fmt.Errorf("%w: deeper than %d levels", ErrFolderInvalid, folderMaxDepth)
	}
	for _, seg := range segments {
		if len(seg) > folderSegmentMax || !folderSegmentRe.MatchString(seg) {
			return fmt.Errorf("%w: segment %q", ErrFolderInvalid, seg)
		}
	}
	return nil
}

// FolderAncestors returns every folder on a path, outermost first, the path itself last:
// "a/b/c" gives "a", "a/b", "a/b/c".
func FolderAncestors(path string) []string {
	if path == "" {
		return nil
	}
	segments := strings.Split(path, "/")
	out := make([]string, 0, len(segments))
	for i := range segments {
		out = append(out, strings.Join(segments[:i+1], "/"))
	}
	return out
}

// folderParent is the folder a path sits in, "" at the root.
func folderParent(path string) string {
	if i := strings.LastIndex(path, "/"); i >= 0 {
		return path[:i]
	}
	return ""
}

// inFolder reports whether group is folder itself or anywhere under it, case-insensitively.
func inFolder(group, folder string) bool {
	g, f := folderKey(group), folderKey(folder)
	return g == f || strings.HasPrefix(g, f+"/")
}

// rebase moves path from under folder from to under folder to, keeping the rest of the path as
// it was written. ok is false when path is not in from.
func rebase(path, from, to string) (string, bool) {
	if len(path) < len(from) || !strings.EqualFold(path[:len(from)], from) {
		return "", false
	}
	rest := path[len(from):]
	if rest != "" && !strings.HasPrefix(rest, "/") {
		return "", false
	}
	return to + rest, true
}

// Folder is one node of the vault's folder tree, as the caller may see it.
type Folder struct {
	Path string `json:"path"`
	// Explicit is true for a folder created as an object (it can exist empty and carry grants).
	Explicit bool `json:"explicit"`
	// HasGrants marks a folder whose own grants restrict it beyond RBAC.
	HasGrants bool `json:"hasGrants"`
	// Restricted marks a folder that this folder or an ancestor restricts.
	Restricted bool `json:"restricted"`
	// SecretCount counts the non-system secrets directly in this folder, in the caller's view.
	SecretCount int `json:"secretCount"`
	// CanManage says whether the caller's folder grants allow manage here (RBAC is the route's).
	CanManage bool `json:"canManage"`
}

// FolderGrant is one grant as the API carries it.
type FolderGrant struct {
	PrincipalType string `json:"principalType"`
	PrincipalID   string `json:"principalId"`
	Action        string `json:"action"`
	// PrincipalName is filled on reads, for display.
	PrincipalName string `json:"principalName,omitempty"`
}

// FolderGrantsRequest is the body of PUT /api/secrets/folders/grants: the folder's whole grant set.
type FolderGrantsRequest struct {
	Path   string        `json:"path"`
	Grants []FolderGrant `json:"grants"`
}

// FolderRequest is the body of POST /api/secrets/folders.
type FolderRequest struct {
	Path string `json:"path"`
}

// FolderRenameRequest is the body of POST /api/secrets/folders/rename.
type FolderRenameRequest struct {
	From string `json:"from"`
	To   string `json:"to"`
}

// folderSecret is the slice of a secret the folder operations need.
type folderSecret struct {
	id, group, env, scope string
	system                bool
}

// secretsUnder lists every secret in folder or below it, system ones included.
func (s *Service) secretsUnder(ctx context.Context, q querier, folder string) ([]folderSecret, error) {
	clause, args := folderMatch("group_name", folder) // SQL identifier: the column is a constant
	rows, err := q.QueryContext(ctx,
		"SELECT id, group_name, COALESCE(environment_id, ''), scope, system FROM secrets WHERE "+clause, args...) // No LIMIT: a folder move or delete must see every secret in it
	if err != nil {
		return nil, fmt.Errorf("listing secrets in folder: %w", err)
	}
	defer closeRows(rows)
	var out []folderSecret
	for rows.Next() {
		var fs folderSecret
		var system int
		if err := rows.Scan(&fs.id, &fs.group, &fs.env, &fs.scope, &system); err != nil {
			return nil, fmt.Errorf("scanning secret in folder: %w", err)
		}
		fs.system = system == 1
		out = append(out, fs)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterating secrets in folder: %w", err)
	}
	return out, nil
}

// explicitFolders lists the folder objects, optionally only folder and below it.
func (s *Service) explicitFolders(ctx context.Context, q querier, under string) ([]string, error) {
	query := "SELECT path FROM secret_folders"
	var args []any
	if under != "" {
		clause, a := folderMatch("path_key", under) // SQL identifier: the column is a constant
		query += " WHERE " + clause
		args = a
	}
	rows, err := q.QueryContext(ctx, query+" ORDER BY path LIMIT 1000", args...)
	if err != nil {
		return nil, fmt.Errorf("listing folders: %w", err)
	}
	defer closeRows(rows)
	var out []string
	for rows.Next() {
		var p string
		if err := rows.Scan(&p); err != nil {
			return nil, fmt.Errorf("scanning folder: %w", err)
		}
		out = append(out, p)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterating folders: %w", err)
	}
	return out, nil
}

// ListFolders returns the folder tree as userID sees it at envID: folder objects plus every
// folder a secret sits in (and its ancestors), minus the folders the caller may not view.
func (s *Service) ListFolders(ctx context.Context, userID, envID string) ([]Folder, error) {
	gate, err := s.folderGate(ctx, userID)
	if err != nil {
		return nil, err
	}
	explicit, err := s.explicitFolders(ctx, s.db, "")
	if err != nil {
		return nil, err
	}
	// Nodes are keyed case-folded (one folder, one node) and keep the first casing seen. Each
	// remembers how many secrets it holds per environment, because a role can be granted in one
	// environment and not another: a folder shows when some environment lets the caller view it,
	// and counts only the secrets in environments that do.
	type node struct {
		folder Folder
		counts map[string]int
	}
	nodes := map[string]*node{}
	add := func(path string) *node {
		var leaf *node
		for _, p := range FolderAncestors(path) {
			key := folderKey(p)
			if nodes[key] == nil {
				nodes[key] = &node{folder: Folder{Path: p}, counts: map[string]int{}}
			}
			leaf = nodes[key]
		}
		return leaf
	}
	for _, p := range explicit {
		add(p).folder.Explicit = true
	}

	where := "system = 0 AND group_name IS NOT NULL AND group_name <> ''"
	var args []any
	if envID != "" {
		where += " AND (environment_id = ? OR environment_id IS NULL)"
		args = append(args, envID)
	}
	rows, err := s.db.QueryContext(ctx,
		"SELECT group_name, COALESCE(environment_id, ''), COUNT(*) FROM secrets WHERE "+where+
			" GROUP BY group_name, COALESCE(environment_id, '') ORDER BY group_name LIMIT 1000", args...)
	if err != nil {
		return nil, fmt.Errorf("listing secret folders: %w", err)
	}
	for rows.Next() {
		var group, env string
		var count int
		if err := rows.Scan(&group, &env, &count); err != nil {
			closeRows(rows)
			return nil, fmt.Errorf("scanning secret folder: %w", err)
		}
		add(group).counts[env] += count
	}
	err = rows.Err()
	closeRows(rows)
	if err != nil {
		return nil, fmt.Errorf("iterating secret folders: %w", err)
	}

	out := make([]Folder, 0, len(nodes))
	// bounded by the folders listed above (at most a few thousand)
	for key, n := range nodes {
		envs := map[string]bool{envID: true}
		for other, o := range nodes {
			if inFolder(other, key) {
				for env := range o.counts {
					envs[env] = true
				}
			}
		}
		visible := false
		for env := range envs {
			ok, err := gate.allows(ctx, env, key, ActionView)
			if err != nil {
				return nil, err
			}
			if !ok {
				continue
			}
			visible = true
			n.folder.SecretCount += n.counts[env]
			if !n.folder.CanManage {
				if n.folder.CanManage, err = gate.allows(ctx, env, key, ActionManage); err != nil {
					return nil, err
				}
			}
		}
		if !visible {
			continue
		}
		_, n.folder.HasGrants = gate.grants[key]
		n.folder.Restricted = gate.restricts(key)
		out = append(out, n.folder)
	}
	sort.Slice(out, func(i, j int) bool { return folderKey(out[i].Path) < folderKey(out[j].Path) })
	return out, nil
}

// requireFolderManage refuses unless userID's folder grants allow manage on folder at env. The
// route gate has settled secrets.manage; this is the folder half only.
func (s *Service) requireFolderManage(ctx context.Context, gate *accessGate, env, folder string) error {
	ok, err := gate.allows(ctx, env, folder, ActionManage)
	if err != nil {
		return err
	}
	if !ok {
		return fmt.Errorf("%w: manage on folder %q", ErrAccessDenied, folder)
	}
	return nil
}

// CreateFolder makes an (empty) folder object at path. Creating inside a restricted folder needs
// manage there.
func (s *Service) CreateFolder(ctx context.Context, userID, envID, path string) error {
	path = NormalizeFolderPath(path)
	if path == "" {
		return ErrFolderInvalid
	}
	if err := ValidateFolderPath(path); err != nil {
		return err
	}
	gate, err := s.folderGate(ctx, userID)
	if err != nil {
		return err
	}
	if err := s.requireFolderManage(ctx, gate, envID, path); err != nil {
		return err
	}
	_, err = insertFolder(ctx, s.db, userID, path)
	return err
}

// insertFolder adds the folder object at path. The UNIQUE path_key (the case-folded path) makes
// the database refuse a second folder in any casing, even from two requests racing each other.
func insertFolder(ctx context.Context, q execer, userID, path string) (string, error) {
	id := xid.New().String()
	now := time.Now().UTC().Format(time.RFC3339)
	if _, err := q.ExecContext(ctx,
		"INSERT INTO secret_folders (id, path, path_key, created_by, created_at, updated_at) VALUES (?, ?, ?, ?, ?, ?)",
		id, path, folderKey(path), userID, now, now); err != nil {
		if isUniqueViolation(err) {
			return "", ErrFolderExists
		}
		return "", fmt.Errorf("creating folder: %w", err)
	}
	return id, nil
}

// ensureFolder returns the id of the folder object at path, in any casing, creating it when
// missing.
func (s *Service) ensureFolder(ctx context.Context, q querier, userID, path string) (string, error) {
	var id string
	err := q.QueryRowContext(ctx, "SELECT id FROM secret_folders WHERE path_key = ?", folderKey(path)).Scan(&id)
	if err == nil {
		return id, nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return "", fmt.Errorf("reading folder: %w", err)
	}
	return insertFolder(ctx, q, userID, path)
}

// DeleteFolder removes a folder object and its grants. Only an empty folder goes: no secret in it
// or below it, and no folder object below it.
func (s *Service) DeleteFolder(ctx context.Context, userID, envID, path string) error {
	path = NormalizeFolderPath(path)
	if path == "" {
		return ErrFolderInvalid
	}
	gate, err := s.folderGate(ctx, userID)
	if err != nil {
		return err
	}
	if err := s.requireFolderManage(ctx, gate, envID, path); err != nil {
		return err
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("beginning folder delete: %w", err)
	}
	defer coredb.RollbackTx(tx)
	// Deleting a folder drops its grants, which can widen what its parent's subtree allows: it
	// serializes with moves and grant changes like they do with each other.
	if err := lockFolderAccess(ctx, tx); err != nil {
		return err
	}
	inside, err := s.secretsUnder(ctx, tx, path)
	if err != nil {
		return err
	}
	folders, err := s.explicitFolders(ctx, tx, path)
	if err != nil {
		return err
	}
	if len(inside) > 0 || len(folders) > 1 || (len(folders) == 1 && !strings.EqualFold(folders[0], path)) {
		return ErrFolderNotEmpty
	}
	result, err := tx.ExecContext(ctx, "DELETE FROM secret_folders WHERE path_key = ?", folderKey(path))
	if err != nil {
		return fmt.Errorf("deleting folder: %w", err)
	}
	if coredb.RowsAffected(result) == 0 {
		return ErrFolderNotFound
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("committing folder delete: %w", err)
	}
	return nil
}

// RenameResult reports what a folder rename moved.
type RenameResult struct {
	Secrets int `json:"secrets"`
	Folders int `json:"folders"`
	// Widened lists who gained access through a rename a secrets.manage_global holder made; the
	// handler audits it at warning. Empty for a rename that changed nobody's access.
	Widened []string `json:"widened,omitempty"`
}

// afterRenameChecks is a test seam between the first pass of checks and the transaction, where a
// concurrent writer lands.
var afterRenameChecks func()

// afterGateRead is a test seam run once a folder gate has read the grants, where a concurrent grant
// change lands; a check that reads them inside its transaction must not act on the stale copy.
var afterGateRead func()

// RenameFolder moves folder from (with everything under it, and its grants) to the path to. It is
// all or nothing: the mover needs manage on the folder and on the folder it moves into, every
// secret inside needs secrets.manage at its own scope (manage_global for a global or application
// one) and may not end up with wider access for the mover once the grants have travelled
// (authorizeRenamed), every folder object below is held to the same, and a system secret inside
// refuses the rename.
//
// The checks run twice: once before the transaction, so a refusal costs no write lock, and again
// on the rows the transaction itself selects, so a secret filed in the folder meanwhile is both
// checked and moved with the rest.
func (s *Service) RenameFolder(ctx context.Context, userID, envID, from, to string) (*RenameResult, error) {
	from, to = NormalizeFolderPath(from), NormalizeFolderPath(to)
	if from == "" || to == "" || folderKey(from) == folderKey(to) || inFolder(to, from) {
		return nil, ErrFolderInvalid
	}
	if err := ValidateFolderPath(to); err != nil {
		return nil, err
	}
	if userID == "" {
		return nil, fmt.Errorf("%w: no caller", ErrAccessDenied)
	}
	if _, _, _, err := s.planRename(ctx, s.db, userID, envID, from, to); err != nil {
		return nil, err
	}
	if afterRenameChecks != nil {
		afterRenameChecks()
	}
	var moved *RenameResult
	err := coredb.RetryOnBusy(ctx, 5, func() error {
		var err error
		moved, err = s.renameOnce(ctx, userID, envID, from, to)
		return err
	})
	if err != nil {
		return nil, err
	}
	return moved, nil
}

// planRename reads the subtree on q and checks every row of it, returning what would move.
// The last result lists who would gain access (see renameWidening); it is empty for a rename that
// changes nobody's access, and non-empty only when the mover holds secrets.manage_global.
func (s *Service) planRename(ctx context.Context, q querier, userID, envID, from, to string) ([]folderSecret, []string, []string, error) {
	gate, err := s.folderGateOn(ctx, q, userID)
	if err != nil {
		return nil, nil, nil, err
	}
	inside, err := s.secretsUnder(ctx, q, from)
	if err != nil {
		return nil, nil, nil, err
	}
	folders, err := s.explicitFolders(ctx, q, from)
	if err != nil {
		return nil, nil, nil, err
	}
	if len(inside) == 0 && len(folders) == 0 {
		return nil, nil, nil, ErrFolderNotFound
	}
	taken, err := s.secretsUnder(ctx, q, to)
	if err != nil {
		return nil, nil, nil, err
	}
	takenFolders, err := s.explicitFolders(ctx, q, to)
	if err != nil {
		return nil, nil, nil, err
	}
	if len(taken) > 0 || len(takenFolders) > 0 {
		return nil, nil, nil, ErrFolderExists
	}
	if err := s.requireFolderManage(ctx, gate, envID, from); err != nil {
		return nil, nil, nil, err
	}
	if parent := folderParent(to); parent != "" {
		if err := s.requireFolderManage(ctx, gate, envID, parent); err != nil {
			return nil, nil, nil, err
		}
	}
	// The renamed folder's grants travel with it, but the grants of the folders above it do not: the
	// folders above the new path apply instead. When that could give anyone, the mover included, an
	// action they lack today, the rename is a change of access and needs secrets.manage_global.
	after, err := gate.renamed(from, to)
	if err != nil {
		return nil, nil, nil, err
	}
	widened := gate.renameWidening(from, to)
	moverWidens := false
	for _, p := range folders {
		dst, ok := rebase(p, from, to)
		if !ok {
			return nil, nil, nil, ErrFolderInvalid
		}
		w, err := gate.authorizeRenamed(ctx, after, envID, p, dst)
		if err != nil {
			return nil, nil, nil, err
		}
		moverWidens = moverWidens || w
	}
	for _, sec := range inside {
		// Edit and bulk refuse a host-managed secret; a rename may not move one either.
		if sec.system {
			return nil, nil, nil, fmt.Errorf("%w: secret %s in folder %q", ErrSystemImmutable, sec.id, sec.group)
		}
		dst, ok := rebase(sec.group, from, to)
		if !ok {
			return nil, nil, nil, ErrFolderInvalid
		}
		if err := ValidateFolderPath(dst); err != nil {
			return nil, nil, nil, err
		}
		row := &Secret{ID: sec.id, Scope: sec.scope, EnvironmentID: emptyToNil(&sec.env), Group: &sec.group}
		if err := s.requireRole(ctx, AccessRequest{UserID: userID, Secret: row, Action: ActionManage}); err != nil {
			return nil, nil, nil, err
		}
		w, err := gate.authorizeRenamed(ctx, after, sec.env, sec.group, dst)
		if err != nil {
			return nil, nil, nil, err
		}
		moverWidens = moverWidens || w
	}
	if moverWidens && len(widened) == 0 {
		widened = []string{"user:" + userID + " (the mover)"}
	}
	if len(widened) > 0 && userID != systemUserID {
		if err := s.requirePermission(ctx, userID, "", rbac.PermSecretsManageGlobal); err != nil {
			return nil, nil, nil, fmt.Errorf("%w (%s): %w", ErrMoveWidensAccess, strings.Join(widened, "; "), err)
		}
	}
	return inside, folders, widened, nil
}

// ErrMoveWidensAccess refuses a folder rename or a secret move that would give someone an action on
// a secret they lack today, for a mover without secrets.manage_global (the authority that edits
// grants).
var ErrMoveWidensAccess = fmt.Errorf("%w: the move would widen access to the secrets it moves", ErrAccessDenied)

// renameWidening lists who could gain an action on the renamed folder's contents. The grants of
// from and below travel; the grant-carrying folders above from are replaced by those above to.
func (g *accessGate) renameWidening(from, to string) []string {
	return widening(g.grantChain(folderParent(folderKey(from))), g.grantChain(folderParent(folderKey(to))), g.grants[folderKey(from)])
}

// secretMoveWidening lists who could gain an action on one secret moved from folder src to dst: a
// secret carries no grants of its own, so the whole chain of src is replaced by that of dst.
func (g *accessGate) secretMoveWidening(src, dst string) []string {
	if folderKey(src) == folderKey(dst) {
		return nil
	}
	return widening(g.grantChain(folderKey(src)), g.grantChain(folderKey(dst)), nil)
}

// widening lists who could gain an action when the grant chain before is replaced by afterChain
// (own travels unchanged), as "<type>:<id> <actions>" ("anyone" for a holder of the role
// permissions alone). Nothing widens when every level left behind is matched by one in afterChain
// granting no more (a subset of its grants), so passing the new chain implies passing the old one.
// Otherwise the per-principal gains are listed, or, when no single principal stands out, the
// folders whose access stops applying.
func widening(before, afterChain []grantLevel, own []folderGrant) []string {
	var dropped []string
	for _, left := range before {
		if !slices.ContainsFunc(afterChain, func(stay grantLevel) bool { return grantSubset(stay.grants, left.grants) }) {
			dropped = append(dropped, left.path)
		}
	}
	if len(dropped) == 0 {
		return nil
	}
	var out []string
	for _, p := range chainPrincipals(before, afterChain, own) {
		var gained []string
		for _, a := range Actions() {
			if chainAllows(afterChain, own, p, a) && !chainAllows(before, own, p, a) {
				gained = append(gained, string(a))
			}
		}
		if len(gained) > 0 {
			out = append(out, p.label()+" "+strings.Join(gained, ","))
		}
	}
	if len(out) == 0 {
		out = []string{"access of " + strings.Join(dropped, ", ") + " no longer applies"}
	}
	return out
}

// grantLevel is one grant-carrying folder on a path and its grants.
type grantLevel struct {
	path   string
	grants []folderGrant
}

// grantChain is every grant-carrying folder from the root down to folder (a folder key).
func (g *accessGate) grantChain(folder string) []grantLevel {
	var chain []grantLevel
	for _, path := range FolderAncestors(folder) {
		if grants, ok := g.grants[path]; ok {
			chain = append(chain, grantLevel{path: path, grants: grants})
		}
	}
	return chain
}

// grantSubset reports whether every grant in sub is also in super.
func grantSubset(sub, super []folderGrant) bool {
	for _, gr := range sub {
		if !slices.Contains(super, gr) {
			return false
		}
	}
	return true
}

// grantee is one principal a widening is reported for; kind "*" stands for anyone.
type grantee struct{ kind, id string }

func (p grantee) label() string {
	if p.kind == "*" {
		return "anyone"
	}
	return p.kind + ":" + p.id
}

// chainPrincipals lists every principal named by the chains, plus anyone, in a stable order.
func chainPrincipals(before, after []grantLevel, own []folderGrant) []grantee {
	seen := map[grantee]bool{}
	out := []grantee{{kind: "*"}}
	add := func(grants []folderGrant) {
		for _, gr := range grants {
			p := grantee{kind: gr.principalType, id: gr.principalID}
			if !seen[p] {
				seen[p] = true
				out = append(out, p)
			}
		}
	}
	for _, lvl := range append(slices.Clone(before), after...) {
		add(lvl.grants)
	}
	add(own)
	slices.SortStableFunc(out[1:], func(a, b grantee) int { return strings.Compare(a.label(), b.label()) })
	return out
}

// chainAllows reports whether principal p alone passes every level of chain and the travelling
// folder's own grants for action, with view implied by any grant, the rule allows applies.
func chainAllows(chain []grantLevel, own []folderGrant, p grantee, action Action) bool {
	levels := make([][]folderGrant, 0, len(chain)+1)
	for _, lvl := range chain {
		levels = append(levels, lvl.grants)
	}
	if own != nil {
		levels = append(levels, own)
	}
	for _, grants := range levels {
		if p.kind == "*" {
			return false
		}
		if !slices.ContainsFunc(grants, func(gr folderGrant) bool {
			return gr.principalType == p.kind && gr.principalID == p.id && (gr.action == action || action == ActionView)
		}) {
			return false
		}
	}
	return true
}

// renamed is the gate as it will read once folder from is renamed to: the grants of from and of
// every folder object under it are keyed by their new paths. A grant already stored at a new path
// fails closed, since merging two grant lists could widen one with the other.
func (g *accessGate) renamed(from, to string) (*accessGate, error) {
	fromKey, toKey := folderKey(from), folderKey(to)
	grants := make(map[string][]folderGrant, len(g.grants))
	for key, list := range g.grants {
		if moved, ok := rebase(key, fromKey, toKey); ok {
			key = moved
		}
		if _, dup := grants[key]; dup {
			return nil, fmt.Errorf("%w: folder %q already carries grants", ErrFolderExists, key)
		}
		grants[key] = list
	}
	return &accessGate{s: g.s, userID: g.userID, grants: grants, roles: g.roles}, nil
}

// authorizeRenamed reports whether carrying one row from src to dst inside a folder rename would let
// the mover take an action on it (dst under after) they may not take now (src under g), with the
// mover's own roles. Together with renameWidening, which covers every other grantee, it decides
// whether the rename needs secrets.manage_global.
func (g *accessGate) authorizeRenamed(ctx context.Context, after *accessGate, env, src, dst string) (bool, error) {
	if g.userID == systemUserID {
		return false, nil
	}
	for _, action := range Actions() {
		now, err := after.allows(ctx, env, dst, action)
		if err != nil {
			return false, err
		}
		if !now {
			continue
		}
		was, err := g.allows(ctx, env, src, action)
		if err != nil {
			return false, err
		}
		if !was {
			return true, nil
		}
	}
	return false, nil
}

// renameOnce is one attempt: select the subtree inside the transaction, check it again, move it.
// On SQLite a write committed between these reads and the first UPDATE fails the transaction
// with a busy-snapshot error, and RenameFolder runs the attempt again.
func (s *Service) renameOnce(ctx context.Context, userID, envID, from, to string) (*RenameResult, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, fmt.Errorf("beginning folder rename: %w", err)
	}
	defer coredb.RollbackTx(tx)
	if err := lockFolderAccess(ctx, tx); err != nil {
		return nil, err
	}
	inside, folders, widened, err := s.planRename(ctx, tx, userID, envID, from, to)
	if err != nil {
		return nil, err
	}
	now := time.Now().UTC().Format(time.RFC3339)
	moved := &RenameResult{Widened: widened}
	for _, sec := range inside {
		newGroup, _ := rebase(sec.group, from, to) // checked in planRename
		if _, err := tx.ExecContext(ctx, "UPDATE secrets SET group_name = ?, updated_at = ? WHERE id = ?", newGroup, now, sec.id); err != nil {
			return nil, fmt.Errorf("moving secret to renamed folder: %w", err)
		}
		if err := flagMove(ctx, tx, sec.id, sec.group, newGroup, userID, now); err != nil {
			return nil, err
		}
		moved.Secrets++
	}
	for _, p := range folders {
		newPath, ok := rebase(p, from, to)
		if !ok {
			return nil, ErrFolderInvalid
		}
		if err := ValidateFolderPath(newPath); err != nil {
			return nil, err
		}
		if _, err := tx.ExecContext(ctx, "UPDATE secret_folders SET path = ?, path_key = ?, updated_at = ? WHERE path_key = ?",
			newPath, folderKey(newPath), now, folderKey(p)); err != nil {
			if isUniqueViolation(err) {
				return nil, ErrFolderExists
			}
			return nil, fmt.Errorf("renaming folder object: %w", err)
		}
		moved.Folders++
	}
	if err := tx.Commit(); err != nil {
		return nil, fmt.Errorf("committing folder rename: %w", err)
	}
	return moved, nil
}

// FolderGrants returns the grants a folder object carries, with principal names for display.
func (s *Service) FolderGrants(ctx context.Context, path string) ([]FolderGrant, error) {
	path = NormalizeFolderPath(path)
	if err := ValidateFolderPath(path); err != nil || path == "" {
		return nil, ErrFolderInvalid
	}
	rows, err := s.db.QueryContext(ctx, `
		SELECT g.principal_type, g.principal_id, g.action,
		       COALESCE(CASE WHEN g.principal_type = 'user' THEN u.username ELSE r.name END, '')
		  FROM secret_folder_grants g
		  JOIN secret_folders f ON f.id = g.folder_id
		  LEFT JOIN users u ON g.principal_type = 'user' AND u.id = g.principal_id
		  LEFT JOIN roles r ON g.principal_type = 'role' AND r.id = g.principal_id
		 WHERE f.path_key = ?
		 ORDER BY g.principal_type, g.principal_id, g.action LIMIT 1000`, folderKey(path))
	if err != nil {
		return nil, fmt.Errorf("listing folder grants: %w", err)
	}
	defer closeRows(rows)
	out := []FolderGrant{}
	for rows.Next() {
		var g FolderGrant
		if err := rows.Scan(&g.PrincipalType, &g.PrincipalID, &g.Action, &g.PrincipalName); err != nil {
			return nil, fmt.Errorf("scanning folder grant: %w", err)
		}
		out = append(out, g)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterating folder grants: %w", err)
	}
	return out, nil
}

// normalizeGrants validates and de-duplicates a grant set; every principal must exist.
func (s *Service) normalizeGrants(ctx context.Context, grants []FolderGrant) ([]FolderGrant, error) {
	if len(grants) > maxFolderGrants {
		return nil, fmt.Errorf("%w: more than %d grants", ErrGrantInvalid, maxFolderGrants)
	}
	seen := map[FolderGrant]bool{}
	out := make([]FolderGrant, 0, len(grants))
	for _, g := range grants {
		g = FolderGrant{PrincipalType: strings.TrimSpace(g.PrincipalType), PrincipalID: strings.TrimSpace(g.PrincipalID), Action: strings.TrimSpace(g.Action)}
		if (g.PrincipalType != "user" && g.PrincipalType != "role") || g.PrincipalID == "" || len(g.PrincipalID) > 64 || !ValidAction(g.Action) {
			return nil, fmt.Errorf("%w: %s %q %s", ErrGrantInvalid, g.PrincipalType, g.PrincipalID, g.Action)
		}
		if seen[g] {
			continue
		}
		seen[g] = true
		table := "users"
		if g.PrincipalType == "role" {
			table = "roles"
		}
		var one int
		err := s.db.QueryRowContext(ctx, "SELECT 1 FROM "+table+" WHERE id = ?", g.PrincipalID).Scan(&one) // SQL identifier: table is one of two constants
		if errors.Is(err, sql.ErrNoRows) {
			return nil, fmt.Errorf("%w: no %s %q", ErrGrantInvalid, g.PrincipalType, g.PrincipalID)
		}
		if err != nil {
			return nil, fmt.Errorf("checking grant principal: %w", err)
		}
		out = append(out, g)
	}
	sort.Slice(out, func(i, j int) bool {
		a, b := out[i], out[j]
		return a.PrincipalType+a.PrincipalID+a.Action < b.PrincipalType+b.PrincipalID+b.Action
	})
	return out, nil
}

// SetFolderGrants replaces a folder's grant set, creating the folder object if needed, and returns
// the set before and after for the audit row. An empty set removes the restriction (the folder
// inherits again). Who may call it is the route's decision: secrets.manage_global.
func (s *Service) SetFolderGrants(ctx context.Context, userID, path string, grants []FolderGrant) (before, after []FolderGrant, err error) {
	path = NormalizeFolderPath(path)
	if path == "" {
		return nil, nil, ErrFolderInvalid
	}
	if err := ValidateFolderPath(path); err != nil {
		return nil, nil, err
	}
	after, err = s.normalizeGrants(ctx, grants)
	if err != nil {
		return nil, nil, err
	}
	before, err = s.FolderGrants(ctx, path)
	if err != nil {
		return nil, nil, err
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, nil, fmt.Errorf("beginning grant change: %w", err)
	}
	defer coredb.RollbackTx(tx)
	if err := lockFolderAccess(ctx, tx); err != nil {
		return nil, nil, err
	}
	folderID, err := s.ensureFolder(ctx, tx, userID, path)
	if err != nil {
		return nil, nil, err
	}
	if _, err := tx.ExecContext(ctx, "DELETE FROM secret_folder_grants WHERE folder_id = ?", folderID); err != nil {
		return nil, nil, fmt.Errorf("clearing folder grants: %w", err)
	}
	now := time.Now().UTC().Format(time.RFC3339)
	for _, g := range after {
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO secret_folder_grants (id, folder_id, principal_type, principal_id, action, created_by, created_at, updated_at)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
			xid.New().String(), folderID, g.PrincipalType, g.PrincipalID, g.Action, userID, now, now); err != nil {
			return nil, nil, fmt.Errorf("writing folder grant: %w", err)
		}
	}
	if err := tx.Commit(); err != nil {
		return nil, nil, fmt.Errorf("committing grant change: %w", err)
	}
	return before, after, nil
}

// GrantSummary renders a grant set for an audit row: type:id:action, comma-separated.
func GrantSummary(grants []FolderGrant) string {
	parts := make([]string, 0, len(grants))
	for _, g := range grants {
		parts = append(parts, g.PrincipalType+":"+g.PrincipalID+":"+g.Action)
	}
	if len(parts) == 0 {
		return "none"
	}
	return strings.Join(parts, ",")
}
