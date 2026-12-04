# Building a host module

A host module is a feature compiled into the McHarbor binary: a Go package under
`src/backend/modules/<name>` and, when it has a UI, a folder under `src/frontend/modules/<name>`. A
plugin is the other way to add a feature, loaded at runtime; see [Plugins](../plugins/README.md).
Deleting a module's folders leaves a host that compiles and boots without that feature. Core knows no
module: nothing under `src/backend/core`, `src/frontend/core` or `src/frontend/resources` names one.

## Start from the scaffolder

```bash
mcharbor module dev new <name>
cd src/backend && go generate ./internal/modules/
node scripts/rbac/gen-permission-keys.mjs
```

`<name>` is lowercase snake_case (`^[a-z][a-z0-9_]*$`). It becomes the Go package, the permission category,
the migration ledger prefix and the frontend module id. The command writes new files only, refuses a name
whose backend or frontend folder exists, and talks to no server. `--repo <path>` or `MCHARBOR_REPO_ROOT`
picks the checkout; otherwise it is found from the working directory. Never copy a sibling module.

## Backend files

| File | Holds |
|---|---|
| `module.go` | `init()` calling `module.Register`. `module.Legacy(name, router.AppKey, Mount)` for a module that needs only `*router.AppDeps`; `module.New(name, register)` when it declares contracts or lifecycles |
| `routes.go` | `Mount(app *router.AppDeps)`: routes inside `app.RegisterProtectedRoutes`, each with `rbac.RequirePermission` (or `RequireGlobalPermission` for a `/self` route) and `apispec` declarations |
| `handler.go` | Parse, validate, authorise, call the service, audit, respond. No SQL |
| `service.go` (or `store.go`) | Logic and data access; takes the specific dependency (`*sql.DB`, a pool), never `AppDeps` |
| `permissions.go` | Permission consts typed `rbac.Permission`, a `[]rbac.PermissionEntry`, and `rbac.ModulePermissions.RegisterModule(name, ...)` from `init()` |
| `codes.go` | `i18n.MsgCode` consts and an `i18n.Messages` map registered with `i18n.ModuleMessages.RegisterModule(name, ...)`; all six languages or start-up fails |
| `migrations.go` + `migrations/*.sql` | New schema only: `//go:embed migrations/*.sql`, `fs.Sub`, `db.ModuleMigrations.RegisterModule(name, sub)`. Applied after the core set; the ledger row is `<module>/<file>`. The 150-odd core migrations are frozen |

### Registration and order

A module registers from `init()`. `src/backend/internal/modules/all_gen.go` blank-imports every package
that calls `module.Register(` or `.RegisterModule(`; regenerate it with `go generate ./internal/modules/`
after adding a module (a stale file fails the generator test). `main.go` is the composition root and never
names a module.

With `module.New`, the register function declares what the module needs and does:

- `module.Provide(r, key)`, `module.Require(r, key)` and `module.Optional(r, key)` declare typed keys
  (`module.NewKey[T](name)`). The resolver boots providers before consumers and breaks ties by module
  name. A missing required provider is a named error (`*module.MissingProviderError`), not a nil panic.
- `r.OnMount(func(ctx, *module.Scope) error)` mounts routes; read values with `module.Need(scope, key, &err)`
  and publish yours with `module.Set(scope, key, v)`.
- `r.OnStart` and `r.OnStop` run background work. Start runs after every mount, stop in reverse; any goroutine
  ends when `OnStop` cancels its context.

### Talking to another module

`modules/X` never imports `modules/Y` (`TestModuleImportGraph`). Two ways in:

- A contract: a consumer-shaped interface and key under `src/backend/core/contracts/<topic>`, which the
  provider `Provide`s and the consumer `Require`s or marks `Optional` (nil-safe when absent).
- An event on the shared bus, `core/hooks`: `hooks.NewEvent[T]`, `hooks.Publish`, `hooks.Subscribe` through
  `r.Hooks()`. Delivery is asynchronous and drops when the queue is full. Use a filter only for a gate that
  can veto.

A middleware step in the protected chain is `app.UseProtected(router.ProtectedGate{Name, Phase, Middleware})`
at mount, with a phase from `core/router/protected_gates.go` (`PhaseNodeState`, `PhaseAfterSession`,
`PhaseBeforeAudit`).

### Permissions

A module's own keys live in its `permissions.go`; a key another package uses stays in
`src/backend/core/rbac`. After adding one run `node scripts/rbac/gen-permission-keys.mjs`, which rewrites
`src/frontend/core/auth/permissionKeys.gen.ts` (`PERM`); never edit that file by hand. A route gate, a
visible disabled control and the audit call are still the module's own work.

## Frontend files

`src/frontend/modules/<name>/module.ts` is the module's whole declaration, a default export of
`defineModule({ id, order?, routes?, nav?, commands?, slots? })` from `@core/module/defineModule`.
`id` must equal the folder name.

- `routes`: `{ path, page, handle? }` with `page: lazy(() => import('./pages/XPage'))`, or a redirect.
- `nav`: `{ section, order, to, labelKey, icon, permission }`; sections are `dashboard`, `docker`, `operate`,
  `govern`, `enterprise`, `deliver`, `dock`. Nav is hidden when the user lacks `permission`.
- `commands`: command palette entries. `slots`: contributions to a named `<Slot>` such as `app.afterHeader`.

`module.ts` holds metadata, `lazy()` imports and small slot components only; the composition root
(`src/frontend/core/router/modules.tsx`) imports every one eagerly through `import.meta.glob`. A module never
imports another module and shared code never imports a module; shared pieces go to `@resources` or `@core`.
Translation namespaces are still added by hand in all six locale folders.

## Tests and checks

```bash
cd src/backend && GOTOOLCHAIN=auto GOWORK=off go test ./modules/<name>/... ./api/ -count=1
node scripts/sanity/modularity/coupling-ratchet.mjs --no-write
cd src/frontend && npx tsc -b
```

`go test .` in `src/backend` boots the real binary and compares its route table with
`testdata/routes_<GOOS>.golden`; a new route changes both the Windows and the Linux golden. Re-record with
`MCHARBOR_UPDATE_ROUTE_GOLDEN=1`, the Linux one in a `golang:1.27.4-bookworm` container.

The `arch/*` hook rules block, at the Stop gate, a new `LookupService`, a new `AppDeps` field, a package-level
`SetX` in core, a core import of a module and a `core/` or `resources/` import of a module. An upward import
between core layers and an edit to a plugin-linked package are warnings.

`mcharbor module list` (permission `system.view`, `GET /api/system/modules`) prints the modules a running
server booted, in boot order, with what each provides, requires and uses when present, and the values the host
supplies before any module boots.
