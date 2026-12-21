// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package containers

import (
	"errors"
	"log/slog"
	"net/http"

	"github.com/therealmcsparrow/mcharbor/core/docker"
	"github.com/therealmcsparrow/mcharbor/core/i18n"
	"github.com/therealmcsparrow/mcharbor/core/response"
)

// ErrContainerSealedForeign refuses a create or recreate that mounts a sealed secret volume belonging
// to another container or stack, or to none; the volume and its owner are logged, never returned.
const ErrContainerSealedForeign i18n.MsgCode = "err.container.sealed_foreign"

// ErrContainerSealedRootMissing refuses a build into an environment whose sealed storage is not
// available, so the secrets are never written to plain storage as a fallback.
const ErrContainerSealedRootMissing i18n.MsgCode = "err.container.sealed_root_missing"

// ErrContainerSealedMove refuses moving a container that mounts a sealed secret volume to another
// environment; it is deployed there and rematerialised from the vault.
const ErrContainerSealedMove i18n.MsgCode = "err.container.sealed_move"

// sealedMessages holds the six translations of the codes above.
var sealedMessages = i18n.Messages{
	i18n.EN: {ErrContainerSealedForeign: "This container would mount a sealed secret volume that belongs to another container or stack, so McHarbor refused it. Remove that volume from the definition.", ErrContainerSealedRootMissing: "The sealed storage for this environment is not available (its encrypted folder is locked or missing), so McHarbor did not write the secrets. Unlock it and try again; nothing was stored in plain.", ErrContainerSealedMove: "This container mounts a sealed secret volume, which never leaves its host. Create the container on the target environment and let it rematerialise its secrets from the vault."},
	i18n.NL: {ErrContainerSealedForeign: "Deze container zou een verzegeld geheimenvolume koppelen dat bij een andere container of stack hoort, dus McHarbor weigerde het. Verwijder dat volume uit de definitie.", ErrContainerSealedRootMissing: "De verzegelde opslag van deze omgeving is niet beschikbaar (de versleutelde map is vergrendeld of ontbreekt), dus McHarbor schreef de geheimen niet weg. Ontgrendel hem en probeer opnieuw; er is niets leesbaar opgeslagen.", ErrContainerSealedMove: "Deze container koppelt een verzegeld geheimenvolume, dat zijn host nooit verlaat. Maak de container aan op de doelomgeving en laat hem zijn geheimen opnieuw uit de kluis opbouwen."},
	i18n.DE: {ErrContainerSealedForeign: "Dieser Container würde ein versiegeltes Geheimnis-Volume einbinden, das zu einem anderen Container oder Stack gehört, daher hat McHarbor ihn abgelehnt. Entfernen Sie dieses Volume aus der Definition.", ErrContainerSealedRootMissing: "Der versiegelte Speicher dieser Umgebung ist nicht verfügbar (der verschlüsselte Ordner ist gesperrt oder fehlt), daher hat McHarbor die Geheimnisse nicht geschrieben. Entsperren Sie ihn und versuchen Sie es erneut; im Klartext wurde nichts gespeichert.", ErrContainerSealedMove: "Dieser Container bindet ein versiegeltes Geheimnis-Volume ein, das seinen Host nie verlässt. Erstellen Sie den Container in der Zielumgebung und lassen Sie ihn seine Geheimnisse neu aus dem Tresor aufbauen."},
	i18n.ES: {ErrContainerSealedForeign: "Este contenedor montaría un volumen de secretos sellado que pertenece a otro contenedor o pila, por lo que McHarbor lo rechazó. Quite ese volumen de la definición.", ErrContainerSealedRootMissing: "El almacenamiento sellado de este entorno no está disponible (su carpeta cifrada está bloqueada o falta), por lo que McHarbor no escribió los secretos. Desbloquéelo e inténtelo de nuevo; no se guardó nada en claro.", ErrContainerSealedMove: "Este contenedor monta un volumen de secretos sellado, que nunca sale de su host. Cree el contenedor en el entorno de destino y deje que reconstruya sus secretos desde la bóveda."},
	i18n.FR: {ErrContainerSealedForeign: "Ce conteneur monterait un volume de secrets scellé qui appartient à un autre conteneur ou à une pile, McHarbor l'a donc refusé. Retirez ce volume de la définition.", ErrContainerSealedRootMissing: "Le stockage scellé de cet environnement n'est pas disponible (son dossier chiffré est verrouillé ou absent), McHarbor n'a donc pas écrit les secrets. Déverrouillez-le et réessayez ; rien n'a été stocké en clair.", ErrContainerSealedMove: "Ce conteneur monte un volume de secrets scellé, qui ne quitte jamais son hôte. Créez le conteneur sur l'environnement cible et laissez-le reconstruire ses secrets depuis le coffre."},
	i18n.PT: {ErrContainerSealedForeign: "Este contentor montaria um volume de segredos selado que pertence a outro contentor ou stack, por isso o McHarbor recusou-o. Remova esse volume da definição.", ErrContainerSealedRootMissing: "O armazenamento selado deste ambiente não está disponível (a sua pasta cifrada está bloqueada ou em falta), por isso o McHarbor não escreveu os segredos. Desbloqueie-o e tente novamente; nada foi guardado em claro.", ErrContainerSealedMove: "Este contentor monta um volume de segredos selado, que nunca sai do seu host. Crie o contentor no ambiente de destino e deixe-o reconstruir os seus segredos a partir do cofre."},
}

func init() {
	if err := i18n.ModuleMessages.RegisterModule("containers-sealed", sealedMessages); err != nil {
		panic(err) // panic-ok: a code two owners claim, or one missing a language, must abort start-up
	}
}

// sealedCode maps a sealed-volume refusal to its i18n code and HTTP status; ok is false for any
// other error.
func sealedCode(err error) (code i18n.MsgCode, status int, ok bool) {
	switch {
	case errors.Is(err, docker.ErrSealedNotOwner), errors.Is(err, docker.ErrSealedNoOwner):
		return ErrContainerSealedForeign, http.StatusForbidden, true
	case errors.Is(err, docker.ErrSealedRootMissing):
		return ErrContainerSealedRootMissing, http.StatusConflict, true
	case errors.Is(err, ErrSealedMove):
		return ErrContainerSealedMove, http.StatusConflict, true
	}
	return "", 0, false
}

// writeSealedRefusal logs a sealed-volume refusal, which names the volume and owner, and answers with
// its coded response only; it reports whether err was one.
func writeSealedRefusal(w http.ResponseWriter, r *http.Request, logger *slog.Logger, err error) bool {
	code, status, ok := sealedCode(err)
	if !ok {
		return false
	}
	logger.Warn("containers: refused a sealed secret volume operation", "path", r.URL.Path, "error", err)
	response.ErrCode(w, r, status, code)
	return true
}
