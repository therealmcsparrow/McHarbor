// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package secrets

import (
	"github.com/therealmcsparrow/mcharbor/core/apispec"
	approvalsc "github.com/therealmcsparrow/mcharbor/core/contracts/approvals"
	"github.com/therealmcsparrow/mcharbor/core/rbac"
	"github.com/therealmcsparrow/mcharbor/core/router"
	coresecrets "github.com/therealmcsparrow/mcharbor/core/secrets"
)

// Mount registers the secrets vault routes.
//
// Every route carries a permission gate. Two of them are worth reading twice:
//
//   - The `manage` routes gate on `secrets.manage`, but the scope arrives in
//     the request body, which middleware cannot see. The extra
//     `secrets.manage_global` requirement for a global-scoped secret is
//     enforced in the service (`requireGlobalAuthority`). Removing it there
//     removes it entirely.
//   - `/apply` gates on `secrets.apply`, not `secrets.manage`. Rotating a value
//     and restarting whatever runs it are different authorities, and one key
//     covering both would hand the second out silently with the first.
//   - `/reveal` gates on `secrets.reveal`, which ships in no role preset. It is
//     reachable only through an approved, time-bounded elevation, and — because
//     `core/rbac/rbac.go` does not fold elevations into the API-key path — only
//     from an interactive session. That is deliberate. Do not "fix" it. The gate also lets
//     `secrets.manage_global` through; the handler honours it only while the solo-reveal
//     setting is on, never for an API key, and records `path=solo` in the audit row.
//   - `/policy` and `/reveal-requests` are the per-secret policy and the two-person reveal. A
//     reveal request is held through proposer (the approvals contract), never as a replayable
//     guarded route: a replay carries no session for sudo and would hand the value to whoever
//     executes it. A nil proposer leaves two-person rules failing closed.
func Mount(app *router.AppDeps, proposer approvalsc.Proposer) {
	h := NewHandler(app)
	h.approvals = newApprovalPort(proposer)
	src := newSourcesHandler(app, h)

	app.RegisterProtectedRoutes(func(r *apispec.Router) {
		r.Route("/secrets", func(r *apispec.Router) {
			// External sources are installation-wide: changing one needs secrets.manage_global, testing
			// one fetches through its login (secrets.use), and a refresh rewrites a source's installation-wide
			// copy, so it needs secrets.manage_global too.
			r.Route("/sources", func(r *apispec.Router) {
				r.With(rbac.RequirePermission(app.RBACService, rbac.PermSecretsView)).Get("/", src.HandleSourceList, apispec.Response([]SecretSource{}))
				r.With(rbac.RequirePermission(app.RBACService, rbac.PermSecretsView)).Get("/inventory", src.HandleSourceInventory, apispec.Response([]SourceInventoryRow{}), apispec.Describe("Each visible source with its mode, last test and how many values it copied and when; counts only, never a value."))
				r.With(rbac.RequirePermission(app.RBACService, rbac.PermSecretsView)).Get("/dangling", src.HandleSourceDangling, apispec.Response([]DanglingRef{}), apispec.Describe("References saved to an external source that was removed or renamed, with the resource that holds each; names and ids only, never a value."))
				r.With(rbac.RequireGlobalPermission(app.RBACService, rbac.PermSecretsManageGlobal)).Post("/", src.HandleSourceCreate, apispec.Request(SourceRequest{}), apispec.Response(SecretSource{}))
				r.With(rbac.RequireGlobalPermission(app.RBACService, rbac.PermSecretsManageGlobal)).Post("/sync", src.HandleSourceSync, apispec.Request(SyncRequest{}), apispec.Response(SyncResult{}))
				r.With(rbac.RequireGlobalPermission(app.RBACService, rbac.PermSecretsManageGlobal)).Put("/{id}", src.HandleSourceUpdate, apispec.Request(SourceRequest{}), apispec.Response(SecretSource{}))
				r.With(rbac.RequireGlobalPermission(app.RBACService, rbac.PermSecretsManageGlobal)).Delete("/{id}", src.HandleSourceDelete)
				r.With(rbac.RequirePermission(app.RBACService, PermSecretsUse)).Post("/{id}/test", src.HandleSourceTest, apispec.Response(SourceTestResult{}))
			})
			r.With(rbac.RequirePermission(app.RBACService, rbac.PermSecretsView)).Get("/", h.HandleList, apispec.Scoped(), apispec.Paginated(), apispec.Query("group", ""), apispec.Query("includeSystem", ""),
				apispec.Query("search", "Case-insensitive over name, description, folder, tag, kind, environment, stack and used-by names; never the value."),
				apispec.Query("unused", "true keeps the secrets with no references and no use in 90 days."),
				apispec.Query("folder", "Keeps one folder and everything below it."), apispec.Query("tag", "Repeatable; keeps secrets carrying every tag."),
				apispec.Query("due", "rotation, expiring (within 14 days) or expired."))
			// Folders are objects with grants. Listing, creating, renaming and deleting are vault
			// management (the folder's own manage grant is checked in the service); changing who a
			// folder grants is an installation-wide access decision, so it needs secrets.manage_global.
			r.Route("/folders", func(r *apispec.Router) {
				r.With(rbac.RequirePermission(app.RBACService, rbac.PermSecretsView)).Get("/", h.HandleListFolders, apispec.Scoped(), apispec.Response([]coresecrets.Folder{}))
				r.With(rbac.RequirePermission(app.RBACService, rbac.PermSecretsManage)).Post("/", h.HandleCreateFolder, apispec.Scoped(), apispec.Request(coresecrets.FolderRequest{}))
				r.With(rbac.RequirePermission(app.RBACService, rbac.PermSecretsManage)).Delete("/", h.HandleDeleteFolder, apispec.Scoped(), apispec.Query("path", "The folder to delete; only an empty one goes."))
				r.With(rbac.RequirePermission(app.RBACService, rbac.PermSecretsManage)).Post("/rename", h.HandleRenameFolder, apispec.Scoped(), apispec.Request(coresecrets.FolderRenameRequest{}), apispec.Response(coresecrets.RenameResult{}))
				r.With(rbac.RequireGlobalPermission(app.RBACService, rbac.PermSecretsManageGlobal)).Get("/grants", h.HandleGetFolderGrants, apispec.Query("path", ""), apispec.Response([]coresecrets.FolderGrant{}))
				r.With(rbac.RequireGlobalPermission(app.RBACService, rbac.PermSecretsManageGlobal)).Put("/grants", h.HandlePutFolderGrants, apispec.Request(coresecrets.FolderGrantsRequest{}), apispec.Response([]coresecrets.FolderGrant{}))
			})
			r.With(rbac.RequirePermission(app.RBACService, rbac.PermSecretsManage)).Post("/bulk", h.HandleBulk, apispec.Scoped(), apispec.Request(coresecrets.BulkRequest{}), apispec.Response(coresecrets.BulkResult{}),
				apispec.Describe("Each row is checked on its own (secrets.manage where it lives, manage_global for global rows, and the folder grants); skipped rows are listed, never partly written."))
			// Solo reveal: reading it is a view; changing it is installation-wide and, in the handler,
			// needs a live sudo window too.
			r.With(rbac.RequirePermission(app.RBACService, rbac.PermSecretsView)).Get("/settings", h.HandleGetSettings, apispec.Response(VaultSettings{}))
			r.With(rbac.RequireGlobalPermission(app.RBACService, rbac.PermSecretsManageGlobal)).Put("/settings", h.HandlePutSettings, apispec.Request(VaultSettings{}), apispec.Response(VaultSettings{}))
			// The resource-side view; the handler adds the resource's own view key.
			r.With(rbac.RequirePermission(app.RBACService, rbac.PermSecretsView)).Get("/usage", h.HandleUsage, apispec.Scoped(), apispec.Query("resourceType", "stack, container, workflow, module or link:<table>."), apispec.Query("resourceId", ""), apispec.Response([]coresecrets.Usage{}))
			r.With(rbac.RequirePermission(app.RBACService, rbac.PermSecretsManage)).Post("/", h.HandleCreate, apispec.Scoped(), apispec.Request(coresecrets.CreateRequest{}), apispec.Response(coresecrets.Secret{}), apispec.Describe("With generate=true, data is instead {secret, value}: the generated value is returned once, here only."))
			r.With(rbac.RequirePermission(app.RBACService, rbac.PermSecretsManage)).Post("/generate", h.HandleGenerate, apispec.Request(coresecrets.GenerateRequest{}))

			// Sealed mounts: the route gate checks the key, the handler (AuthorizeSealed) adds the
			// step-up window and refuses API keys, and every view is audited before it is read.
			sh := newSealedHandler(app)
			r.With(rbac.RequirePermission(app.RBACService, PermSecretsMountView)).Get("/sealed/{owner}/files", sh.HandleSealedFiles, apispec.Scoped(), apispec.Response([]SealedFile{}),
				apispec.Describe("Names and sizes of a sealed mount's files; needs a step-up window, refuses API keys, audited as secret_mount_view."))
			r.With(rbac.RequirePermission(app.RBACService, PermSecretsMountView)).Get("/sealed/{owner}/content", sh.HandleSealedContent, apispec.Scoped(), apispec.Query("path", "The file, relative to the mount."), apispec.Response(SealedFileContent{}),
				apispec.Describe("One sealed file's content; needs a step-up window, refuses API keys, rate limited, audited as secret_mount_view before it is read."))
			r.With(rbac.RequireGlobalPermission(app.RBACService, PermSecretsBackupKeyManage)).Get("/backup-key", sh.HandleBackupKeyStatus, apispec.Response(BackupKeyStatus{}),
				apispec.Describe("The active backup key's id, setter and time; never the passphrase. Metadata only: no step-up window, API keys allowed."))
			r.With(rbac.RequireGlobalPermission(app.RBACService, PermSecretsBackupKeyManage)).Put("/backup-key", sh.HandleSetBackupKey, apispec.Request(BackupKeyRequest{}), apispec.Response(BackupKeyStatus{}),
				apispec.Describe("Sets a new backup passphrase; earlier keys still restore. 409 err.sealed.backup_key_duplicate on a used key id."))
			r.With(rbac.RequireGlobalPermission(app.RBACService, PermSecretsSealedStorageManage)).Get("/sealed-storage/{env}", sh.HandleSealedStorage, apispec.Response(SealedStorageState{}),
				apispec.Describe("Where the environment keeps sealed volumes and whether the TPM opt-in is available. Metadata only: no step-up window, API keys allowed."))
			r.With(rbac.RequireGlobalPermission(app.RBACService, PermSecretsSealedStorageManage)).Put("/sealed-storage/{env}", sh.HandleSetSealedStorage, apispec.Request(SealedStorageRequest{}), apispec.Response(SealedStorageState{}),
				apispec.Describe("Changes the storage mode and marks every sealed volume there for rematerialisation at its next deploy; tpm is refused on hosts without it."))
			r.With(rbac.RequireGlobalPermission(app.RBACService, PermSecretsSealedStorageManage)).Post("/sealed-storage/{env}/setup", sh.HandleSealedStorageSetup, apispec.Request(SealedStorageSetupRequest{}), apispec.Response(SealedStorageState{}),
				apispec.Describe("Has the native agent create the TPM-unlocked sealed root (LUKS2 image, TPM2 enrolment, unlock before docker.service, marker), then verifies it. Destructive host action: step-up window, refuses API keys, audited as sealed_storage_setup before the agent runs. 409 err.sealed.setup_needs_agent without a native agent. Does not change the storage mode."))
			r.With(rbac.RequireGlobalPermission(app.RBACService, PermSecretsSealedStorageManage)).Post("/sealed-storage/{env}/verify", sh.HandleSealedStorageVerify, apispec.Request(SealedStorageVerifyRequest{}), apispec.Response(SealedStorageState{}),
				apispec.Describe("Checks the sealed root and stores verification.state: verified (native agent saw every check), manual (only the marker seen) or failed. Informational: never blocks a deploy or start. No step-up window, API keys allowed."))

			r.Route("/{id}", func(r *apispec.Router) {
				r.Use(rbac.PinEnvToResource(h.secretEnvironment))
				r.With(rbac.RequirePermission(app.RBACService, rbac.PermSecretsView)).Get("/", h.HandleGet, apispec.Response(coresecrets.Secret{}))
				r.With(rbac.RequirePermission(app.RBACService, rbac.PermSecretsManage)).Put("/", h.HandleRotate, apispec.Scoped(), apispec.Request(coresecrets.RotateRequest{}), apispec.Response(coresecrets.Secret{}), apispec.Describe("With generate=true, data is instead {secret, value}: the generated value is returned once, here only."))
				r.With(rbac.RequirePermission(app.RBACService, rbac.PermSecretsManage)).Patch("/", h.HandlePatch, apispec.Scoped(), apispec.Request(coresecrets.PatchRequest{}), apispec.Response(coresecrets.Secret{}))
				r.With(rbac.RequirePermission(app.RBACService, rbac.PermSecretsDelete)).Delete("/", h.HandleDelete, apispec.Query("force", "true deletes past live references; needs secrets.manage_global. References to removed resources never block and are pruned."))
				r.With(rbac.RequirePermission(app.RBACService, rbac.PermSecretsView)).Get("/references", h.HandleReferences)
				r.With(rbac.RequirePermission(app.RBACService, rbac.PermSecretsView)).Get("/impact", h.HandleImpact)
				r.With(rbac.RequirePermission(app.RBACService, PermSecretsApply)).Post("/apply", h.HandleApply, apispec.Request(coresecrets.ApplyRequest{}))
				r.With(rbac.RequirePermission(app.RBACService, rbac.PermSecretsManage)).Post("/references/prune", h.HandlePruneReferences, apispec.Request(coresecrets.ApplyRequest{}))
				r.With(rbac.RequirePermission(app.RBACService, rbac.PermSecretsManage)).Delete("/references/{refId}", h.HandleUnlinkReference, apispec.Describe("Clears one credential link to the secret; the field holds no credential until one is set again. A reference that is not a credential link answers 400."))
				r.With(rbac.RequirePermission(app.RBACService, rbac.PermSecretsView)).Get("/move-review", h.HandleGetMoveReview, apispec.Response(coresecrets.MoveReview{}),
					apispec.Describe("The open flag of a secret moved to another folder while resources used it, or null. Its links keep resolving; the flag asks for a review."))
				r.With(rbac.RequirePermission(app.RBACService, rbac.PermSecretsManage)).Delete("/move-review", h.HandleMarkMoveReviewed,
					apispec.Query("movedAt", "The movedAt of the move being marked; a newer move answers 409 err.secret.move_review_stale."),
					apispec.Describe("Marks the move reviewed; needs manage on the secret, folder grants included. Audited as secret.move_reviewed."))
				r.With(rbac.RequirePermission(app.RBACService, rbac.PermSecretsView)).Get("/versions", h.HandleVersions)
				r.With(rbac.RequirePermission(app.RBACService, rbac.PermSecretsManage)).Post("/rollback", h.HandleRollback, apispec.Scoped(), apispec.Request(coresecrets.RollbackRequest{}))
				r.With(rbac.RequireAnyPermission(app.RBACService, rbac.PermSecretsReveal, rbac.PermSecretsManageGlobal)).Post("/reveal", h.HandleReveal, apispec.Request(coresecrets.RevealRequest{}))
				r.With(rbac.RequirePermission(app.RBACService, rbac.PermSecretsView)).Get("/policy", h.HandleGetPolicy, apispec.Response(coresecrets.Policy{}))
				r.With(rbac.RequirePermission(app.RBACService, PermSecretsManagePolicy)).Put("/policy", h.HandlePutPolicy, apispec.Request(coresecrets.PolicySpec{}), apispec.Response(coresecrets.PolicyResult{}),
					apispec.Describe("200 when applied; 202 with an approval id when loosening a two-person or never policy, which a second person must approve. A global secret's policy needs secrets.manage_global too."))
				r.With(rbac.RequirePermission(app.RBACService, PermSecretsManagePolicy)).Post("/policy/apply", h.HandleApplyPolicy, apispec.Request(coresecrets.PolicyApplyRequest{}), apispec.Response(coresecrets.Policy{}))
				r.With(rbac.RequireAnyPermission(app.RBACService, rbac.PermSecretsReveal, rbac.PermSecretsManageGlobal)).Post("/reveal-requests", h.HandleCreateRevealRequest, apispec.Request(coresecrets.RevealRequestBody{}), apispec.Response(coresecrets.RevealRequestResult{}),
					apispec.Describe("202 with the approval id; reveal within 15 minutes of the last approval by passing it to /reveal."))
				r.With(rbac.RequireAnyPermission(app.RBACService, rbac.PermSecretsReveal, rbac.PermSecretsManageGlobal)).Delete("/reveal-requests/{approvalId}", h.HandleCancelRevealRequest, apispec.Response(coresecrets.RevealRequestResult{}))
			})
		})
	})
}
