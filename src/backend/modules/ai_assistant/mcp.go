// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package ai_assistant

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"sync"
	"time"

	"github.com/rs/xid"

	"github.com/therealmcsparrow/mcharbor/core/db"
	"github.com/therealmcsparrow/mcharbor/core/rbac"
	ai_tools "github.com/therealmcsparrow/mcharbor/modules/ai_assistant/tools"
)

// mcpConversationPrefix names the per-user conversation an MCP client's actions
// hang off: the action log requires a real conversation row, and a separate one
// keeps the approval list apart from actions waiting inside a chat.
const mcpConversationPrefix = "mcp-"

// mcpConversationID is the conversation of one API key of userID. One per key,
// so a key can read the status of only the actions it proposed itself.
func mcpConversationID(userID, keyID string) string {
	return mcpConversationPrefix + userID + "-" + keyID
}

// mcpKeyOf returns the key a conversation belongs to, or "" when it is not one of
// userID's MCP conversations.
func mcpKeyOf(conversationID, userID string) string {
	prefix := mcpConversationPrefix + userID + "-"
	if !strings.HasPrefix(conversationID, prefix) {
		return ""
	}
	return strings.TrimPrefix(conversationID, prefix)
}

// Bounds on what one user's agents can leave waiting.
const (
	maxPendingMCPActions = 50
	mcpActionTTL         = 24 * time.Hour
)

// ensureMCPConversation creates the key's MCP conversation the first time it is needed.
func (s *Service) ensureMCPConversation(ctx context.Context, userID, keyID string) (string, error) {
	id := mcpConversationID(userID, keyID)
	var found string
	err := s.db.QueryRowContext(ctx, `SELECT id FROM ai_assistant_conversations WHERE id = ?`, id).Scan(&found)
	if err == nil {
		return id, nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return "", fmt.Errorf("reading the MCP conversation: %w", err)
	}
	now := time.Now().UTC().Format(time.RFC3339)
	if _, err := s.db.ExecContext(ctx,
		`INSERT INTO ai_assistant_conversations (id, user_id, title, created_at, updated_at) VALUES (?, ?, 'MCP', ?, ?)`,
		id, userID, now, now); err != nil {
		// A concurrent first call may have created it; that is the row we wanted.
		if s.db.QueryRowContext(ctx, `SELECT id FROM ai_assistant_conversations WHERE id = ?`, id).Scan(&found) == nil {
			return id, nil
		}
		return "", fmt.Errorf("creating the MCP conversation: %w", err)
	}
	return id, nil
}

// mcpSettingKey is the switch in the settings table; a missing row means off.
const mcpSettingKey = "ai_mcp_enabled"

// mcpActionStatusTool lets an agent poll an action it proposed without needing
// the HTTP API: the answer names the status and, once run, the result.
const mcpActionStatusTool = "mcharbor.action_status"

// mcpProtocolVersions are the protocol revisions this server speaks, newest first.
var mcpProtocolVersions = []string{"2025-06-18", "2025-03-26", "2024-11-05"}

// JSON-RPC error codes the endpoint returns.
const (
	rpcParseError     = -32700
	rpcInvalidRequest = -32600
	rpcMethodNotFound = -32601
	rpcInvalidParams  = -32602
)

// RPCRequest is one JSON-RPC 2.0 message from an MCP client.
type RPCRequest struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id,omitempty"`
	Method  string          `json:"method"`
	Params  json.RawMessage `json:"params,omitempty"`
}

// RPCResponse is the reply to an RPCRequest that carried an id.
type RPCResponse struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id"`
	Result  any             `json:"result,omitempty"`
	Error   *RPCError       `json:"error,omitempty"`
}

// RPCError is a JSON-RPC error object.
type RPCError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

// MCPTool is one entry of a tools/list answer.
type MCPTool struct {
	Name        string         `json:"name"`
	Description string         `json:"description"`
	InputSchema map[string]any `json:"inputSchema"`
}

// MCPContent is one block of a tools/call answer; this server only sends text.
type MCPContent struct {
	Type string `json:"type"`
	Text string `json:"text"`
}

// MCPCallResult is a tools/call answer; IsError marks a tool failure the agent
// should read, as opposed to a protocol error.
type MCPCallResult struct {
	Content []MCPContent `json:"content"`
	IsError bool         `json:"isError"`
}

// MCPCaller is who an MCP request acts as: the API key, its user and, when the
// client's URL named one with ?env=, the environment its tools are pinned to.
type MCPCaller struct {
	UserID string
	KeyID  string
	EnvID  string
	// Fenced is true when the key is limited to some environments, so a call
	// that names no environment cannot fall back to the owner's global grants.
	Fenced bool
}

// errMCPEnvConflict and errMCPEnvRequired keep a tool inside the environment the
// key was authorised for: tools read their own env_id argument, so it must agree.
var (
	errMCPEnvConflict = errors.New("the env_id argument names another environment than the endpoint's ?env=")
	errMCPEnvRequired = errors.New("this key is limited to some environments; name one with ?env= or env_id")
)

// mcpEnv settles the one environment a call runs in and authorises against.
func mcpEnv(caller MCPCaller, args json.RawMessage) (string, error) {
	var a struct {
		EnvID string `json:"env_id"`
	}
	if json.Unmarshal(args, &a) != nil {
		a.EnvID = ""
	}
	argEnv := strings.TrimSpace(a.EnvID)
	switch {
	case caller.EnvID != "" && argEnv != "" && argEnv != caller.EnvID:
		return "", errMCPEnvConflict
	case caller.EnvID != "":
		return caller.EnvID, nil
	case argEnv != "":
		return argEnv, nil
	case caller.Fenced:
		return "", errMCPEnvRequired
	default:
		return "", nil
	}
}

// IsMCPEnabled reads the endpoint switch.
func (s *Service) IsMCPEnabled(ctx context.Context) (bool, error) {
	var value string
	err := s.db.QueryRowContext(ctx, `SELECT value FROM settings WHERE key = ?`, mcpSettingKey).Scan(&value)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("reading the MCP switch: %w", err)
	}
	return value == "true", nil
}

// SetMCPEnabled writes the endpoint switch.
func (s *Service) SetMCPEnabled(ctx context.Context, enabled bool) error {
	value := "false"
	if enabled {
		value = "true"
	}
	now := time.Now().UTC().Format(time.RFC3339)
	if _, err := s.db.ExecContext(ctx,
		`INSERT INTO settings (id, category, key, value, created_at, updated_at)
		 VALUES (?, 'ai_assistant', ?, ?, ?, ?)
		 ON CONFLICT(key) DO UPDATE SET value = excluded.value, updated_at = excluded.updated_at`,
		xid.New().String(), mcpSettingKey, value, now, now); err != nil {
		return fmt.Errorf("saving the MCP switch: %w", err)
	}
	return nil
}

// HandleMCPMessage answers one JSON-RPC message. A notification (no id) gets
// no response, which the HTTP layer turns into 202 Accepted.
func (s *Service) HandleMCPMessage(ctx context.Context, caller MCPCaller, req RPCRequest) *RPCResponse {
	if len(req.ID) == 0 || string(req.ID) == "null" {
		return nil
	}
	reply := &RPCResponse{JSONRPC: "2.0", ID: req.ID}
	if !validRPCID(req.ID) {
		reply.ID = json.RawMessage("null")
		reply.Error = &RPCError{Code: rpcInvalidRequest, Message: "the id must be a string or a number"}
		return reply
	}
	if req.JSONRPC != "2.0" || req.Method == "" {
		reply.Error = &RPCError{Code: rpcInvalidRequest, Message: "not a JSON-RPC 2.0 request"}
		return reply
	}
	switch req.Method {
	case "initialize":
		reply.Result = s.mcpInitialize(req.Params)
	case "ping":
		reply.Result = map[string]any{}
	case "tools/list":
		reply.Result = map[string]any{"tools": s.mcpTools(ctx, caller)}
	case "tools/call":
		result, rpcErr := s.mcpCall(ctx, caller, req.Params)
		reply.Result, reply.Error = result, rpcErr
	default:
		reply.Error = &RPCError{Code: rpcMethodNotFound, Message: "method not supported: " + req.Method}
	}
	if reply.Error != nil {
		reply.Result = nil
	}
	return reply
}

// validRPCID accepts the id shapes JSON-RPC allows: a string or a number.
func validRPCID(id json.RawMessage) bool {
	trimmed := strings.TrimSpace(string(id))
	if trimmed == "" || len(trimmed) > 256 {
		return false
	}
	var v any
	if json.Unmarshal(id, &v) != nil {
		return false
	}
	switch v.(type) {
	case string, float64:
		return true
	default:
		return false
	}
}

func (s *Service) mcpInitialize(params json.RawMessage) map[string]any {
	var p struct {
		ProtocolVersion string `json:"protocolVersion"`
	}
	version := mcpProtocolVersions[0]
	if json.Unmarshal(params, &p) == nil {
		for _, v := range mcpProtocolVersions {
			if v == p.ProtocolVersion {
				version = v
			}
		}
	}
	return map[string]any{
		"protocolVersion": version,
		"capabilities":    map[string]any{"tools": map[string]any{"listChanged": false}},
		"serverInfo":      map[string]any{"name": "mcharbor", "version": "1"},
		"instructions": "Tools read and change this McHarbor instance. Tools that change something are " +
			"held for a person to approve in McHarbor; poll them with " + mcpActionStatusTool + ".",
	}
}

// mcpTools lists the tools the key may call right now, plus the status tool.
func (s *Service) mcpTools(ctx context.Context, caller MCPCaller) []MCPTool {
	catalog := ai_tools.CatalogFor(ctx, s.actionAuthorizer(), caller.UserID, caller.EnvID)
	out := make([]MCPTool, 0, len(catalog)+1)
	for _, d := range catalog {
		schema := d.InputSchema
		if schema == nil {
			schema = map[string]any{"type": "object"}
		}
		desc := d.Description
		if t, ok := ai_tools.Get(d.Name); ok && (t.RequiresConsent || !t.ReadOnly) {
			desc += " (Held for approval in McHarbor before it runs.)"
		}
		out = append(out, MCPTool{Name: d.Name, Description: desc, InputSchema: schema})
	}
	out = append(out, MCPTool{
		Name:        mcpActionStatusTool,
		Description: "Status and, once it has run, the result of an action this key proposed.",
		InputSchema: map[string]any{
			"type":       "object",
			"properties": map[string]any{"id": map[string]any{"type": "string", "description": "The action id a held tool call returned."}},
			"required":   []string{"id"},
		},
	})
	return out
}

func (s *Service) mcpCall(ctx context.Context, caller MCPCaller, params json.RawMessage) (*MCPCallResult, *RPCError) {
	var p struct {
		Name      string          `json:"name"`
		Arguments json.RawMessage `json:"arguments"`
	}
	if err := json.Unmarshal(params, &p); err != nil || strings.TrimSpace(p.Name) == "" {
		return nil, &RPCError{Code: rpcInvalidParams, Message: "tools/call needs a name"}
	}
	args := p.Arguments
	if len(args) == 0 || string(args) == "null" {
		args = json.RawMessage(`{}`)
	}
	if p.Name == mcpActionStatusTool {
		return s.mcpActionStatus(ctx, caller, args), nil
	}
	tool, ok := ai_tools.Get(p.Name)
	if !ok {
		return nil, &RPCError{Code: rpcInvalidParams, Message: "unknown tool: " + p.Name}
	}
	envID, err := mcpEnv(caller, args)
	if err != nil {
		return textResult(err.Error(), true), nil
	}
	if callErr := tool.Authorize(ctx, s.actionAuthorizer(), caller.UserID, envID); callErr != nil {
		return textResult(callErr.Message, true), nil
	}
	if tool.RequiresConsent || !tool.ReadOnly {
		waiting, err := s.PendingMCPActions(ctx, caller.UserID)
		if err != nil || len(waiting) >= maxPendingMCPActions {
			return textResult("too many actions are already waiting for approval; ask for them to be decided first", true), nil
		}
		conversation, err := s.ensureMCPConversation(ctx, caller.UserID, caller.KeyID)
		if err != nil {
			s.logMCP("mcp: preparing the conversation", err)
			return textResult("could not prepare the action", true), nil
		}
		action, err := s.PreviewAction(ctx, ActionPreviewRequest{
			ConversationID: conversation, Tool: p.Name, Arguments: args,
			Scope: ActionScope{UserID: caller.UserID, EnvID: envID, ConversationID: conversation},
		})
		if err != nil {
			s.logMCP("mcp: preparing an action", err)
			return textResult("could not prepare the action", true), nil
		}
		if action.Status == ActionFailed {
			return textResult("the action was refused before approval: "+action.Error, true), nil
		}
		return textResult(fmt.Sprintf("Held for approval as action %s. A person approves or denies it in McHarbor "+
			"under Settings, AI, MCP; poll it with %s.\nPlan: %s", action.ID, mcpActionStatusTool, action.PlanJSON), false), nil
	}
	res, callErr := ai_tools.Call(ctx, s.actionAuthorizer(), nil, ai_tools.GetCache(), ai_tools.CallRequest{
		Name: p.Name, Arguments: args,
		Scope: ai_tools.Scope{UserID: caller.UserID, EnvID: envID},
	})
	if callErr != nil {
		return textResult(callErr.Message, true), nil
	}
	encoded, err := json.Marshal(res.Data)
	if err != nil {
		return textResult("could not encode the result", true), nil
	}
	return textResult(string(encoded), false), nil
}

func (s *Service) mcpActionStatus(ctx context.Context, caller MCPCaller, args json.RawMessage) *MCPCallResult {
	var p struct {
		ID string `json:"id"`
	}
	if json.Unmarshal(args, &p) != nil || p.ID == "" {
		return textResult("id is required", true)
	}
	a, err := s.getAction(ctx, p.ID)
	if err != nil || a == nil || a.UserID != caller.UserID || a.ConversationID != mcpConversationID(caller.UserID, caller.KeyID) {
		return textResult("no such action", true)
	}
	out, err := json.Marshal(map[string]any{"id": a.ID, "tool": a.Tool, "status": a.Status, "result": json.RawMessage(nonEmptyJSON(a.ResultJSON)), "error": a.Error})
	if err != nil {
		return textResult("could not encode the action", true)
	}
	return textResult(string(out), false)
}

func nonEmptyJSON(s string) string {
	if strings.TrimSpace(s) == "" {
		return "null"
	}
	return s
}

func textResult(text string, isError bool) *MCPCallResult {
	return &MCPCallResult{Content: []MCPContent{{Type: "text", Text: text}}, IsError: isError}
}

// PendingMCPActions lists the actions userID's MCP keys proposed that still wait
// for approval, newest first; one older than mcpActionTTL is no longer offered.
func (s *Service) PendingMCPActions(ctx context.Context, userID string) ([]Action, error) {
	ids, err := s.pendingMCPActionIDs(ctx, userID)
	if err != nil {
		return nil, err
	}
	out := []Action{}
	for _, id := range ids { // bounded by the LIMIT above
		a, err := s.getAction(ctx, id)
		if err != nil {
			return nil, err
		}
		if a != nil {
			out = append(out, *a)
		}
	}
	return out, nil
}

// pendingMCPActionIDs reads the ids first and closes the rows, so getAction can
// use the connection afterwards.
func (s *Service) pendingMCPActionIDs(ctx context.Context, userID string) ([]string, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT id FROM ai_assistant_action_log
		 WHERE user_id = ? AND status = ? AND conversation_id LIKE ? AND executed_at >= ?
		 ORDER BY executed_at DESC LIMIT 200`,
		userID, string(ActionPending), mcpConversationPrefix+userID+"-%",
		time.Now().UTC().Add(-mcpActionTTL).Format(time.RFC3339))
	if err != nil {
		return nil, fmt.Errorf("listing held MCP actions: %w", err)
	}
	defer func() {
		if err := rows.Close(); err != nil {
			slog.Debug("closing rows failed", "error", err)
		}
	}()
	var ids []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, fmt.Errorf("scanning held MCP action: %w", err)
		}
		ids = append(ids, id)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterating held MCP actions: %w", err)
	}
	return ids, nil
}

func (s *Service) logMCP(msg string, err error) {
	if s.log != nil {
		s.log.Warn(msg, "error", err)
	}
}

// ErrMCPActionNotWaiting is an approve or deny on an action already decided.
var ErrMCPActionNotWaiting = errors.New("the action is no longer waiting for approval")

// ErrMCPKeyNoLongerAllows is an approval the proposing key could not make today:
// the key was revoked, or no longer holds the tool's permissions in that environment.
var ErrMCPKeyNoLongerAllows = errors.New("the API key that proposed this action no longer allows it")

// DecideMCPAction approves and runs, or denies, a held MCP action of userID. The
// decision is one conditional UPDATE, so two approvals cannot both run it, and
// an approval re-checks the tool against the proposing key and environment, so
// a person's wider session never runs more than the key was allowed to ask for.
func (s *Service) DecideMCPAction(ctx context.Context, id, userID string, approve bool) (*Action, error) {
	a, err := s.getAction(ctx, id)
	if err != nil {
		return nil, err
	}
	if a == nil || a.UserID != userID {
		return nil, nil
	}
	keyID := mcpKeyOf(a.ConversationID, userID)
	if keyID == "" {
		return nil, nil
	}
	if a.Status != ActionPending {
		return nil, ErrMCPActionNotWaiting
	}
	if time.Since(a.ExecutedAt) > mcpActionTTL {
		if err := s.transitionAction(ctx, id, ActionPending, ActionExpired); err != nil && !errors.Is(err, ErrMCPActionNotWaiting) {
			return nil, err
		}
		return nil, ErrMCPActionNotWaiting
	}
	if !approve {
		if err := s.transitionAction(ctx, id, ActionPending, ActionDenied); err != nil {
			return nil, err
		}
		return s.getAction(ctx, id)
	}
	if err := s.checkKeyStillAllows(ctx, a, keyID, userID); err != nil {
		return nil, err
	}
	if err := s.transitionAction(ctx, id, ActionPending, ActionApproved); err != nil {
		return nil, err
	}
	return s.ExecuteAction(ctx, id, userID)
}

func (s *Service) checkKeyStillAllows(ctx context.Context, a *Action, keyID, userID string) error {
	principal, owner, err := rbac.LoadActiveAPIKeyPrincipal(ctx, s.db, keyID)
	if errors.Is(err, rbac.ErrAPIKeyUnusable) || (err == nil && owner != userID) {
		return ErrMCPKeyNoLongerAllows
	}
	if err != nil {
		return err
	}
	tool, ok := ai_tools.Get(a.Tool)
	if !ok {
		return ErrMCPKeyNoLongerAllows
	}
	envID := planEnvID(a.PlanJSON)
	if envID == "" && len(principal.EnvironmentIDs) > 0 {
		return ErrMCPKeyNoLongerAllows
	}
	if callErr := tool.Authorize(rbac.WithAPIKey(ctx, principal), s.actionAuthorizer(), userID, envID); callErr != nil {
		return ErrMCPKeyNoLongerAllows
	}
	return nil
}

// transitionAction moves an action from one status to another only if it is still
// in the first, which is what makes two concurrent decisions safe.
func (s *Service) transitionAction(ctx context.Context, id string, from, to ActionStatus) error {
	res, err := s.db.ExecContext(ctx,
		`UPDATE ai_assistant_action_log SET status = ?, consent_at = ? WHERE id = ? AND status = ?`,
		string(to), time.Now().UTC().Format(time.RFC3339), id, string(from))
	if err != nil {
		return fmt.Errorf("deciding action %s: %w", id, err)
	}
	if db.RowsAffected(res) != 1 {
		return ErrMCPActionNotWaiting
	}
	return nil
}

// mcpLimiter allows a fixed number of tools/call per key per minute.
type mcpLimiter struct {
	mu     sync.Mutex
	limit  int
	window time.Duration
	hits   map[string][]time.Time
}

func newMCPLimiter(limit int, window time.Duration) *mcpLimiter {
	return &mcpLimiter{limit: limit, window: window, hits: map[string][]time.Time{}}
}

// allow records one call for key and reports whether it is within the limit.
func (l *mcpLimiter) allow(key string, now time.Time) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	cutoff := now.Add(-l.window)
	kept := l.hits[key][:0]
	for _, t := range l.hits[key] {
		if t.After(cutoff) {
			kept = append(kept, t)
		}
	}
	if len(kept) >= l.limit {
		l.hits[key] = kept
		return false
	}
	l.hits[key] = append(kept, now)
	return true
}
