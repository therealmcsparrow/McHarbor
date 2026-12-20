// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package secrets

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/therealmcsparrow/mcharbor/core/rbac"
)

// Action is one thing a caller does with a vault secret. A folder grant names one, and Authorize
// asks for one, so the two vocabularies cannot drift apart.
type Action string

// The four actions a folder can grant. Any grant on a folder also lets its holder see the folder's
// secrets: a secret nobody may see cannot sensibly be used, managed or revealed.
const (
	ActionView   Action = "view"
	ActionUse    Action = "use"
	ActionManage Action = "manage"
	ActionReveal Action = "reveal"
)

// Actions lists the grantable actions in display order.
func Actions() []Action { return []Action{ActionView, ActionUse, ActionManage, ActionReveal} }

// ValidAction reports whether a is one of the four grantable actions.
func ValidAction(a string) bool { return slices.Contains(Actions(), Action(a)) }

// ErrAccessDenied refuses an action on a secret, by the role grant or by a folder grant. Handlers
// answer it as not-found where the caller may not even see the secret, so a probe learns nothing.
var ErrAccessDenied = errors.New("secret access denied")

// systemUserID is the internal principal McHarbor's own jobs act as; it is not subject to grants.
const systemUserID = "system"

// AccessRequest is one question Authorize answers: may UserID take Action on Secret?
type AccessRequest struct {
	UserID string
	Secret *Secret
	Action Action
	// RoleChecked says the caller's route gate already settled the role grant for Action at the
	// secret's environment, so only the object-level checks remain (folder grants today, and the
	// per-secret policy section C adds). Everything else leaves it false and gets both halves.
	RoleChecked bool
}

// RoleLister is the optional half of an Authorizer that names the roles a user holds; the RBAC
// service implements it. Without it a folder grant naming a role matches nobody (fail closed).
type RoleLister interface {
	RoleIDs(ctx context.Context, userID, envID string) ([]string, error)
}

// Authorize is the one access check for a vault secret. Access needs the role grant (secrets.view,
// .use, .manage or .reveal at the secret's environment) and, for a secret in a folder, the folder
// grant of every folder on its path that carries grants. A folder grant only narrows: it is never
// consulted unless the role grant already allowed the action. The secret's own policy narrows last.
func (s *Service) Authorize(ctx context.Context, req AccessRequest) error {
	if err := s.authorizeFolders(ctx, req); err != nil {
		return err
	}
	return s.policyAllows(ctx, req)
}

// authorizeFolders is the role grant and the folder grants of Authorize.
func (s *Service) authorizeFolders(ctx context.Context, req AccessRequest) error {
	if req.Secret == nil {
		return ErrNotFound
	}
	if !req.RoleChecked {
		if req.UserID == "" {
			return fmt.Errorf("%w: no caller", ErrAccessDenied)
		}
		if err := s.requireRole(ctx, req); err != nil {
			return err
		}
	}
	// A secret in no folder has no folder grant to meet; the grants table is not even read. The
	// host's own jobs (the system principal) are not subject to folder grants either.
	if groupOf(req.Secret) == "" || req.UserID == systemUserID {
		return nil
	}
	if req.UserID == "" {
		return fmt.Errorf("%w: no caller for a foldered secret", ErrAccessDenied)
	}
	gate, err := s.folderGate(ctx, req.UserID)
	if err != nil {
		return err
	}
	ok, err := gate.allows(ctx, secretEnv(req.Secret), groupOf(req.Secret), req.Action)
	if err != nil {
		return err
	}
	if !ok {
		return fmt.Errorf("%w: %s on %s in folder %q", ErrAccessDenied, req.Action, req.Secret.ID, groupOf(req.Secret))
	}
	return nil
}

// requireRole is the role half of Authorize, asked at the secret's own environment.
func (s *Service) requireRole(ctx context.Context, req AccessRequest) error {
	env := secretEnv(req.Secret)
	switch req.Action {
	case ActionUse:
		if err := s.requireSecretsUse(ctx, req.UserID, env); err != nil {
			return fmt.Errorf("%w: %w", ErrAccessDenied, err)
		}
		return nil
	case ActionManage:
		if err := s.requirePermission(ctx, req.UserID, env, rbac.PermSecretsManage); err != nil {
			return err
		}
		if err := s.requireGlobalAuthority(ctx, req.UserID, env, req.Secret.Scope); err != nil {
			return fmt.Errorf("%w: %w", ErrAccessDenied, err)
		}
		return nil
	case ActionReveal:
		if err := s.requirePermission(ctx, req.UserID, env, rbac.PermSecretsReveal); err == nil {
			return nil
		} else if !errors.Is(err, ErrAccessDenied) {
			return err
		}
		return s.requirePermission(ctx, req.UserID, "", rbac.PermSecretsManageGlobal)
	default:
		return s.requirePermission(ctx, req.UserID, env, rbac.PermSecretsView)
	}
}

func (s *Service) requirePermission(ctx context.Context, userID, envID string, perm rbac.Permission) error {
	if s.auth == nil {
		return fmt.Errorf("%w: no authorizer", ErrAccessDenied)
	}
	ok, err := s.auth.HasPermission(ctx, userID, envID, perm)
	if err != nil {
		return fmt.Errorf("checking %s: %w", perm, err)
	}
	if !ok {
		return fmt.Errorf("%w: %s required at environment %q", ErrAccessDenied, perm, envID)
	}
	return nil
}

// secretEnv is the environment a secret's grants are asked at, "" for one with none.
func secretEnv(sec *Secret) string {
	if sec == nil || sec.EnvironmentID == nil {
		return ""
	}
	return *sec.EnvironmentID
}

func groupOf(sec *Secret) string {
	if sec == nil || sec.Group == nil {
		return ""
	}
	return *sec.Group
}

// folderGrant is one row of secret_folder_grants.
type folderGrant struct {
	principalType, principalID string
	action                     Action
}

// accessGate answers folder questions for one user. It loads every grant once, so a list can ask
// about each row without a query per row; roles are loaded per environment on first use.
type accessGate struct {
	s      *Service
	userID string
	grants map[string][]folderGrant
	roles  map[string][]string
}

// folderGate loads the folder grants for userID's questions. With no grant anywhere it answers
// every question yes without touching another table.
func (s *Service) folderGate(ctx context.Context, userID string) (*accessGate, error) {
	return s.folderGateOn(ctx, s.db, userID)
}

// folderGateOn is folderGate read on q, so a check inside a transaction sees the grants the
// transaction's own write will commit against.
func (s *Service) folderGateOn(ctx context.Context, q querier, userID string) (*accessGate, error) {
	gate := &accessGate{s: s, userID: userID, grants: map[string][]folderGrant{}, roles: map[string][]string{}}
	if afterGateRead != nil {
		defer afterGateRead()
	}
	rows, err := q.QueryContext(ctx, `
		SELECT f.id, f.path_key, g.principal_type, g.principal_id, g.action
		  FROM secret_folder_grants g JOIN secret_folders f ON f.id = g.folder_id`) // No LIMIT: an access check that missed a grant would open its folder
	if err != nil {
		return nil, fmt.Errorf("loading folder grants: %w", err)
	}
	defer closeRows(rows)
	// path_key is UNIQUE, so one key is one folder row. Should two rows ever share a key, their
	// grant lists are never merged (that could widen one with the other's): the check fails closed.
	owner := map[string]string{}
	for rows.Next() {
		var folderID, key, ptype, pid, action string
		if err := rows.Scan(&folderID, &key, &ptype, &pid, &action); err != nil {
			return nil, fmt.Errorf("scanning folder grant: %w", err)
		}
		if prev, seen := owner[key]; seen && prev != folderID {
			return nil, fmt.Errorf("%w: folder %q is stored twice", ErrAccessDenied, key)
		}
		owner[key] = folderID
		gate.grants[key] = append(gate.grants[key], folderGrant{principalType: ptype, principalID: pid, action: Action(action)})
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterating folder grants: %w", err)
	}
	return gate, nil
}

// empty reports whether no folder carries a grant, so nothing is restricted beyond RBAC.
func (g *accessGate) empty() bool { return len(g.grants) == 0 }

// allows reports whether the user may take action on a secret in folder (at env). Every folder on
// the path that carries grants must grant it; a folder with none inherits, and the root is open.
func (g *accessGate) allows(ctx context.Context, env, folder string, action Action) (bool, error) {
	if g.userID == systemUserID {
		return true, nil
	}
	if folder == "" || g.empty() {
		return true, nil
	}
	for _, path := range FolderAncestors(folderKey(folder)) {
		grants, restricted := g.grants[path]
		if !restricted {
			continue
		}
		ok, err := g.granted(ctx, env, grants, action)
		if err != nil || !ok {
			return false, err
		}
	}
	return true, nil
}

// granted reports whether one folder's grants give the user action, directly or through a role.
func (g *accessGate) granted(ctx context.Context, env string, grants []folderGrant, action Action) (bool, error) {
	var roles []string
	rolesLoaded := false
	for _, gr := range grants {
		if gr.action != action && action != ActionView {
			continue
		}
		switch gr.principalType {
		case "user":
			if gr.principalID == g.userID {
				return true, nil
			}
		case "role":
			if !rolesLoaded {
				var err error
				if roles, err = g.rolesAt(ctx, env); err != nil {
					return false, err
				}
				rolesLoaded = true
			}
			if slices.Contains(roles, gr.principalID) {
				return true, nil
			}
		}
	}
	return false, nil
}

// rolesAt returns the user's roles at env, once per environment per gate.
func (g *accessGate) rolesAt(ctx context.Context, env string) ([]string, error) {
	if roles, ok := g.roles[env]; ok {
		return roles, nil
	}
	lister, ok := g.s.auth.(RoleLister)
	if !ok {
		g.roles[env] = nil
		return nil, nil
	}
	roles, err := lister.RoleIDs(ctx, g.userID, env)
	if err != nil {
		return nil, fmt.Errorf("listing roles for folder grants: %w", err)
	}
	g.roles[env] = roles
	return roles, nil
}

// deniedFolders lists the folders carrying grants under which the user may not take action at
// env. Under intersection a denied folder hides its whole subtree, so the list is the SQL filter.
func (g *accessGate) deniedFolders(ctx context.Context, env string, action Action) ([]string, error) {
	var denied []string
	for path, grants := range g.grants {
		ok, err := g.granted(ctx, env, grants, action)
		if err != nil {
			return nil, err
		}
		if !ok {
			denied = append(denied, path)
		}
	}
	slices.Sort(denied)
	return denied, nil
}

// VisibleUsage drops the usage rows whose secret sits in a folder userID may not view, so the
// resource side of the vault never names a secret the vault itself would hide.
func (s *Service) VisibleUsage(ctx context.Context, userID string, usage []Usage) ([]Usage, error) {
	out := make([]Usage, 0, len(usage))
	// bounded by the secrets one resource references
	for _, u := range usage {
		sec, err := s.ByID(ctx, u.SecretID)
		if errors.Is(err, ErrNotFound) {
			continue
		}
		if err != nil {
			return nil, err
		}
		err = s.Authorize(ctx, AccessRequest{UserID: userID, Secret: sec, Action: ActionView, RoleChecked: true})
		if errors.Is(err, ErrAccessDenied) {
			continue
		}
		if err != nil {
			return nil, err
		}
		out = append(out, u)
	}
	return out, nil
}

// likeEscape escapes a LIKE pattern literal with '!' as the escape character, which needs no
// backslash and so reads the same on every supported driver.
func likeEscape(s string) string {
	r := strings.NewReplacer("!", "!!", "%", "!%", "_", "!_")
	return r.Replace(s)
}

// folderKey is the form folder paths are compared in. Folders are case-insensitive everywhere
// (MySQL's default collation compares them so, and SQLite's LIKE does too), and one folder never
// exists in two casings (ensureFolder finds the existing one), so "OPS" is the folder "ops".
func folderKey(path string) string { return strings.ToLower(path) }

// folderMatch is the SQL fragment and arguments matching a folder and everything under it: the
// path itself, or the path followed by the separator, with LIKE's wildcards escaped, both sides
// case-folded so every driver agrees.
func folderMatch(column, folder string) (string, []any) {
	key := folderKey(folder)
	return "(LOWER(" + column + ") = ? OR LOWER(" + column + ") LIKE ? ESCAPE '!')", []any{key, likeEscape(key) + "/%"}
}

// restricts reports whether any folder on the path carries grants.
func (g *accessGate) restricts(folder string) bool {
	for _, path := range FolderAncestors(folderKey(folder)) {
		if _, ok := g.grants[path]; ok {
			return true
		}
	}
	return false
}

// ErrMoveWidens refuses a move that would let the mover take an action on the secret that the
// folder it leaves does not let them take there and where it goes.
var ErrMoveWidens = fmt.Errorf("%w: the move would widen access", ErrAccessDenied)

// authorizeMove is the folder half of moving a secret from (srcEnv, src) to (dstEnv, dst): manage
// on both, and, when the source path is restricted, every action (view, use, manage, reveal) on
// both. A move can therefore never leave the mover able to do more with the secret than before,
// whatever role they hold, secrets.manage_global included. The role half is the caller's.
func (g *accessGate) authorizeMove(ctx context.Context, srcEnv, src, dstEnv, dst string) error {
	if g.userID == systemUserID {
		return nil
	}
	for _, end := range []struct{ env, path string }{{srcEnv, src}, {dstEnv, dst}} {
		ok, err := g.allows(ctx, end.env, end.path, ActionManage)
		if err != nil {
			return err
		}
		if !ok {
			return fmt.Errorf("%w: manage on folder %q", ErrAccessDenied, end.path)
		}
	}
	if !g.restricts(src) {
		return nil
	}
	for _, action := range Actions() {
		for _, end := range []struct{ env, path string }{{srcEnv, src}, {dstEnv, dst}} {
			ok, err := g.allows(ctx, end.env, end.path, action)
			if err != nil {
				return err
			}
			if !ok {
				return fmt.Errorf("%w: %s on folder %q", ErrMoveWidens, action, end.path)
			}
		}
	}
	return nil
}

// AuthorizeMove checks moving sec to folder dst in environment dstEnv for userID: the folder half
// (authorizeMove) and the widening rule. Patch and bulk check it early, then again inside their
// transaction (authorizeMoveOn), which is the check the write relies on.
func (s *Service) AuthorizeMove(ctx context.Context, userID string, sec *Secret, dst, dstEnv string) error {
	_, err := s.authorizeMoveOn(ctx, s.db, userID, sec, dst, dstEnv)
	return err
}

// authorizeMoveOn is AuthorizeMove read on q (the move's own transaction, so the check and the
// write see the same grants), plus the rule that a move may not widen anyone's access: when the
// folders above dst would give any principal an action the folders above the secret's current
// folder do not, the move needs secrets.manage_global (else ErrMoveWidensAccess). It returns who
// gains what, for the warning audit, when the mover holds it.
func (s *Service) authorizeMoveOn(ctx context.Context, q querier, userID string, sec *Secret, dst, dstEnv string) ([]string, error) {
	if userID == systemUserID {
		return nil, nil
	}
	if groupOf(sec) == "" && dst == "" {
		return nil, nil
	}
	if userID == "" {
		return nil, fmt.Errorf("%w: no caller", ErrAccessDenied)
	}
	gate, err := s.folderGateOn(ctx, q, userID)
	if err != nil {
		return nil, err
	}
	if err := gate.authorizeMove(ctx, secretEnv(sec), groupOf(sec), dstEnv, dst); err != nil {
		return nil, err
	}
	widened := gate.secretMoveWidening(groupOf(sec), dst)
	if len(widened) == 0 {
		return nil, nil
	}
	if err := s.requirePermission(ctx, userID, "", rbac.PermSecretsManageGlobal); err != nil {
		return nil, fmt.Errorf("%w (%s): %w", ErrMoveWidensAccess, strings.Join(widened, "; "), err)
	}
	return widened, nil
}
