// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package cli

import (
	"fmt"
	"go/token"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/spf13/cobra"
)

// moduleNamePattern is the shape of a host module folder name; it matches the
// db.ModuleMigrations name rule. The name must also be usable as a Go package and survive
// the go tool, see moduleNameProblem.
var moduleNamePattern = regexp.MustCompile(`^[a-z][a-z0-9_]*$`)

// moduleNameProblem returns why name cannot be a module, or "" when it can. A Go keyword is no
// package name, and the go tool skips testdata, internal and vendor folders by convention.
func moduleNameProblem(name string) string {
	switch {
	case !moduleNamePattern.MatchString(name):
		return "must be lowercase snake_case (letters, digits and underscores, starting with a letter)"
	case token.IsKeyword(name):
		return "must not be a Go keyword, which cannot be a package name"
	case name == "testdata" || name == "internal" || name == "vendor":
		return "must not be testdata, internal or vendor, which the go tool treats specially"
	}
	return ""
}

// moduleDevEnv is where a module authoring command works: the checkout it writes into.
type moduleDevEnv struct {
	repoRoot string
}

// moduleDevCommand builds `module dev`, the local half of the module group. Unlike
// `module list` it talks to no server: it writes into a checkout.
func moduleDevCommand() *cobra.Command {
	env := &moduleDevEnv{}
	dev := &cobra.Command{
		Use:   "dev",
		Short: "Author a host module locally: scaffold the backend and frontend skeleton",
		Long: "module dev is the host module author's local toolchain. It talks to no server: there is no " +
			"API key, no context and no permission key involved, and nothing it does is audited.\n\n" +
			"A host module is a feature compiled into McHarbor (src/backend/modules/<name>). " +
			"To add a feature at runtime, without rebuilding the host, write a plugin instead (plugin dev new).",
	}
	dev.PersistentFlags().StringVar(&env.repoRoot, "repo", "", "McHarbor checkout to write into; found from the working directory when omitted ($MCHARBOR_REPO_ROOT)")
	dev.AddCommand(&cobra.Command{
		Use:   "new <name>",
		Short: "Scaffold src/backend/modules/<name> and src/frontend/modules/<name>/module.ts",
		Long: "Writes module.go, routes.go, handler.go, service.go, permissions.go and codes.go under " +
			"src/backend/modules/<name>, and module.ts under src/frontend/modules/<name>. The module registers itself " +
			"from init(), declares <name>.view and <name>.manage, and serves GET /api/<name> (underscores become hyphens in the path). Nothing is edited " +
			"outside those two folders; the command prints the two generators to run next. The name is lowercase " +
			"snake_case and becomes the Go package, the permission category and the frontend module id.",
		Example: "  mcharbor module dev new inventory\n  mcharbor module dev new asset_tags --repo ~/src/mcharbor",
		Args:    cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			return env.scaffold(cmd, args[0])
		},
	})
	return dev
}

// root resolves the checkout: --repo, then MCHARBOR_REPO_ROOT, then the nearest ancestor of
// the working directory holding src/backend/modules and src/frontend/modules.
func (e *moduleDevEnv) root() (string, error) {
	if e.repoRoot != "" {
		return e.repoRoot, nil
	}
	if fromEnv := os.Getenv("MCHARBOR_REPO_ROOT"); fromEnv != "" {
		return fromEnv, nil
	}
	dir, err := os.Getwd()
	if err != nil {
		return "", usageError("cannot read the working directory: %v", err)
	}
	for {
		if isDir(filepath.Join(dir, "src", "backend", "modules")) && isDir(filepath.Join(dir, "src", "frontend", "modules")) {
			return dir, nil
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return "", usageError("no McHarbor checkout found above %s; pass --repo or set MCHARBOR_REPO_ROOT", dir)
		}
		dir = parent
	}
}

func isDir(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.IsDir()
}

// scaffold validates name, refuses to touch an existing module and writes the skeleton.
func (e *moduleDevEnv) scaffold(cmd *cobra.Command, name string) error {
	if why := moduleNameProblem(name); why != "" {
		return usageError("module name %q %s", name, why)
	}
	repo, err := e.root()
	if err != nil {
		return err
	}
	backend := filepath.Join(repo, "src", "backend", "modules", name)
	frontend := filepath.Join(repo, "src", "frontend", "modules", name)
	for _, dir := range []string{backend, frontend} {
		if _, statErr := os.Stat(dir); statErr == nil {
			return usageError("%s already exists; refusing to merge into an existing module", dir)
		}
	}
	files := moduleSkeleton(name)
	for _, f := range files {
		dir := backend
		if f.frontend {
			dir = frontend
		}
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return fmt.Errorf("creating %s: %w", dir, err)
		}
		if err := os.WriteFile(filepath.Join(dir, f.name), []byte(f.body), 0o644); err != nil {
			return fmt.Errorf("writing %s: %w", f.name, err)
		}
	}
	out := cmd.OutOrStdout()
	emitf(out, "Created module %s:\n  %s\n  %s\n\nNext:\n", name, backend, frontend)
	emitf(out, "  cd src/backend && go generate ./internal/modules/\n")
	emitf(out, "  node scripts/rbac/gen-permission-keys.mjs\n")
	emitf(out, "\nHow a module is built: .documentation/development/modules/README.md\n")
	return nil
}

type skeletonFile struct {
	name     string
	body     string
	frontend bool
}

// moduleSkeleton renders every file a new module starts with.
func moduleSkeleton(name string) []skeletonFile {
	pascal := ""
	for _, part := range strings.Split(name, "_") {
		if part != "" {
			pascal += strings.ToUpper(part[:1]) + part[1:]
		}
	}
	r := strings.NewReplacer(
		"__NAME__", name,
		"__PASCAL__", pascal,
		"__ROUTE__", strings.ReplaceAll(name, "_", "-"),
		"__HEADER__", moduleHeaderGo,
	)
	files := []skeletonFile{
		{name: "module.go", body: r.Replace(moduleTmplModule)},
		{name: "routes.go", body: r.Replace(moduleTmplRoutes)},
		{name: "handler.go", body: r.Replace(moduleTmplHandler)},
		{name: "service.go", body: r.Replace(moduleTmplService)},
		{name: "permissions.go", body: r.Replace(moduleTmplPermissions)},
		{name: "codes.go", body: r.Replace(moduleTmplCodes)},
		{name: "module.ts", body: r.Replace(moduleTmplFrontend), frontend: true},
	}
	return files
}

const moduleHeaderGo = `// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.
`

const moduleTmplModule = `__HEADER__
package __NAME__

import (
	"github.com/therealmcsparrow/mcharbor/core/module"
	"github.com/therealmcsparrow/mcharbor/core/router"
)

// init registers the module; it needs nothing but the shared AppDeps, so Mount is its whole mount.
func init() { module.Register(module.Legacy("__NAME__", router.AppKey, Mount)) }
`

const moduleTmplRoutes = `__HEADER__
package __NAME__

import (
	"github.com/therealmcsparrow/mcharbor/core/apispec"
	"github.com/therealmcsparrow/mcharbor/core/rbac"
	"github.com/therealmcsparrow/mcharbor/core/router"
)

// Mount registers the __NAME__ routes; every route is gated here, not in the handler.
func Mount(app *router.AppDeps) {
	h := NewHandler(app)

	app.RegisterProtectedRoutes(func(r *apispec.Router) {
		r.Route("/__ROUTE__", func(r *apispec.Router) {
			r.With(rbac.RequirePermission(app.RBACService, Perm__PASCAL__View)).Get("/", h.HandleList, apispec.Paginated())
		})
	})
}
`

const moduleTmplHandler = `__HEADER__
// Package __NAME__ is the __NAME__ host module.
package __NAME__

import (
	"net/http"

	"github.com/therealmcsparrow/mcharbor/core/response"
	"github.com/therealmcsparrow/mcharbor/core/router"
)

// Handler holds the dependencies of the __NAME__ HTTP handlers.
type Handler struct {
	app     *router.AppDeps
	service *Service
}

// NewHandler returns a Handler over its own Service.
func NewHandler(app *router.AppDeps) *Handler {
	return &Handler{app: app, service: NewService()}
}

// HandleList returns one page of items.
func (h *Handler) HandleList(w http.ResponseWriter, r *http.Request) {
	page, perPage := response.ParsePagination(r)

	items, total, err := h.service.List(r.Context(), page, perPage)
	if err != nil {
		h.app.Logger.Error("__NAME__: list error", "error", err)
		response.InternalErrorCause(w, r, ErrCode__PASCAL__ListFailed, err)
		return
	}
	response.Paginated(w, items, total, page, perPage)
}
`

const moduleTmplService = `__HEADER__
package __NAME__

import "context"

// Item is what the module lists.
type Item struct {
	ID string ` + "`json:\"id\"`" + `
}

// Service holds the module's logic and data access; handlers never touch SQL.
type Service struct{}

// NewService returns a Service. Take the specific dependency it needs (a *sql.DB, a pool), not AppDeps.
func NewService() *Service { return &Service{} }

// List returns one page of items and the total count.
func (s *Service) List(_ context.Context, _, _ int) ([]Item, int64, error) {
	// Stub: read the module's data.
	return []Item{}, 0, nil
}
`

const moduleTmplPermissions = `__HEADER__
package __NAME__

import "github.com/therealmcsparrow/mcharbor/core/rbac"

// The __NAME__ keys live with the module that gates on them; core learns them through
// rbac.ModulePermissions, so deleting this module removes them from the catalog too.
const (
	// Perm__PASCAL__View gates reading __NAME__.
	Perm__PASCAL__View rbac.Permission = "__NAME__.view"
	// Perm__PASCAL__Manage gates creating and editing __NAME__.
	Perm__PASCAL__Manage rbac.Permission = "__NAME__.manage"
)

// permissionEntries is the catalog half of the constants above.
var permissionEntries = []rbac.PermissionEntry{
	{Key: Perm__PASCAL__View, Category: "__NAME__", Action: "view", Description: "View __NAME__", Scope: "global"},
	{Key: Perm__PASCAL__Manage, Category: "__NAME__", Action: "manage", Description: "Create and edit __NAME__", Scope: "global"},
}

func init() {
	if err := rbac.ModulePermissions.RegisterModule("__NAME__", permissionEntries...); err != nil {
		panic(err) // panic-ok: a key two owners claim must abort start-up with its named error
	}
}
`

const moduleTmplCodes = `__HEADER__
package __NAME__

import "github.com/therealmcsparrow/mcharbor/core/i18n"

// ErrCode__PASCAL__ListFailed is returned when the __NAME__ list cannot be read.
const ErrCode__PASCAL__ListFailed i18n.MsgCode = "err.__NAME__.list_failed"

// messages holds the six translations of this module's codes; a missing language aborts start-up.
var messages = i18n.Messages{
	i18n.EN: {ErrCode__PASCAL__ListFailed: "The __NAME__ list could not be loaded"},
	i18n.NL: {ErrCode__PASCAL__ListFailed: "De lijst __NAME__ kon niet worden geladen"},
	i18n.DE: {ErrCode__PASCAL__ListFailed: "Die Liste __NAME__ konnte nicht geladen werden"},
	i18n.ES: {ErrCode__PASCAL__ListFailed: "No se pudo cargar la lista __NAME__"},
	i18n.FR: {ErrCode__PASCAL__ListFailed: "La liste __NAME__ n'a pas pu être chargée"},
	i18n.PT: {ErrCode__PASCAL__ListFailed: "Não foi possível carregar a lista __NAME__"},
}

func init() {
	if err := i18n.ModuleMessages.RegisterModule("__NAME__", messages); err != nil {
		panic(err) // panic-ok: a code two owners claim, or one missing a language, must abort start-up
	}
}
`

const moduleTmplFrontend = `// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

import { defineModule } from '@core/module/defineModule';

// Stub: add routes ({ path, page: lazy(() => import('./pages/...')) }) and nav entries; gate each
// with PERM.<KEY> after node scripts/rbac/gen-permission-keys.mjs, and add its i18n keys in all six locales.
export default defineModule({
  id: '__NAME__',
});
`
