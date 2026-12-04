// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package ai_assistant

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/therealmcsparrow/mcharbor/core/audit"
	"github.com/therealmcsparrow/mcharbor/core/auth"
	"github.com/therealmcsparrow/mcharbor/core/i18n"
	"github.com/therealmcsparrow/mcharbor/core/rbac"
	"github.com/therealmcsparrow/mcharbor/core/response"
)

// maxMCPBody caps one JSON-RPC message; tool arguments are small.
const maxMCPBody = 1 << 20

// MCPSettings is the endpoint switch as the settings card reads and writes it.
type MCPSettings struct {
	Enabled bool `json:"enabled"`
}

// MCPHandler serves the MCP endpoint and its approval routes.
type MCPHandler struct {
	h       *Handler
	limiter *mcpLimiter
	now     func() time.Time
}

func newMCPHandler(h *Handler) *MCPHandler {
	return &MCPHandler{h: h, limiter: newMCPLimiter(120, time.Minute), now: time.Now}
}

// requireSession refuses an API key: approving what an agent asked for, and
// switching the endpoint, are decisions a person makes in a session, or a key
// holding the act key could approve its own actions.
func requireSession(w http.ResponseWriter, r *http.Request) bool {
	if rbac.APIKeyFromContext(r.Context()) != nil {
		response.ForbiddenCode(w, r, ErrMCPSessionRequired)
		return false
	}
	return true
}

// HandleMCP answers one JSON-RPC message. Only an API key may call it: a
// browser session cookie is refused, so no other site can drive it through a
// signed-in operator's browser.
func (m *MCPHandler) HandleMCP(w http.ResponseWriter, r *http.Request) {
	key := rbac.APIKeyFromContext(r.Context())
	if key == nil {
		response.ForbiddenCode(w, r, ErrMCPAPIKeyRequired)
		return
	}
	enabled, err := m.h.svc.IsMCPEnabled(r.Context())
	if err != nil {
		m.h.app.Logger.Error("mcp: reading the switch", "error", err)
	}
	if !enabled {
		response.ErrCode(w, r, http.StatusServiceUnavailable, ErrMCPDisabled)
		return
	}
	user := auth.UserFromContext(r.Context())
	if user == nil {
		response.UnauthorizedCode(w, r, i18n.ErrUnauthorized)
		return
	}
	body, err := io.ReadAll(io.LimitReader(r.Body, maxMCPBody+1))
	if err != nil || len(body) > maxMCPBody {
		writeRPC(w, &RPCResponse{JSONRPC: "2.0", ID: json.RawMessage("null"), Error: &RPCError{Code: rpcParseError, Message: "request body unreadable or too large"}})
		return
	}
	var req RPCRequest
	if err := json.Unmarshal(body, &req); err != nil {
		writeRPC(w, &RPCResponse{JSONRPC: "2.0", ID: json.RawMessage("null"), Error: &RPCError{Code: rpcParseError, Message: "not a single JSON-RPC message"}})
		return
	}
	if !m.limiter.allow(key.KeyID, m.now()) {
		response.ErrCode(w, r, http.StatusTooManyRequests, ErrMCPRateLimited)
		return
	}
	caller := MCPCaller{UserID: user.ID, KeyID: key.KeyID, EnvID: r.URL.Query().Get("env"), Fenced: len(key.EnvironmentIDs) > 0}
	reply := m.h.svc.HandleMCPMessage(r.Context(), caller, req)
	if req.Method == "tools/call" {
		m.auditCall(r, req.Params, reply)
	}
	if reply == nil {
		w.WriteHeader(http.StatusAccepted)
		return
	}
	writeRPC(w, reply)
}

func (m *MCPHandler) auditCall(r *http.Request, params json.RawMessage, reply *RPCResponse) {
	var p struct {
		Name string `json:"name"`
	}
	if json.Unmarshal(params, &p) != nil {
		return
	}
	severity := "info"
	if reply != nil {
		if res, ok := reply.Result.(*MCPCallResult); ok && res != nil && res.IsError {
			severity = "warning"
		}
	}
	m.h.app.AuditLog.Log(r, audit.Entry{
		Action: "ai.mcp.call", Severity: severity, EntityType: "ai_tool", EntityName: p.Name,
		EnvironmentID: r.URL.Query().Get("env"),
	})
}

// HandleMCPGet answers the stream-open GET a Streamable-HTTP client may send;
// this server pushes nothing, so it declines as the transport allows.
func (m *MCPHandler) HandleMCPGet(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Allow", http.MethodPost)
	w.WriteHeader(http.StatusMethodNotAllowed)
}

func writeRPC(w http.ResponseWriter, reply *RPCResponse) {
	w.Header().Set("Content-Type", "application/json")
	if err := json.NewEncoder(w).Encode(reply); err != nil {
		return
	}
}

// HandleGetMCPSettings returns the endpoint switch.
func (m *MCPHandler) HandleGetMCPSettings(w http.ResponseWriter, r *http.Request) {
	enabled, err := m.h.svc.IsMCPEnabled(r.Context())
	if err != nil {
		m.h.app.Logger.Error("mcp: reading the switch", "error", err)
		response.InternalErrorCause(w, r, ErrMCPSettingsFailed, err)
		return
	}
	response.OK(w, MCPSettings{Enabled: enabled})
}

// HandlePutMCPSettings turns the endpoint on or off.
func (m *MCPHandler) HandlePutMCPSettings(w http.ResponseWriter, r *http.Request) {
	if !requireSession(w, r) {
		return
	}
	var in MCPSettings
	if err := response.DecodeBody(r, &in); err != nil {
		response.BadRequestCause(w, r, i18n.ErrInvalidBody, err)
		return
	}
	if err := m.h.svc.SetMCPEnabled(r.Context(), in.Enabled); err != nil {
		m.h.app.Logger.Error("mcp: saving the switch", "error", err)
		response.InternalErrorCause(w, r, ErrMCPSettingsFailed, err)
		return
	}
	state := "off"
	if in.Enabled {
		state = "on"
	}
	m.h.app.AuditLog.Log(r, audit.Entry{
		Action: "ai.mcp.settings", Severity: "warning", EntityType: "settings", EntityName: mcpSettingKey,
		Details: "MCP endpoint turned " + state,
	})
	response.OK(w, in)
}

// HandleListMCPActions lists the caller's held MCP actions.
func (m *MCPHandler) HandleListMCPActions(w http.ResponseWriter, r *http.Request) {
	if !requireSession(w, r) {
		return
	}
	user := auth.UserFromContext(r.Context())
	if user == nil {
		response.UnauthorizedCode(w, r, i18n.ErrUnauthorized)
		return
	}
	actions, err := m.h.svc.PendingMCPActions(r.Context(), user.ID)
	if err != nil {
		m.h.app.Logger.Error("mcp: listing held actions", "error", err)
		response.InternalErrorCause(w, r, ErrMCPActionFailed, err)
		return
	}
	response.OK(w, actions)
}

// HandleApproveMCPAction approves and runs a held action.
func (m *MCPHandler) HandleApproveMCPAction(w http.ResponseWriter, r *http.Request) {
	m.decide(w, r, true)
}

// HandleDenyMCPAction denies a held action.
func (m *MCPHandler) HandleDenyMCPAction(w http.ResponseWriter, r *http.Request) {
	m.decide(w, r, false)
}

func (m *MCPHandler) decide(w http.ResponseWriter, r *http.Request, approve bool) {
	if !requireSession(w, r) {
		return
	}
	user := auth.UserFromContext(r.Context())
	if user == nil {
		response.UnauthorizedCode(w, r, i18n.ErrUnauthorized)
		return
	}
	id := chi.URLParam(r, "id")
	a, err := m.h.svc.DecideMCPAction(r.Context(), id, user.ID, approve)
	switch {
	case errors.Is(err, ErrMCPActionNotWaiting):
		response.ConflictCode(w, r, ErrCodeMCPActionNotWaiting)
		return
	case errors.Is(err, ErrMCPKeyNoLongerAllows):
		response.ForbiddenCode(w, r, ErrCodeMCPKeyNoLongerAllows)
		return
	case err != nil:
		m.h.app.Logger.Error("mcp: deciding a held action", "error", err, "action", id)
		response.InternalErrorCause(w, r, ErrMCPActionFailed, err)
		return
	case a == nil:
		response.NotFoundCode(w, r, ErrMCPActionNotFound)
		return
	}
	action, severity := "ai.mcp.deny", "info"
	if approve {
		action, severity = "ai.mcp.approve", "warning"
	}
	m.h.app.AuditLog.Log(r, audit.Entry{
		Action: action, Severity: severity, EntityType: "ai_action", EntityID: a.ID, EntityName: a.Tool,
		Details: "status " + string(a.Status),
	})
	response.OK(w, a)
}
