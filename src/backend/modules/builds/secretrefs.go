// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package builds

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"strings"

	"github.com/therealmcsparrow/mcharbor/core/audit"
	"github.com/therealmcsparrow/mcharbor/core/i18n"
	"github.com/therealmcsparrow/mcharbor/core/requestid"
	"github.com/therealmcsparrow/mcharbor/core/response"
	"github.com/therealmcsparrow/mcharbor/core/secrets"
)

// secretRefSeedTable is the marker table migration 186 writes; its 'pending' row means the stored
// references of this installation's build definitions have not been recorded yet.
const secretRefSeedTable = "builds_secret_reference_seed"

// ErrBuildSecretReferenceDenied refuses a definition whose field references a vault secret the
// caller may not use; the message names the field and the secret (Tf arguments, in that order).
const ErrBuildSecretReferenceDenied i18n.MsgCode = "err.build.secret_reference_denied"

// secretRefMessages holds the six translations of the code above.
var secretRefMessages = i18n.Messages{
	i18n.EN: { //nolint:gosec // G101: message text keyed by a build code, not a credential
		ErrBuildSecretReferenceDenied: "The field %s refers to the vault secret %s, which does not exist here or which you may not use; saving a new reference needs the secrets.use permission on that secret",
	},
	i18n.NL: { //nolint:gosec // G101: message text keyed by a build code, not a credential
		ErrBuildSecretReferenceDenied: "Het veld %s verwijst naar het kluisgeheim %s, dat hier niet bestaat of dat je niet mag gebruiken; een nieuwe verwijzing opslaan vraagt het recht secrets.use op dat geheim",
	},
	i18n.DE: { //nolint:gosec // G101: message text keyed by a build code, not a credential
		ErrBuildSecretReferenceDenied: "Das Feld %s verweist auf das Tresor-Secret %s, das hier nicht existiert oder das Sie nicht verwenden dürfen; das Speichern eines neuen Verweises erfordert das Recht secrets.use für dieses Secret",
	},
	i18n.ES: { //nolint:gosec // G101: message text keyed by a build code, not a credential
		ErrBuildSecretReferenceDenied: "El campo %s hace referencia al secreto de la bóveda %s, que no existe aquí o que no puede usar; guardar una referencia nueva requiere el permiso secrets.use sobre ese secreto",
	},
	i18n.FR: { //nolint:gosec // G101: message text keyed by a build code, not a credential
		ErrBuildSecretReferenceDenied: "Le champ %s fait référence au secret du coffre %s, qui n'existe pas ici ou que vous ne pouvez pas utiliser ; enregistrer une nouvelle référence demande la permission secrets.use sur ce secret",
	},
	i18n.PT: { //nolint:gosec // G101: message text keyed by a build code, not a credential
		ErrBuildSecretReferenceDenied: "O campo %s faz referência ao segredo do cofre %s, que não existe aqui ou que você não pode usar; salvar uma nova referência exige a permissão secrets.use sobre esse segredo",
	},
}

func init() {
	if err := i18n.ModuleMessages.RegisterModule("builds-secret-refs", secretRefMessages); err != nil {
		panic(err) // panic-ok: a code two owners claim, or one missing a language, must abort start-up
	}
}

// writeSecretRefDenied answers a refused reference with 403, naming the field and the secret.
func writeSecretRefDenied(w http.ResponseWriter, r *http.Request, denied *secrets.ReferenceDeniedError) {
	lang := i18n.FromContext(r.Context())
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusForbidden)
	if err := json.NewEncoder(w).Encode(response.APIResponse{
		Success:   false,
		Error:     i18n.Tf(lang, ErrBuildSecretReferenceDenied, denied.Field, denied.Name),
		Code:      string(ErrBuildSecretReferenceDenied),
		Data:      map[string]string{"variable": denied.Field, "secret": denied.Name},
		RequestID: requestid.From(r.Context()),
		Version:   response.EnvelopeVersion,
	}); err != nil {
		slog.Debug("builds: writing a response failed", "error", err)
	}
}

// referenceRecorder is the vault's upgrade-seed half; *secrets.Service satisfies it.
type referenceRecorder interface {
	RecordExistingReferences(ctx context.Context, res secrets.ReferenceTarget, fields map[string]string) ([]string, error)
}

// SeedSecretReferences records, once per installation, the vault references definitions already
// stored before saves were checked, so their builds keep resolving. One audit entry per definition.
func (s *Service) SeedSecretReferences(ctx context.Context, logger *audit.Logger) (bool, error) {
	body, ok := s.secretSeedBody(logger)
	if !ok {
		return false, nil
	}
	return secrets.RunReferenceSeedOnce(ctx, s.store.db, secretRefSeedTable, body)
}

// StartSecretReferenceSeed runs the seed now and keeps retrying in the background until it is done
// on some node; until then runs do not insist on recorded references. ctx bounds the retries.
func (s *Service) StartSecretReferenceSeed(ctx context.Context, logger *audit.Logger) {
	if body, ok := s.secretSeedBody(logger); ok {
		s.refSeed.Run(ctx, body, func(ctx context.Context, tries int) {
			buildSeedAudit(ctx, logger, audit.Entry{Action: "build.secret_references_seed_incomplete", Severity: "warning", EntityType: "build_definition",
				Details: fmt.Sprintf("recording the references definitions stored before the upgrade has not finished after %d tries; definitions saved before it resolve unrecorded references until it does", tries)})
		})
	}
}

// seedPage is how many definitions the seed reads at a time.
const seedPage = 500

// secretSeedBody is the seed's work, or false when the vault cannot record references.
func (s *Service) secretSeedBody(logger *audit.Logger) (func(ctx context.Context) error, bool) {
	recorder, ok := s.secrets.(referenceRecorder)
	if !ok {
		return nil, false
	}
	return func(ctx context.Context) error {
		for after := ""; ; {
			page, corrupt, last, err := s.store.definitionsAfter(ctx, after, seedPage)
			if err != nil {
				return fmt.Errorf("listing build definitions to seed: %w", err)
			}
			if last == "" {
				return nil
			}
			after = last
			for _, d := range corrupt {
				slog.Warn("builds: a definition with corrupt stored JSON was skipped by the secret reference seed", "definition", d.Name)
				buildSeedAudit(ctx, logger, audit.Entry{Action: "build.secret_references_seed_skipped", Severity: "warning",
					EntityType: "build_definition", EntityID: d.ID, EntityName: d.Name, EnvironmentID: d.BuilderEnvironmentID,
					Details: "reason=its stored JSON could not be read; its references stay unrecorded: save the definition once as someone holding secrets.use"})
			}
			if err := s.seedDefinitions(ctx, recorder, logger, page); err != nil {
				return err
			}
		}
	}, true
}

// seedDefinitions records and audits one page of definitions.
func (s *Service) seedDefinitions(ctx context.Context, recorder referenceRecorder, logger *audit.Logger, list []Definition) error {
	// bounded by one page of definitions. A definition that cannot be recorded is skipped, so the
	// seed always finishes; it stays unrecorded and needs one save by someone holding secrets.use.
	for _, d := range list {
		names, err := recorder.RecordExistingReferences(ctx, secrets.ReferenceTarget{
			Type: "module", ID: "builds:" + d.ID, EnvironmentID: d.BuilderEnvironmentID, Name: d.Name,
		}, secretFields(d.GitTokenRef, d.BuildArgs))
		if err != nil {
			slog.Warn("builds: a definition was skipped by the secret reference seed", "definition", d.Name, "error", err)
			buildSeedAudit(ctx, logger, audit.Entry{Action: "build.secret_references_seed_skipped", Severity: "warning",
				EntityType: "build_definition", EntityID: d.ID, EntityName: d.Name, EnvironmentID: d.BuilderEnvironmentID,
				Details: "reason=recording its references failed; they stay unrecorded: save the definition once as someone holding secrets.use"})
			continue
		}
		if len(names) == 0 {
			continue
		}
		buildSeedAudit(ctx, logger, audit.Entry{
			Action: "build.secret_references_seeded", Severity: "info", EntityType: "build_definition",
			EntityID: d.ID, EntityName: d.Name, EnvironmentID: d.BuilderEnvironmentID,
			Details: "secrets_linked=" + strings.Join(names, ",") + " (recorded once on upgrade from the references the definition already stored)",
		})
	}
	return nil
}

// buildSeedAudit records one upgrade-seed event as mcharbor-upgrade; a failure is logged only.
func buildSeedAudit(ctx context.Context, logger *audit.Logger, e audit.Entry) {
	if logger == nil {
		return
	}
	if err := logger.RecordContext(context.WithoutCancel(ctx), "", "mcharbor-upgrade", e); err != nil {
		slog.Warn("builds: auditing the secret reference seed failed", "action", e.Action, "error", err)
	}
}
