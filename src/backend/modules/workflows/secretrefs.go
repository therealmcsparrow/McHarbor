// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package workflows

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"sort"
	"strings"

	"github.com/therealmcsparrow/mcharbor/core/audit"
	"github.com/therealmcsparrow/mcharbor/core/i18n"
	"github.com/therealmcsparrow/mcharbor/core/requestid"
	"github.com/therealmcsparrow/mcharbor/core/response"
	"github.com/therealmcsparrow/mcharbor/core/secrets"
	"github.com/therealmcsparrow/mcharbor/internal/closeutil"
)

// secretRefSeedTable is the marker table migration 186 writes; its 'pending' row means the stored
// references of this installation's workflow nodes have not been recorded yet.
const secretRefSeedTable = "workflows_secret_reference_seed"

// ErrWorkflowSecretReferenceDenied refuses a save whose node field references a vault secret the
// caller may not use; the message names the field and the secret (Tf arguments, in that order).
const ErrWorkflowSecretReferenceDenied i18n.MsgCode = "err.workflow.secret_reference_denied" //nolint:gosec // G101: an i18n message code, not a credential

// secretRefMessages holds the six translations of the code above.
var secretRefMessages = i18n.Messages{
	i18n.EN: { //nolint:gosec // G101: message text keyed by a workflow code, not a credential
		ErrWorkflowSecretReferenceDenied: "The node field %s refers to the vault secret %s, which does not exist here or which you may not use; saving a new reference needs the secrets.use permission on that secret",
	},
	i18n.NL: { //nolint:gosec // G101: message text keyed by a workflow code, not a credential
		ErrWorkflowSecretReferenceDenied: "Het knooppuntveld %s verwijst naar het kluisgeheim %s, dat hier niet bestaat of dat je niet mag gebruiken; een nieuwe verwijzing opslaan vraagt het recht secrets.use op dat geheim",
	},
	i18n.DE: { //nolint:gosec // G101: message text keyed by a workflow code, not a credential
		ErrWorkflowSecretReferenceDenied: "Das Knotenfeld %s verweist auf das Tresor-Secret %s, das hier nicht existiert oder das Sie nicht verwenden dürfen; das Speichern eines neuen Verweises erfordert das Recht secrets.use für dieses Secret",
	},
	i18n.ES: { //nolint:gosec // G101: message text keyed by a workflow code, not a credential
		ErrWorkflowSecretReferenceDenied: "El campo de nodo %s hace referencia al secreto de la bóveda %s, que no existe aquí o que no puede usar; guardar una referencia nueva requiere el permiso secrets.use sobre ese secreto",
	},
	i18n.FR: { //nolint:gosec // G101: message text keyed by a workflow code, not a credential
		ErrWorkflowSecretReferenceDenied: "Le champ de nœud %s fait référence au secret du coffre %s, qui n'existe pas ici ou que vous ne pouvez pas utiliser ; enregistrer une nouvelle référence demande la permission secrets.use sur ce secret",
	},
	i18n.PT: { //nolint:gosec // G101: message text keyed by a workflow code, not a credential
		ErrWorkflowSecretReferenceDenied: "O campo de nó %s faz referência ao segredo do cofre %s, que não existe aqui ou que você não pode usar; salvar uma nova referência exige a permissão secrets.use sobre esse segredo",
	},
}

func init() {
	if err := i18n.ModuleMessages.RegisterModule("workflows-secret-refs", secretRefMessages); err != nil {
		panic(err) // panic-ok: a code two owners claim, or one missing a language, must abort start-up
	}
}

// nodeResourceID is the resource a node's references are recorded and resolved under.
func nodeResourceID(workflowID, nodeID string) string { return workflowID + "/" + nodeID }

// referenceApprover is the vault's save-time check; *secrets.Service satisfies it.
type referenceApprover interface {
	ApproveReferences(ctx context.Context, res secrets.ReferenceTarget, fields, stored map[string]string) error
}

// referenceRecorder is the vault's upgrade-seed half; *secrets.Service satisfies it.
type referenceRecorder interface {
	RecordExistingReferences(ctx context.Context, res secrets.ReferenceTarget, fields map[string]string) ([]string, error)
}

// SetSecretAuthorizer gives the Service's own vault the RBAC service, so saving a node reference
// asks secrets.use of the saver. A resolver set by a test is left alone.
func (s *Service) SetSecretAuthorizer(a secrets.Authorizer) {
	if v, ok := s.secretResolver.(*secrets.Service); ok && a != nil {
		s.secretResolver = v.WithAuthorizer(a)
	}
}

// nodeFields flattens a node's config into the field names the resolver records under: nested keys
// joined by dots, a list's strings sharing its field.
func nodeFields(config map[string]interface{}) map[string]string {
	parts := map[string][]string{}
	var walk func(value interface{}, field string)
	walk = func(value interface{}, field string) {
		switch typed := value.(type) {
		case string:
			parts[field] = append(parts[field], typed)
		case map[string]interface{}:
			for key, nested := range typed {
				f := key
				if field != "" {
					f = field + "." + key
				}
				walk(nested, f)
			}
		case []interface{}:
			for _, nested := range typed {
				walk(nested, field)
			}
		}
	}
	walk(config, "")
	out := make(map[string]string, len(parts))
	for f, vals := range parts {
		out[f] = strings.Join(vals, "\n")
	}
	return out
}

// canvasNodes reads a canvas's nodes; an unreadable canvas has none to check.
func canvasNodes(canvas string) map[string]CanvasNode {
	nodes, err := parseCanvas(canvas)
	if err != nil {
		return nil
	}
	return nodes
}

// parseCanvas reads a canvas's nodes by id, and says when the canvas is not valid JSON.
func parseCanvas(canvas string) (map[string]CanvasNode, error) {
	var data CanvasData
	if strings.TrimSpace(canvas) == "" {
		return map[string]CanvasNode{}, nil
	}
	if err := json.Unmarshal([]byte(canvas), &data); err != nil {
		return nil, fmt.Errorf("decoding the workflow canvas: %w", err)
	}
	out := make(map[string]CanvasNode, len(data.Nodes))
	for _, n := range data.Nodes {
		out[n.ID] = n
	}
	return out, nil
}

// nodeEnvironment is the node's own "environment" setting, which a run resolves in. "" means the
// run's fallback environment decides, so the save covers every environment's secret of the name.
func nodeEnvironment(n CanvasNode) string {
	env, _ := n.Config["environment"].(string)
	return env
}

// approveCanvasReferences checks every node reference in canvas for workflowID as the person saving;
// previous is the stored canvas ("" for a new workflow), whose unchanged values never fail a save.
func (s *Service) approveCanvasReferences(ctx context.Context, workflowID, canvas, previous string) error {
	a, ok := s.secretResolver.(referenceApprover)
	if !ok {
		return nil
	}
	nodes := canvasNodes(canvas)
	old := canvasNodes(previous)
	ids := make([]string, 0, len(nodes))
	for id := range nodes {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	for _, id := range ids {
		n := nodes[id]
		if !nodeHasReference(n.Config) {
			continue
		}
		env := nodeEnvironment(n)
		var stored map[string]string
		if prev, had := old[id]; had && nodeEnvironment(prev) == env {
			stored = nodeFields(prev.Config)
		}
		if err := a.ApproveReferences(ctx, secrets.ReferenceTarget{
			Type: "workflow", ID: nodeResourceID(workflowID, id), EnvironmentID: env, Name: nodeResourceID(workflowID, id),
			// A node with no environment runs in the trigger's or the caller's, as the run decides.
			AnyEnvironment: env == "",
		}, nodeFields(n.Config), stored); err != nil {
			return err
		}
	}
	return nil
}

// nodeHasReference reports any `${secret:...}` in a node's config, an escaped one included: the save
// gates every form ReferencesIn sees, which is broader than what the resolver substitutes.
func nodeHasReference(config map[string]interface{}) bool {
	for _, v := range nodeFields(config) {
		if len(secrets.ReferencesIn(v)) > 0 {
			return true
		}
	}
	return false
}

// writeSecretRefDenied answers a refused node reference with 403, naming the field and the secret,
// and reports whether it did.
func writeSecretRefDenied(w http.ResponseWriter, r *http.Request, err error) bool {
	var denied *secrets.ReferenceDeniedError
	if !errors.As(err, &denied) {
		return false
	}
	lang := i18n.FromContext(r.Context())
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusForbidden)
	if encErr := json.NewEncoder(w).Encode(response.APIResponse{
		Success:   false,
		Error:     i18n.Tf(lang, ErrWorkflowSecretReferenceDenied, denied.Field, denied.Name),
		Code:      string(ErrWorkflowSecretReferenceDenied),
		Data:      map[string]string{"variable": denied.Field, "secret": denied.Name},
		RequestID: requestid.From(r.Context()),
		Version:   response.EnvelopeVersion,
	}); encErr != nil {
		slog.Debug("workflows: writing a response failed", "error", encErr)
	}
	return true
}

// SeedSecretReferences records, once per installation, the vault references workflow nodes already
// stored before saves were checked, under the `<workflowID>/<nodeID>` resource, and drops the rows
// the old node-id-only key wrote. One audit entry per workflow names what it recorded.
func (s *Service) SeedSecretReferences(ctx context.Context, logger *audit.Logger) (bool, error) {
	body, ok := s.secretSeedBody(logger)
	if !ok {
		return false, nil
	}
	return secrets.RunReferenceSeedOnce(ctx, s.db, secretRefSeedTable, body)
}

// StartSecretReferenceSeed runs the seed now and keeps retrying in the background until it is done
// on some node; until then runs do not insist on recorded references. ctx bounds the retries.
func (s *Service) StartSecretReferenceSeed(ctx context.Context, logger *audit.Logger) {
	if body, ok := s.secretSeedBody(logger); ok {
		s.refSeed.Run(ctx, body, func(ctx context.Context, tries int) {
			workflowSeedAudit(ctx, logger, audit.Entry{Action: "workflow.secret_references_seed_incomplete", Severity: "warning", EntityType: "workflow",
				Details: fmt.Sprintf("recording the references workflow nodes stored before the upgrade has not finished after %d tries; workflows saved before it resolve unrecorded references until it does", tries)})
		})
	}
}

// workflowSeedAudit records one upgrade-seed event as mcharbor-upgrade; a failure is logged only.
func workflowSeedAudit(ctx context.Context, logger *audit.Logger, e audit.Entry) {
	if logger == nil {
		return
	}
	if err := logger.RecordContext(context.WithoutCancel(ctx), "", "mcharbor-upgrade", e); err != nil {
		slog.Warn("workflows: auditing the secret reference seed failed", "action", e.Action, "error", err)
	}
}

// workflowSeedSkipped logs and audits a workflow (or one node, when nodeID is set) the seed could not
// record; it stays unrecorded, so its references are refused once the seed is complete.
func workflowSeedSkipped(ctx context.Context, logger *audit.Logger, wf seedRow, nodeID, reason string, err error) {
	slog.Warn("workflows: skipped by the secret reference seed", "workflow", wf.id, "node", nodeID, "reason", reason, "error", err)
	if nodeID != "" {
		reason = "node " + nodeID + ": " + reason
	}
	workflowSeedAudit(ctx, logger, audit.Entry{Action: "workflow.secret_references_seed_skipped", Severity: "warning", EntityType: "workflow",
		EntityID: wf.id, EntityName: wf.name,
		Details: "reason=" + reason + "; its vault references stay unrecorded: save the workflow once as someone holding secrets.use"})
}

// workflowCreatedAt is when the workflow was created, "" when it cannot be read.
func (s *Service) workflowCreatedAt(ctx context.Context, id string) string {
	var at sql.NullString
	if s.db == nil {
		return ""
	}
	if err := s.db.QueryRowContext(ctx, "SELECT created_at FROM workflows WHERE id = ? LIMIT 1", id).Scan(&at); err != nil && !errors.Is(err, sql.ErrNoRows) {
		slog.Warn("workflows: reading when the workflow was created failed", "workflow", id, "error", err)
	}
	return at.String
}

// secretSeedBody is the seed's work, or false when the resolver cannot record references.
func (s *Service) secretSeedBody(logger *audit.Logger) (func(ctx context.Context) error, bool) {
	recorder, ok := s.secretResolver.(referenceRecorder)
	if !ok {
		return nil, false
	}
	return func(ctx context.Context) error {
		all, err := s.workflowsToSeed(ctx)
		if err != nil {
			return err
		}
		// bounded by the workflows of this installation, once
		for _, wf := range all {
			if wf.nullCanvas {
				workflowSeedSkipped(ctx, logger, wf, "", "the stored canvas is empty (NULL)", errors.New("canvas_data is NULL"))
				continue
			}
			canvas, err := s.decryptWorkflowField(wf.canvas, "canvas data") //nolint:contextcheck // decryption takes no context; ctx bounds only the queries
			if err != nil {
				workflowSeedSkipped(ctx, logger, wf, "", "the stored canvas could not be read", err)
				continue
			}
			nodes, err := parseCanvas(canvas)
			if err != nil {
				workflowSeedSkipped(ctx, logger, wf, "", "the stored canvas is not valid JSON", err)
				continue
			}
			var names []string
			// bounded by the nodes of one canvas. A node that cannot be recorded is skipped, so the
			// seed always finishes; it stays unrecorded and needs one save by someone with secrets.use.
			for id, n := range nodes {
				recorded, err := recorder.RecordExistingReferences(ctx, secrets.ReferenceTarget{
					Type: "workflow", ID: nodeResourceID(wf.id, id), EnvironmentID: nodeEnvironment(n), Name: nodeResourceID(wf.id, id),
					AnyEnvironment: nodeEnvironment(n) == "",
				}, nodeFields(n.Config))
				if err != nil {
					workflowSeedSkipped(ctx, logger, wf, id, "recording its references failed", err)
					continue
				}
				for _, r := range recorded {
					names = append(names, id+":"+r)
				}
			}
			if len(names) == 0 {
				continue
			}
			sort.Strings(names)
			workflowSeedAudit(ctx, logger, audit.Entry{
				Action: "workflow.secret_references_seeded", Severity: "info", EntityType: "workflow", EntityID: wf.id, EntityName: wf.name,
				Details: "secrets_linked=" + strings.Join(names, ",") + " (recorded once on upgrade from the references the workflow already stored)",
			})
		}
		// The node-id-only rows could name another workflow's node; the seed above replaced them.
		if _, err := s.db.ExecContext(ctx,
			"DELETE FROM secret_references WHERE resource_type = 'workflow' AND resource_id NOT LIKE '%/%'"); err != nil {
			return fmt.Errorf("dropping the old workflow secret references: %w", err)
		}
		return nil
	}, true
}

// seedRow is one stored workflow the upgrade seed reads; nullCanvas is a canvas_data of NULL.
type seedRow struct {
	id, name, canvas string
	nullCanvas       bool
}

// workflowsToSeed reads every workflow's id, name and stored canvas.
func (s *Service) workflowsToSeed(ctx context.Context) ([]seedRow, error) {
	rows, err := s.db.QueryContext(ctx, // No LIMIT: the one-time upgrade seed must reach every workflow
		"SELECT id, name, canvas_data FROM workflows")
	if err != nil {
		return nil, fmt.Errorf("listing workflows to seed: %w", err)
	}
	defer func() { closeutil.Report(rows.Close(), "rows") }()
	var all []seedRow
	for rows.Next() {
		var r seedRow
		var canvas sql.NullString
		if err := rows.Scan(&r.id, &r.name, &canvas); err != nil {
			return nil, fmt.Errorf("reading a workflow to seed: %w", err)
		}
		r.canvas, r.nullCanvas = canvas.String, !canvas.Valid
		all = append(all, r)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("listing workflows to seed: %w", err)
	}
	return all, nil
}
