// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package secrets

import (
	"errors"
	"net/http"

	"github.com/therealmcsparrow/mcharbor/core/audit"
	"github.com/therealmcsparrow/mcharbor/core/auth"
	"github.com/therealmcsparrow/mcharbor/core/i18n"
	"github.com/therealmcsparrow/mcharbor/core/response"
	coresecrets "github.com/therealmcsparrow/mcharbor/core/secrets"
)

// Message codes of the move-review flag, and of a folder rename that would widen access.
const (
	ErrSecretFolderRenameWidens i18n.MsgCode = "err.secret.folder_rename_widens" //nolint:gosec // G101: an i18n message code, not a credential
	ErrSecretAccessLockMissing  i18n.MsgCode = "err.secret.access_lock_missing"  //nolint:gosec // G101: an i18n message code, not a credential
	ErrSecretMoveReviewNone     i18n.MsgCode = "err.secret.move_review_none"     //nolint:gosec // G101: an i18n message code, not a credential
	ErrSecretMoveReviewStale    i18n.MsgCode = "err.secret.move_review_stale"    //nolint:gosec // G101: an i18n message code, not a credential
	ErrSecretMoveReviewFailed   i18n.MsgCode = "err.secret.move_review_failed"   //nolint:gosec // G101: an i18n message code, not a credential
	MsgSecretMoveReviewed       i18n.MsgCode = "msg.secret.move_reviewed"        //nolint:gosec // G101: an i18n message code, not a credential
)

// moveReviewMessages holds the six translations of every code above.
var moveReviewMessages = i18n.Messages{
	i18n.EN: { //nolint:gosec // G101: message text keyed by secret-vault codes, not a credential
		ErrSecretMoveReviewNone:     "This secret has no folder move waiting for review",
		ErrSecretMoveReviewFailed:   "Failed to update the secret's move review",
		MsgSecretMoveReviewed:       "Marked as reviewed",
		ErrSecretMoveReviewStale:    "The secret moved again since you opened it; review its newest move",
		ErrSecretAccessLockMissing:  "The vault's folder access lock is missing, so folder and access changes are refused; run the database migrations again",
		ErrSecretFolderRenameWidens: "This move would give someone access to the secrets it moves that they do not have now, because the access of the folders it leaves does not move along; it needs secrets.manage_global",
	},
	i18n.NL: { //nolint:gosec // G101: message text keyed by secret-vault codes, not a credential
		ErrSecretMoveReviewNone:     "Voor dit geheim wacht geen mapverplaatsing op controle",
		ErrSecretMoveReviewFailed:   "De verplaatsingscontrole van het geheim bijwerken is mislukt",
		MsgSecretMoveReviewed:       "Gemarkeerd als gecontroleerd",
		ErrSecretMoveReviewStale:    "Het geheim is opnieuw verplaatst sinds je het opende; controleer de nieuwste verplaatsing",
		ErrSecretAccessLockMissing:  "Het toegangsslot van de kluismappen ontbreekt, dus wijzigingen aan mappen en toegang worden geweigerd; voer de databasemigraties opnieuw uit",
		ErrSecretFolderRenameWidens: "Deze verplaatsing zou iemand toegang geven tot de verplaatste geheimen die hij nu niet heeft, omdat de toegang van de mappen die ze verlaten niet meeverhuist; daarvoor is secrets.manage_global nodig",
	},
	i18n.DE: { //nolint:gosec // G101: message text keyed by secret-vault codes, not a credential
		ErrSecretMoveReviewNone:     "Für dieses Secret wartet keine Ordnerverschiebung auf Prüfung",
		ErrSecretMoveReviewFailed:   "Die Verschiebungsprüfung des Secrets konnte nicht aktualisiert werden",
		MsgSecretMoveReviewed:       "Als geprüft markiert",
		ErrSecretMoveReviewStale:    "Das Secret wurde seit dem Öffnen erneut verschoben; prüfen Sie die neueste Verschiebung",
		ErrSecretAccessLockMissing:  "Die Zugriffssperre der Tresorordner fehlt, daher werden Ordner- und Zugriffsänderungen abgelehnt; führen Sie die Datenbankmigrationen erneut aus",
		ErrSecretFolderRenameWidens: "Diese Verschiebung würde jemandem Zugriff auf die verschobenen Secrets geben, den er jetzt nicht hat, weil der Zugriff der verlassenen Ordner nicht mitwandert; dafür ist secrets.manage_global nötig",
	},
	i18n.ES: { //nolint:gosec // G101: message text keyed by secret-vault codes, not a credential
		ErrSecretMoveReviewNone:     "Este secreto no tiene ningún traslado de carpeta pendiente de revisión",
		ErrSecretMoveReviewFailed:   "No se pudo actualizar la revisión del traslado del secreto",
		MsgSecretMoveReviewed:       "Marcado como revisado",
		ErrSecretMoveReviewStale:    "El secreto se ha movido de nuevo desde que lo abrió; revise su traslado más reciente",
		ErrSecretAccessLockMissing:  "Falta el bloqueo de acceso de las carpetas de la bóveda, por lo que se rechazan los cambios de carpetas y accesos; vuelva a ejecutar las migraciones de la base de datos",
		ErrSecretFolderRenameWidens: "Este traslado daría a alguien acceso a los secretos trasladados que ahora no tiene, porque el acceso de las carpetas que dejan no se traslada; necesita secrets.manage_global",
	},
	i18n.FR: { //nolint:gosec // G101: message text keyed by secret-vault codes, not a credential
		ErrSecretMoveReviewNone:     "Aucun déplacement de dossier de ce secret n'attend de vérification",
		ErrSecretMoveReviewFailed:   "Impossible de mettre à jour la vérification du déplacement du secret",
		MsgSecretMoveReviewed:       "Marqué comme vérifié",
		ErrSecretMoveReviewStale:    "Le secret a de nouveau été déplacé depuis que vous l'avez ouvert ; vérifiez son déplacement le plus récent",
		ErrSecretAccessLockMissing:  "Le verrou d'accès des dossiers du coffre est absent, les changements de dossiers et d'accès sont donc refusés ; relancez les migrations de la base de données",
		ErrSecretFolderRenameWidens: "Ce déplacement donnerait à quelqu'un un accès aux secrets déplacés qu'il n'a pas aujourd'hui, car l'accès des dossiers quittés ne suit pas ; il faut secrets.manage_global",
	},
	i18n.PT: { //nolint:gosec // G101: message text keyed by secret-vault codes, not a credential
		ErrSecretMoveReviewNone:     "Este segredo não tem nenhuma mudança de pasta à espera de revisão",
		ErrSecretMoveReviewFailed:   "Não foi possível atualizar a revisão da mudança do segredo",
		MsgSecretMoveReviewed:       "Marcado como revisto",
		ErrSecretMoveReviewStale:    "O segredo foi movido de novo desde que o abriu; reveja a mudança mais recente",
		ErrSecretAccessLockMissing:  "O bloqueio de acesso das pastas do cofre não existe, por isso as alterações de pastas e acessos são recusadas; volte a executar as migrações da base de dados",
		ErrSecretFolderRenameWidens: "Esta mudança daria a alguém acesso aos segredos movidos que hoje não tem, porque o acesso das pastas que deixam não os acompanha; é preciso secrets.manage_global",
	},
}

// HandleGetMoveReview returns the secret's open move flag, or null when it has none.
// GET /api/secrets/{id}/move-review
func (h *Handler) HandleGetMoveReview(w http.ResponseWriter, r *http.Request) {
	sec, ok := h.loadSecret(w, r, "move review", coresecrets.ActionView, ErrSecretMoveReviewFailed)
	if !ok {
		return
	}
	review, err := h.service.MoveReviewOf(r.Context(), sec.ID)
	if err != nil {
		h.app.Logger.Error("secrets: reading move review failed", "error", err, "secret_id", sec.ID)
		response.InternalErrorCause(w, r, ErrSecretMoveReviewFailed, err)
		return
	}
	response.OK(w, review)
}

// HandleMarkMoveReviewed clears the secret's move flag once someone has checked its links.
// DELETE /api/secrets/{id}/move-review
func (h *Handler) HandleMarkMoveReviewed(w http.ResponseWriter, r *http.Request) {
	user := auth.RequireAuth(r)
	if user == nil {
		response.UnauthorizedCode(w, r, i18n.ErrUnauthorized)
		return
	}
	sec, ok := h.loadSecret(w, r, "move review", coresecrets.ActionManage, ErrSecretMoveReviewFailed)
	if !ok {
		return
	}
	review, err := h.service.MarkMoveReviewed(r.Context(), user.ID, sec, r.URL.Query().Get("movedAt"))
	switch {
	case errors.Is(err, coresecrets.ErrNoMoveReview):
		response.ConflictCode(w, r, ErrSecretMoveReviewNone)
		return
	case errors.Is(err, coresecrets.ErrMoveReviewStale):
		response.ConflictCode(w, r, ErrSecretMoveReviewStale)
		return
	case err != nil:
		h.respondServiceError(w, r, "move review", err, ErrSecretMoveReviewFailed)
		return
	}
	h.app.AuditLog.Log(r, audit.Entry{
		Action:     "secret.move_reviewed",
		Severity:   "info",
		EntityType: "secret",
		EntityID:   sec.ID,
		EntityName: sec.Name,
		Details:    "from=" + review.FromFolder + " to=" + review.ToFolder + " moved_by=" + review.MovedBy + " moved_at=" + review.MovedAt,
	})
	response.OKMsg(w, r, MsgSecretMoveReviewed)
}
