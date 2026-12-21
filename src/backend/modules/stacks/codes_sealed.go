// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package stacks

import "github.com/therealmcsparrow/mcharbor/core/i18n"

// ErrStackSealedForeign refuses a deploy whose compose file mounts a sealed secret volume that belongs
// to another stack or container, or to none; the volume and its owner are logged, never returned.
const ErrStackSealedForeign i18n.MsgCode = "err.stack.sealed_foreign"

// ErrStackSealedRootMissing refuses a deploy into an environment whose sealed storage is not available,
// so the secrets are never written to plain storage as a fallback.
const ErrStackSealedRootMissing i18n.MsgCode = "err.stack.sealed_root_missing"

// sealedMessages holds the six translations of the codes above.
var sealedMessages = i18n.Messages{
	i18n.EN: {ErrStackSealedForeign: "This stack mounts a sealed secret volume that belongs to another stack or container, so McHarbor will not deploy it. Remove that volume from the compose file.", ErrStackSealedRootMissing: "The sealed storage for this environment is not available (its encrypted folder is locked or missing), so McHarbor did not write the secrets. Unlock it and deploy again; nothing was stored in plain."},
	i18n.NL: {ErrStackSealedForeign: "Deze stack koppelt een verzegeld geheimenvolume dat bij een andere stack of container hoort, dus McHarbor rolt hem niet uit. Verwijder dat volume uit het compose-bestand.", ErrStackSealedRootMissing: "De verzegelde opslag van deze omgeving is niet beschikbaar (de versleutelde map is vergrendeld of ontbreekt), dus McHarbor schreef de geheimen niet weg. Ontgrendel hem en deploy opnieuw; er is niets leesbaar opgeslagen."},
	i18n.DE: {ErrStackSealedForeign: "Dieser Stack bindet ein versiegeltes Geheimnis-Volume ein, das zu einem anderen Stack oder Container gehört, daher stellt McHarbor ihn nicht bereit. Entfernen Sie dieses Volume aus der Compose-Datei.", ErrStackSealedRootMissing: "Der versiegelte Speicher dieser Umgebung ist nicht verfügbar (der verschlüsselte Ordner ist gesperrt oder fehlt), daher hat McHarbor die Geheimnisse nicht geschrieben. Entsperren Sie ihn und stellen Sie erneut bereit; im Klartext wurde nichts gespeichert."},
	i18n.ES: {ErrStackSealedForeign: "Esta pila monta un volumen de secretos sellado que pertenece a otra pila o contenedor, por lo que McHarbor no la despliega. Quite ese volumen del archivo compose.", ErrStackSealedRootMissing: "El almacenamiento sellado de este entorno no está disponible (su carpeta cifrada está bloqueada o falta), por lo que McHarbor no escribió los secretos. Desbloquéelo y vuelva a desplegar; no se guardó nada en claro."},
	i18n.FR: {ErrStackSealedForeign: "Cette pile monte un volume de secrets scellé qui appartient à une autre pile ou à un autre conteneur, McHarbor ne la déploie donc pas. Retirez ce volume du fichier compose.", ErrStackSealedRootMissing: "Le stockage scellé de cet environnement n'est pas disponible (son dossier chiffré est verrouillé ou absent), McHarbor n'a donc pas écrit les secrets. Déverrouillez-le et redéployez ; rien n'a été stocké en clair."},
	i18n.PT: {ErrStackSealedForeign: "Esta stack monta um volume de segredos selado que pertence a outra stack ou contentor, por isso o McHarbor não a implementa. Remova esse volume do ficheiro compose.", ErrStackSealedRootMissing: "O armazenamento selado deste ambiente não está disponível (a sua pasta cifrada está bloqueada ou em falta), por isso o McHarbor não escreveu os segredos. Desbloqueie-o e volte a implementar; nada foi guardado em claro."},
}

func init() {
	if err := i18n.ModuleMessages.RegisterModule("stacks-sealed", sealedMessages); err != nil {
		panic(err) // panic-ok: a code two owners claim, or one missing a language, must abort start-up
	}
}
