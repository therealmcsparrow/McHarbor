// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package secrets

import (
	"context"
	"errors"
	"net/http"
	"path"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/go-chi/chi/v5"

	coreagent "github.com/therealmcsparrow/mcharbor/core/agent"
	"github.com/therealmcsparrow/mcharbor/core/audit"
	"github.com/therealmcsparrow/mcharbor/core/auth"
	"github.com/therealmcsparrow/mcharbor/core/docker"
	"github.com/therealmcsparrow/mcharbor/core/i18n"
	"github.com/therealmcsparrow/mcharbor/core/response"
)

// Setup check results stored in sealed_storage_envs.verification. They are kept apart from the
// monitor's ok/unavailable outage signal in verified_state, which the alert condition reads.
const (
	verificationVerified = "verified"
	verificationManual   = "manual"
	verificationFailed   = "failed"
)

// Who produced a verification: the native agent's host checks, or only the marker seen through a
// helper container.
const (
	verifiedByAgent  = "agent"
	verifiedByMarker = "marker"
)

// Audit actions of the agent setup and verification.
const (
	auditSealedStorageSetup       = "sealed_storage_setup"
	auditSealedStorageSetupFailed = "sealed_storage_setup_failed"
	auditSealedStorageVerified    = "sealed_storage_verified"
)

// tpmReasonNoTPM2 is the unsupported reason a native agent gives when the host has no TPM 2.0.
const tpmReasonNoTPM2 = "no_tpm2"

// Defaults and bounds of an agent setup; the agent enforces the same bounds itself.
const (
	sealedDefaultRoot   = "/var/lib/mcharbor-sealed"
	sealedDefaultSize   = int64(1) << 30
	sealedSizeMin       = int64(64) << 20
	sealedSizeMax       = int64(64) << 30
	sealedStatusWait    = 30 * time.Second
	sealedSetupWait     = 5*time.Minute + 30*time.Second
	sealedSetupDeadline = sealedSetupWait + 30*time.Second
)

// sealedSetupRootSegment is the one folder name allowed below sealedDefaultRoot: the setup script's
// charset, not starting with a dot or a dash, so it never names a parent or reads as an option.
var sealedSetupRootSegment = regexp.MustCompile(`^[A-Za-z0-9_][A-Za-z0-9._-]{0,63}$`)

// SealedChecks is what a native agent read from the host about the sealed root.
type SealedChecks struct {
	TPM2Present  bool `json:"tpm2Present"`
	LUKSOpen     bool `json:"luksOpen"`
	TPMKeyslot   bool `json:"tpmKeyslot"`
	Mounted      bool `json:"mounted"`
	BeforeDocker bool `json:"beforeDocker"`
	Marker       bool `json:"marker"`
}

// all reports every check holding, the only state the panel calls "verified by agent".
func (c SealedChecks) all() bool {
	return c.TPM2Present && c.LUKSOpen && c.TPMKeyslot && c.Mounted && c.BeforeDocker && c.Marker
}

// SealedVerification is the last setup check of an environment's sealed root: verified (agent saw
// every check), manual (only the marker was seen) or failed. It is informational and never blocks
// a deploy or a start.
type SealedVerification struct {
	State  string        `json:"state"`
	By     string        `json:"by"`
	Root   string        `json:"root"`
	At     string        `json:"at"`
	Checks *SealedChecks `json:"checks,omitempty"`
}

// SealedStorageSetupRequest asks the native agent to set up the sealed root; zero values take
// /var/lib/mcharbor-sealed and 1 GiB.
type SealedStorageSetupRequest struct {
	Root      string `json:"root,omitempty"`
	SizeBytes int64  `json:"sizeBytes,omitempty"`
}

// SealedStorageVerifyRequest names the root to check; empty means the stored root, or the default.
type SealedStorageVerifyRequest struct {
	Root string `json:"root,omitempty"`
}

// sealedAgent is the slice of a native agent's transport the setup and verification use.
type sealedAgent interface {
	SealedStorageSetup(ctx context.Context, root string, sizeBytes int64) (*coreagent.SealedStoragePayload, error)
	SealedStorageStatus(ctx context.Context, root string) (*coreagent.SealedStoragePayload, error)
}

// validSetupRoot admits only /var/lib/mcharbor-sealed or one folder directly below it, never a
// system data directory the setup would mount over at every boot. It must stay in step with
// validSealedRoot in src/agent/sealed_storage.go; the agent refuses the same on its side.
func validSetupRoot(root string) bool {
	if root == sealedDefaultRoot {
		return true
	}
	rest, ok := strings.CutPrefix(root, sealedDefaultRoot+"/")
	return ok && sealedSetupRootSegment.MatchString(rest) && !strings.Contains(rest, "..")
}

// nativeSealedAgent returns envID's native agent when it is connected and serves sealed storage,
// else nil; a containerised or relayed agent, or a direct Docker connection, gets the manual path.
func nativeSealedAgent(store *sealedStore, pool *coreagent.AgentPool, log func(string, error)) func(ctx context.Context, envID string) sealedAgent {
	return func(ctx context.Context, envID string) sealedAgent {
		if pool == nil {
			return nil
		}
		connType, kind, err := store.AgentKind(ctx, envID)
		if err != nil {
			log("reading the environment's agent kind failed", err)
			return nil
		}
		if connType != "agent" || kind != "native" {
			return nil
		}
		t := pool.ResolveTransport(envID)
		if t == nil || !t.SealedStorageSupported() {
			return nil
		}
		return t
	}
}

// agentStatus asks a for root's state; ok is false when the agent could not or would not answer,
// which sends the caller to the fallback.
func (h *sealedHandler) agentStatus(ctx context.Context, a sealedAgent, root string) (*coreagent.SealedStoragePayload, bool) {
	callCtx, cancel := context.WithTimeout(ctx, sealedStatusWait)
	defer cancel()
	st, err := a.SealedStorageStatus(callCtx, root)
	if err != nil {
		h.logError("asking the agent for the sealed storage status failed", err)
		return nil, false
	}
	if st == nil || st.ErrorCode != "" {
		if st != nil {
			h.logError("the agent refused the sealed storage status", errors.New(st.ErrorCode+": "+st.Error))
		}
		return nil, false
	}
	return st, true
}

// verify checks root on envID: the native agent's host checks where there is one, otherwise the
// marker through a helper. An inconclusive marker check returns an error and nothing is decided.
func (h *sealedHandler) verify(ctx context.Context, envID, root string) (SealedVerification, error) {
	out := SealedVerification{Root: root, At: time.Now().UTC().Format(time.RFC3339)}
	if a := h.agent(ctx, envID); a != nil {
		if st, ok := h.agentStatus(ctx, a, root); ok {
			c := SealedChecks{TPM2Present: st.TPM2Present, LUKSOpen: st.LUKSOpen, TPMKeyslot: st.TPMKeyslot,
				Mounted: st.Mounted, BeforeDocker: st.BeforeDocker, Marker: st.Marker}
			out.By, out.Checks, out.State = verifiedByAgent, &c, verificationFailed
			if c.all() {
				out.State = verificationVerified
			}
			return out, nil
		}
	}
	out.By = verifiedByMarker
	err := h.checkRoot(ctx, envID, root)
	switch {
	case err == nil:
		out.State = verificationManual
	case errors.Is(err, docker.ErrSealedRootMissing):
		out.State = verificationFailed
	default:
		return SealedVerification{}, err
	}
	return out, nil
}

// verifyRoot is the root a verification checks: the request's, the stored one, or the default.
func verifyRoot(req, stored string) (string, bool) {
	root := strings.TrimSpace(req)
	if root == "" {
		root = stored
	}
	if root == "" {
		return sealedDefaultRoot, true
	}
	if !path.IsAbs(root) || path.Clean(root) != root || root == "/" {
		return "", false
	}
	return root, true
}

// HandleSealedStorageVerify checks the sealed root and stores verified, manual or failed. It is
// informational: it never changes the mode, the outage signal or whether anything may start.
// POST /api/secrets/sealed-storage/{env}/verify
func (h *sealedHandler) HandleSealedStorageVerify(w http.ResponseWriter, r *http.Request) {
	user := auth.RequireAuth(r)
	if user == nil {
		response.UnauthorizedCode(w, r, i18n.ErrUnauthorized)
		return
	}
	envID := chi.URLParam(r, "env")
	if !h.authorizeStatus(w, r, "", PermSecretsSealedStorageManage, storageDenied(envID, "verify")) {
		return
	}
	var req SealedStorageVerifyRequest
	if r.ContentLength != 0 {
		if err := response.DecodeBody(r, &req); err != nil {
			response.BadRequestCode(w, r, i18n.ErrInvalidBody)
			return
		}
	}
	rec, err := h.store.StorageRecord(r.Context(), envID)
	if err != nil {
		h.logError("reading sealed storage failed", err)
		response.InternalErrorCode(w, r, ErrSealedStorageFailed)
		return
	}
	root, ok := verifyRoot(req.Root, rec.Root)
	if !ok {
		response.BadRequestCode(w, r, ErrSealedStorageModeInvalid)
		return
	}
	if !h.recordVerification(r.Context(), w, r, envID, root, user.ID) {
		return
	}
	h.respondState(r.Context(), w, r, envID)
}

// recordVerification runs verify, stores and audits the result; it responds itself and returns
// false when the check was inconclusive or could not be stored.
func (h *sealedHandler) recordVerification(ctx context.Context, w http.ResponseWriter, r *http.Request, envID, root, userID string) bool {
	v, err := h.verify(ctx, envID, root)
	if err != nil {
		h.logError("verifying the sealed root failed", err)
		response.ErrCodeCause(w, r, http.StatusBadGateway, ErrSealedVerifyFailed, err)
		return false
	}
	if err := h.store.SetVerification(ctx, envID, v, userID); err != nil {
		h.logError("storing the sealed storage verification failed", err)
		response.InternalErrorCode(w, r, ErrSealedStorageFailed)
		return false
	}
	h.app.AuditLog.Log(r, audit.Entry{Action: auditSealedStorageVerified, EntityType: "environment", EntityID: envID,
		Details: "root=" + root + " state=" + v.State + " by=" + v.By})
	return true
}

func (h *sealedHandler) respondState(ctx context.Context, w http.ResponseWriter, r *http.Request, envID string) {
	st, err := h.storageState(ctx, envID)
	if err != nil {
		h.logError("reading sealed storage failed", err)
		response.InternalErrorCode(w, r, ErrSealedStorageFailed)
		return
	}
	response.OK(w, st)
}

// HandleSealedStorageSetup has the environment's native agent create the TPM-unlocked sealed root
// with the embedded setup script. It is a destructive host action: global permission, step-up,
// no API keys, and the audit row is written before the agent is asked, failing closed.
// POST /api/secrets/sealed-storage/{env}/setup
func (h *sealedHandler) HandleSealedStorageSetup(w http.ResponseWriter, r *http.Request) {
	user := auth.RequireAuth(r)
	if user == nil {
		response.UnauthorizedCode(w, r, i18n.ErrUnauthorized)
		return
	}
	envID := chi.URLParam(r, "env")
	if !h.authorize(w, r, "", PermSecretsSealedStorageManage, storageDenied(envID, "setup")) {
		return
	}
	var req SealedStorageSetupRequest
	if r.ContentLength != 0 {
		if err := response.DecodeBody(r, &req); err != nil {
			response.BadRequestCode(w, r, i18n.ErrInvalidBody)
			return
		}
	}
	if req.Root == "" {
		req.Root = sealedDefaultRoot
	}
	if req.SizeBytes == 0 {
		req.SizeBytes = sealedDefaultSize
	}
	if !validSetupRoot(req.Root) || req.SizeBytes < sealedSizeMin || req.SizeBytes > sealedSizeMax {
		response.BadRequestCode(w, r, ErrSealedSetupInvalid)
		return
	}
	a := h.agent(r.Context(), envID)
	if a == nil {
		response.ConflictCode(w, r, ErrSealedSetupNeedsAgent)
		return
	}
	if !h.setups.begin(envID) {
		response.ConflictCode(w, r, ErrSealedSetupBusy)
		return
	}
	defer h.setups.end(envID)
	details := "root=" + req.Root + " size=" + strconv.FormatInt(req.SizeBytes, 10)
	if err := h.app.AuditLog.RecordContext(r.Context(), user.ID, user.Username, audit.Entry{Action: auditSealedStorageSetup,
		Severity: "warning", EntityType: "environment", EntityID: envID, Details: details}); err != nil {
		h.logError("writing the sealed storage setup audit row failed", err)
		response.InternalErrorCode(w, r, ErrSealedStorageFailed)
		return
	}
	if err := http.NewResponseController(w).SetWriteDeadline(time.Now().Add(sealedSetupDeadline)); err != nil && !errors.Is(err, http.ErrNotSupported) {
		h.logError("extending the write deadline for the sealed storage setup failed", err)
	}
	// Detached from the request: a browser that goes away must not turn a setup still running on the
	// host into a recorded failure, so the outcome and its verification are stored either way.
	ctx, cancel := context.WithTimeout(context.WithoutCancel(r.Context()), sealedSetupWait)
	defer cancel()
	reply, err := a.SealedStorageSetup(ctx, req.Root, req.SizeBytes)
	if !h.setupSucceeded(w, r, envID, details, reply, err) {
		return
	}
	if !h.recordVerification(ctx, w, r, envID, req.Root, user.ID) {
		return
	}
	h.respondState(ctx, w, r, envID)
}

// setupSucceeded maps the agent's answer: transport failure, a refusal, or the script's own error
// text (returned as the redacted cause). Every failure gets its own audit row.
func (h *sealedHandler) setupSucceeded(w http.ResponseWriter, r *http.Request, envID, details string, reply *coreagent.SealedStoragePayload, err error) bool {
	failed := func(reason string) {
		h.app.AuditLog.Log(r, audit.Entry{Action: auditSealedStorageSetupFailed, Severity: "warning", EntityType: "environment",
			EntityID: envID, Details: details + " reason=" + reason})
	}
	switch {
	case err != nil:
		h.logError("the sealed storage setup did not reach the agent", err)
		failed("transport")
		response.ErrCodeCause(w, r, http.StatusBadGateway, ErrSealedSetupFailed, err)
	case reply == nil:
		failed("empty_reply")
		response.ErrCode(w, r, http.StatusBadGateway, ErrSealedSetupFailed)
	case reply.ErrorCode == coreagent.SealedStorageErrUnsupported:
		failed("unsupported")
		response.ConflictCode(w, r, ErrSealedSetupNeedsAgent)
	case reply.ErrorCode == coreagent.SealedStorageErrBusy:
		failed("busy")
		response.ConflictCode(w, r, ErrSealedSetupBusy)
	case reply.ErrorCode == coreagent.SealedStorageErrInvalid:
		failed("invalid")
		response.BadRequestCode(w, r, ErrSealedSetupInvalid)
	case !reply.OK:
		cause := errors.New(reply.Error)
		h.logError("the sealed storage setup script failed", cause)
		failed("script")
		response.ConflictCause(w, r, ErrSealedSetupFailed, cause)
	default:
		return true
	}
	return false
}

// setupFlights admits one setup per environment on this server, so a double click or a second
// operator gets a conflict instead of a second run racing the first on the host.
type setupFlights struct {
	mu      sync.Mutex
	running map[string]bool
}

func (f *setupFlights) begin(envID string) bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.running[envID] {
		return false
	}
	if f.running == nil {
		f.running = map[string]bool{}
	}
	f.running[envID] = true
	return true
}

func (f *setupFlights) end(envID string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	delete(f.running, envID)
}
