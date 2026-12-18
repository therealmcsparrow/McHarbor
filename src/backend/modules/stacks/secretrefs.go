// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package stacks

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strings"

	"github.com/therealmcsparrow/mcharbor/core/audit"
	"github.com/therealmcsparrow/mcharbor/core/i18n"
	"github.com/therealmcsparrow/mcharbor/core/requestid"
	"github.com/therealmcsparrow/mcharbor/core/response"
	"github.com/therealmcsparrow/mcharbor/core/secrets"
	"github.com/therealmcsparrow/mcharbor/internal/closeutil"
)

// secretRefSeedTable is the marker table migration 186 writes; its 'pending' row means the stored
// references of this installation's stacks have not been recorded yet.
const secretRefSeedTable = "stacks_secret_reference_seed"

// referenceApprover is the vault's save-time check for every `${secret:...}`; the vault Service
// satisfies it. A resolver without it keeps the external-only approval below.
type referenceApprover interface {
	ApproveReferences(ctx context.Context, res secrets.ReferenceTarget, fields, stored map[string]string) error
}

// WithPermissionChecker wires the RBAC checks a Service built outside the handler needs: the hook
// settings' workflows.run and a saved vault reference's secrets.use.
func WithPermissionChecker(c PermissionChecker) ServiceOption {
	return func(s *Service) { s.SetPermissionChecker(c) }
}

// authorizeVault gives the Service's own vault c, so a save asks secrets.use of the saver. A test
// resolver is left alone.
func (s *Service) authorizeVault(c PermissionChecker) {
	v, ok := s.resolver.(*secrets.Service)
	if !ok || c == nil {
		return
	}
	authorized := v.WithAuthorizer(c)
	s.resolver = authorized
	if vault, ok := s.vault.(*secrets.Service); ok && vault == v {
		s.vault = authorized
	}
}

// approveReferencesIn checks envVars for a stack whose row may not exist yet: stored is what the
// stack already holds, so an unchanged value never fails a save it did not fail before.
func (s *Service) approveReferencesIn(ctx context.Context, stackID, envID, stackName string, envVars, stored map[string]string, allowList []string) error {
	a, ok := s.resolver.(referenceApprover)
	if !ok {
		return s.approveExternalIn(ctx, stackID, envID, envVars)
	}
	if len(envVars) == 0 {
		return nil
	}
	return a.ApproveReferences(ctx, secrets.ReferenceTarget{
		Type: "stack", ID: stackID, EnvironmentID: envID, StackName: stackName, Name: stackName, AllowList: allowList,
	}, envVars, stored)
}

// writeSecretRefDenied answers a save that references a vault secret the caller may not use, naming
// the variable and the secret, and reports whether it did.
func writeSecretRefDenied(w http.ResponseWriter, r *http.Request, err error) bool {
	var denied *secrets.ReferenceDeniedError
	if !errors.As(err, &denied) {
		return false
	}
	lang := i18n.FromContext(r.Context())
	writeEnvelope(w, http.StatusForbidden, response.APIResponse{
		Success:   false,
		Error:     i18n.Tf(lang, ErrStackSecretReferenceDenied, denied.Field, denied.Name),
		Code:      string(ErrStackSecretReferenceDenied),
		Data:      map[string]string{"variable": denied.Field, "secret": denied.Name},
		RequestID: requestid.From(r.Context()),
	})
	return true
}

// SeedSecretReferences records, once per installation, the vault references stacks already stored
// before saves were checked, so they keep resolving. One audit entry per stack names them.
func (s *Service) SeedSecretReferences(ctx context.Context, logger *audit.Logger) (bool, error) {
	body, ok := s.secretSeedBody(logger)
	if !ok {
		return false, nil
	}
	return secrets.RunReferenceSeedOnce(ctx, s.db, secretRefSeedTable, body)
}

// StartSecretReferenceSeed runs the seed now and keeps retrying in the background until it is done
// on some node; until then deploys do not insist on recorded references. ctx bounds the retries.
func (s *Service) StartSecretReferenceSeed(ctx context.Context, logger *audit.Logger) {
	if body, ok := s.secretSeedBody(logger); ok {
		s.refSeed.Run(ctx, body, func(ctx context.Context, tries int) {
			seedAudit(ctx, logger, audit.Entry{Action: "stack.secret_references_seed_incomplete", Severity: "warning", EntityType: "stack",
				Details: fmt.Sprintf("recording the references stacks stored before the upgrade has not finished after %d tries; stacks saved before it resolve unrecorded references until it does", tries)})
		})
	}
}

// envVarsSavedAt is when the stack's variables were last saved ("" when it has none), which decides
// whether a deploy before the seed finished must already insist on recorded references.
func (s *Service) envVarsSavedAt(ctx context.Context, stackID string) string {
	var at sql.NullString
	if err := s.db.QueryRowContext(ctx,
		"SELECT MAX(updated_at) FROM stack_environment_variables WHERE stack_id = ?", stackID).Scan(&at); err != nil {
		slog.Warn("stacks: reading when the variables were saved failed", "stack", stackID, "error", err)
	}
	return at.String
}

// seedAudit records one upgrade-seed event as mcharbor-upgrade; a failure is logged, never returned.
func seedAudit(ctx context.Context, logger *audit.Logger, e audit.Entry) {
	if logger == nil {
		return
	}
	if err := logger.RecordContext(context.WithoutCancel(ctx), "", "mcharbor-upgrade", e); err != nil {
		slog.Warn("stacks: auditing the secret reference seed failed", "action", e.Action, "error", err)
	}
}

// seedSkipped logs and audits a stack the seed could not record. It stays unrecorded, so once the
// seed is complete its references are refused until someone holding secrets.use saves it once.
func seedSkipped(ctx context.Context, logger *audit.Logger, st seedRow, reason string, err error) {
	slog.Warn("stacks: a stack was skipped by the secret reference seed", "stack", st.name, "reason", reason, "error", err)
	seedAudit(ctx, logger, audit.Entry{Action: "stack.secret_references_seed_skipped", Severity: "warning", EntityType: "stack",
		EntityID: st.id, EntityName: st.name,
		Details: "reason=" + reason + "; its vault references stay unrecorded: save the stack once as someone holding secrets.use"})
}

// secretSeedBody is the seed's work, or false when the resolver cannot record references.
func (s *Service) secretSeedBody(logger *audit.Logger) (func(ctx context.Context) error, bool) {
	recorder, ok := s.resolver.(interface {
		RecordExistingReferences(ctx context.Context, res secrets.ReferenceTarget, fields map[string]string) ([]string, error)
	})
	if !ok {
		return nil, false
	}
	return func(ctx context.Context) error {
		all, err := s.stacksToSeed(ctx)
		if err != nil {
			return err
		}
		// bounded by the stacks of this installation, once. One stack that cannot be read or
		// recorded is skipped, so the seed always finishes and enforcement starts for every stack.
		for _, st := range all {
			vars, err := s.loadEnvVars(ctx, st.id)
			if err != nil {
				seedSkipped(ctx, logger, st, "the stored variables could not be read", err)
				continue
			}
			names, err := recorder.RecordExistingReferences(ctx, secrets.ReferenceTarget{
				Type: "stack", ID: st.id, EnvironmentID: st.env, StackName: st.name, Name: st.name,
			}, vars)
			if err != nil {
				seedSkipped(ctx, logger, st, "recording its references failed", err)
				continue
			}
			if len(names) == 0 {
				continue
			}
			seedAudit(ctx, logger, audit.Entry{
				Action: "stack.secret_references_seeded", Severity: "info", EntityType: "stack", EntityID: st.id, EntityName: st.name,
				Details: "secrets_linked=" + strings.Join(names, ",") + " (recorded once on upgrade from the references the stack already stored)",
			})
		}
		return nil
	}, true
}

// seedRow is one stored stack the upgrade seed reads.
type seedRow struct{ id, name, env string }

// stacksToSeed reads every stack's id, name and environment.
func (s *Service) stacksToSeed(ctx context.Context) ([]seedRow, error) {
	rows, err := s.db.QueryContext(ctx, // No LIMIT: the one-time upgrade seed must reach every stack
		"SELECT id, name, COALESCE(environment_id, '') FROM stacks")
	if err != nil {
		return nil, fmt.Errorf("listing stacks to seed: %w", err)
	}
	defer func() { closeutil.Report(rows.Close(), "rows") }()
	var all []seedRow
	for rows.Next() {
		var r seedRow
		if err := rows.Scan(&r.id, &r.name, &r.env); err != nil {
			return nil, fmt.Errorf("reading a stack to seed: %w", err)
		}
		all = append(all, r)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("listing stacks to seed: %w", err)
	}
	return all, nil
}
