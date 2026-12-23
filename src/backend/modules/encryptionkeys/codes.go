// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package encryptionkeys

import (
	"errors"

	ibc "github.com/therealmcsparrow/mcharbor/core/contracts/instancebackup"
	"github.com/therealmcsparrow/mcharbor/core/i18n"
)

// Message codes the encryption routes and the switch job return.
const (
	ErrEncryptionStatusFailed             i18n.MsgCode = "err.encryption.status_failed"
	ErrEncryptionPendingSwitch            i18n.MsgCode = "err.encryption.pending_switch"
	ErrEncryptionNoRing                   i18n.MsgCode = "err.encryption.no_ring"
	ErrEncryptionRunActive                i18n.MsgCode = "err.encryption.run_active"
	ErrEncryptionRotateFailed             i18n.MsgCode = "err.encryption.rotate_failed"
	ErrEncryptionRotationRace             i18n.MsgCode = "err.encryption.rotation_race"
	ErrEncryptionReencryptFailed          i18n.MsgCode = "err.encryption.reencrypt_failed"
	ErrEncryptionSwitchFailed             i18n.MsgCode = "err.encryption.switch_failed"
	ErrEncryptionNotPendingSwitch         i18n.MsgCode = "err.encryption.not_pending_switch"
	ErrEncryptionAlreadySwitched          i18n.MsgCode = "err.encryption.already_switched"
	ErrEncryptionSwitchRunning            i18n.MsgCode = "err.encryption.switch_running"
	ErrEncryptionBackupUnavailable        i18n.MsgCode = "err.encryption.backup_unavailable"
	ErrEncryptionBackupPassphraseRequired i18n.MsgCode = "err.encryption.backup_passphrase_required"
	ErrEncryptionBackupPassphraseInvalid  i18n.MsgCode = "err.encryption.backup_passphrase_invalid"
	ErrEncryptionBackupFailed             i18n.MsgCode = "err.encryption.backup_failed"
	ErrEncryptionMasterChangeFailed       i18n.MsgCode = "err.encryption.master_change_failed"
	ErrEncryptionMasterSealOn             i18n.MsgCode = "err.encryption.master_seal_on"
	ErrEncryptionMasterDemo               i18n.MsgCode = "err.encryption.master_demo"
	ErrEncryptionMasterPending            i18n.MsgCode = "err.encryption.master_pending"
	ErrEncryptionMasterNoPending          i18n.MsgCode = "err.encryption.master_no_pending"
	ErrEncryptionMasterInUse              i18n.MsgCode = "err.encryption.master_in_use"
	ErrEncryptionMasterPreviousInUse      i18n.MsgCode = "err.encryption.master_previous_in_use"
	ErrEncryptionMasterNodesOffline       i18n.MsgCode = "err.encryption.master_nodes_offline"
	ErrEncryptionMasterBusy               i18n.MsgCode = "err.encryption.master_busy"
	ErrEncryptionMasterNeedsSession       i18n.MsgCode = "err.encryption.master_needs_session"
)

// switchFailureCode names why a switch failed, for the route's refusal and the job's status.
func switchFailureCode(err error) i18n.MsgCode {
	switch {
	case errors.Is(err, ErrNotPendingSwitch):
		return ErrEncryptionNotPendingSwitch
	case errors.Is(err, ErrAlreadySwitched):
		return ErrEncryptionAlreadySwitched
	case errors.Is(err, ErrSwitchRunning):
		return ErrEncryptionSwitchRunning
	case errors.Is(err, ErrBackupUnavailable):
		return ErrEncryptionBackupUnavailable
	case errors.Is(err, ibc.ErrNoBackupKey):
		return ErrEncryptionBackupPassphraseRequired
	case errors.Is(err, ibc.ErrPassphraseInvalid):
		return ErrEncryptionBackupPassphraseInvalid
	case errors.Is(err, ibc.ErrBackupFailed):
		return ErrEncryptionBackupFailed
	}
	return ErrEncryptionSwitchFailed
}

// encryptionMessages holds the six translations of every code above.
var encryptionMessages = i18n.Messages{
	i18n.EN: { //nolint:gosec // G101: message text keyed by encryption codes, not a credential
		ErrEncryptionStatusFailed:             "Could not read the encryption key status",
		ErrEncryptionPendingSwitch:            "Switch to the new key format first; until then there is no key ring to rotate or re-encrypt with",
		ErrEncryptionNoRing:                   "This node has no encryption key ring loaded; check that its master key matches the other nodes",
		ErrEncryptionRunActive:                "A re-encryption run is still in progress; wait for it to finish",
		ErrEncryptionRotateFailed:             "Could not rotate the data encryption key",
		ErrEncryptionRotationRace:             "Another node rotated the data key at the same time; its key is now active",
		ErrEncryptionReencryptFailed:          "Could not start re-encryption",
		ErrEncryptionSwitchFailed:             "Could not switch to the new key format",
		ErrEncryptionNotPendingSwitch:         "This node is not waiting for the switch to the new key format",
		ErrEncryptionAlreadySwitched:          "The new key format is already in use",
		ErrEncryptionSwitchRunning:            "The switch to the new key format is already running",
		ErrEncryptionBackupUnavailable:        "Instance backup is not available on this node, so the switch cannot back up first",
		ErrEncryptionBackupPassphraseRequired: "Enter a backup passphrase: no instance-backup schedule has a stored key this node can use",
		ErrEncryptionBackupPassphraseInvalid:  "The backup passphrase must be at least 12 characters",
		ErrEncryptionBackupFailed:             "The backup before the switch failed; nothing was changed",
		ErrEncryptionMasterChangeFailed:       "Could not change the master key",
		ErrEncryptionMasterSealOn:             "The vault seal is on: replace the master key with the seal's own button",
		ErrEncryptionMasterDemo:               "The master key cannot be changed in demo mode",
		ErrEncryptionMasterPending:            "A new master key is already waiting for a restart; finish or cancel that change first",
		ErrEncryptionMasterNoPending:          "There is no master key change to cancel",
		ErrEncryptionMasterInUse:              "A server already runs on the new master key, so the change can no longer be cancelled",
		ErrEncryptionMasterPreviousInUse:      "Some stored values still need the previous master key; let the re-encryption finish first",
		ErrEncryptionMasterNodesOffline:       "A server of this install is offline; start it, or confirm that you will give it the new key later",
		ErrEncryptionMasterBusy:               "Another change of the encryption keys is running; try again in a moment",
		ErrEncryptionMasterNeedsSession:       "Sign in as a person to change the master key; an API key cannot do it",
	},
	i18n.NL: { //nolint:gosec // G101: message text keyed by encryption codes, not a credential
		ErrEncryptionStatusFailed:             "De status van de versleutelingssleutels kon niet worden gelezen",
		ErrEncryptionPendingSwitch:            "Schakel eerst over naar het nieuwe sleutelformaat; tot dan is er geen sleutelring om mee te roteren of opnieuw te versleutelen",
		ErrEncryptionNoRing:                   "Deze node heeft geen sleutelring geladen; controleer of de hoofdsleutel gelijk is aan die van de andere nodes",
		ErrEncryptionRunActive:                "Er loopt nog een herversleuteling; wacht tot die klaar is",
		ErrEncryptionRotateFailed:             "De gegevenssleutel kon niet worden geroteerd",
		ErrEncryptionRotationRace:             "Een andere node roteerde de gegevenssleutel tegelijk; diens sleutel is nu actief",
		ErrEncryptionReencryptFailed:          "Herversleuteling kon niet worden gestart",
		ErrEncryptionSwitchFailed:             "Overschakelen naar het nieuwe sleutelformaat is mislukt",
		ErrEncryptionNotPendingSwitch:         "Deze node wacht niet op de overstap naar het nieuwe sleutelformaat",
		ErrEncryptionAlreadySwitched:          "Het nieuwe sleutelformaat is al in gebruik",
		ErrEncryptionSwitchRunning:            "De overstap naar het nieuwe sleutelformaat loopt al",
		ErrEncryptionBackupUnavailable:        "Instance-back-up is op deze node niet beschikbaar, dus de overstap kan niet eerst een back-up maken",
		ErrEncryptionBackupPassphraseRequired: "Voer een back-upwachtwoordzin in: geen enkel instance-back-upschema heeft een opgeslagen sleutel die deze node kan gebruiken",
		ErrEncryptionBackupPassphraseInvalid:  "De back-upwachtwoordzin moet minstens 12 tekens lang zijn",
		ErrEncryptionBackupFailed:             "De back-up vóór de overstap is mislukt; er is niets gewijzigd",
		ErrEncryptionMasterChangeFailed:       "Kan de hoofdsleutel niet wijzigen",
		ErrEncryptionMasterSealOn:             "De kluisverzegeling staat aan: vervang de hoofdsleutel met de knop van de verzegeling",
		ErrEncryptionMasterDemo:               "De hoofdsleutel kan niet worden gewijzigd in de demomodus",
		ErrEncryptionMasterPending:            "Er wacht al een nieuwe hoofdsleutel op een herstart; rond die wijziging eerst af of annuleer haar",
		ErrEncryptionMasterNoPending:          "Er is geen wijziging van de hoofdsleutel om te annuleren",
		ErrEncryptionMasterInUse:              "Een server draait al op de nieuwe hoofdsleutel, dus de wijziging kan niet meer worden geannuleerd",
		ErrEncryptionMasterPreviousInUse:      "Sommige opgeslagen waarden hebben de vorige hoofdsleutel nog nodig; laat de herversleuteling eerst afronden",
		ErrEncryptionMasterNodesOffline:       "Een server van deze installatie is offline; start hem, of bevestig dat je hem later de nieuwe sleutel geeft",
		ErrEncryptionMasterBusy:               "Er loopt al een andere wijziging van de versleutelingssleutels; probeer het zo opnieuw",
		ErrEncryptionMasterNeedsSession:       "Meld je aan als persoon om de hoofdsleutel te wijzigen; met een API-sleutel kan het niet",
	},
	i18n.DE: { //nolint:gosec // G101: message text keyed by encryption codes, not a credential
		ErrEncryptionStatusFailed:             "Der Status der Verschlüsselungsschlüssel konnte nicht gelesen werden",
		ErrEncryptionPendingSwitch:            "Wechseln Sie zuerst zum neuen Schlüsselformat; bis dahin gibt es keinen Schlüsselring zum Rotieren oder Neuverschlüsseln",
		ErrEncryptionNoRing:                   "Auf diesem Knoten ist kein Schlüsselring geladen; prüfen Sie, ob sein Hauptschlüssel dem der anderen Knoten entspricht",
		ErrEncryptionRunActive:                "Eine Neuverschlüsselung läuft noch; warten Sie, bis sie fertig ist",
		ErrEncryptionRotateFailed:             "Der Datenschlüssel konnte nicht rotiert werden",
		ErrEncryptionRotationRace:             "Ein anderer Knoten hat den Datenschlüssel gleichzeitig rotiert; dessen Schlüssel ist jetzt aktiv",
		ErrEncryptionReencryptFailed:          "Die Neuverschlüsselung konnte nicht gestartet werden",
		ErrEncryptionSwitchFailed:             "Der Wechsel zum neuen Schlüsselformat ist fehlgeschlagen",
		ErrEncryptionNotPendingSwitch:         "Dieser Knoten wartet nicht auf den Wechsel zum neuen Schlüsselformat",
		ErrEncryptionAlreadySwitched:          "Das neue Schlüsselformat wird bereits verwendet",
		ErrEncryptionSwitchRunning:            "Der Wechsel zum neuen Schlüsselformat läuft bereits",
		ErrEncryptionBackupUnavailable:        "Die Instanzsicherung ist auf diesem Knoten nicht verfügbar, daher kann vor dem Wechsel keine Sicherung erstellt werden",
		ErrEncryptionBackupPassphraseRequired: "Geben Sie eine Sicherungs-Passphrase ein: Kein Instanzsicherungs-Zeitplan hat einen gespeicherten Schlüssel, den dieser Knoten verwenden kann",
		ErrEncryptionBackupPassphraseInvalid:  "Die Sicherungs-Passphrase muss mindestens 12 Zeichen lang sein",
		ErrEncryptionBackupFailed:             "Die Sicherung vor dem Wechsel ist fehlgeschlagen; es wurde nichts geändert",
		ErrEncryptionMasterChangeFailed:       "Der Hauptschlüssel konnte nicht geändert werden",
		ErrEncryptionMasterSealOn:             "Die Tresorversiegelung ist aktiv: Ersetzen Sie den Hauptschlüssel mit der Schaltfläche der Versiegelung",
		ErrEncryptionMasterDemo:               "Im Demomodus kann der Hauptschlüssel nicht geändert werden",
		ErrEncryptionMasterPending:            "Ein neuer Hauptschlüssel wartet bereits auf einen Neustart; schließen Sie diese Änderung zuerst ab oder brechen Sie sie ab",
		ErrEncryptionMasterNoPending:          "Es gibt keine Änderung des Hauptschlüssels zum Abbrechen",
		ErrEncryptionMasterInUse:              "Ein Server läuft bereits mit dem neuen Hauptschlüssel, daher kann die Änderung nicht mehr abgebrochen werden",
		ErrEncryptionMasterPreviousInUse:      "Einige gespeicherte Werte benötigen noch den vorherigen Hauptschlüssel; lassen Sie die Neuverschlüsselung zuerst abschließen",
		ErrEncryptionMasterNodesOffline:       "Ein Server dieser Installation ist offline; starten Sie ihn oder bestätigen Sie, dass Sie ihm den neuen Schlüssel später geben",
		ErrEncryptionMasterBusy:               "Eine andere Änderung der Verschlüsselungsschlüssel läuft; versuchen Sie es gleich noch einmal",
		ErrEncryptionMasterNeedsSession:       "Melden Sie sich als Person an, um den Hauptschlüssel zu ändern; mit einem API-Schlüssel ist das nicht möglich",
	},
	i18n.ES: { //nolint:gosec // G101: message text keyed by encryption codes, not a credential
		ErrEncryptionStatusFailed:             "No se pudo leer el estado de las claves de cifrado",
		ErrEncryptionPendingSwitch:            "Cambie primero al nuevo formato de claves; hasta entonces no hay anillo de claves con el que rotar o volver a cifrar",
		ErrEncryptionNoRing:                   "Este nodo no tiene cargado ningún anillo de claves; compruebe que su clave maestra coincide con la de los demás nodos",
		ErrEncryptionRunActive:                "Todavía hay un recifrado en curso; espere a que termine",
		ErrEncryptionRotateFailed:             "No se pudo rotar la clave de datos",
		ErrEncryptionRotationRace:             "Otro nodo rotó la clave de datos al mismo tiempo; su clave es ahora la activa",
		ErrEncryptionReencryptFailed:          "No se pudo iniciar el recifrado",
		ErrEncryptionSwitchFailed:             "No se pudo cambiar al nuevo formato de claves",
		ErrEncryptionNotPendingSwitch:         "Este nodo no está esperando el cambio al nuevo formato de claves",
		ErrEncryptionAlreadySwitched:          "El nuevo formato de claves ya está en uso",
		ErrEncryptionSwitchRunning:            "El cambio al nuevo formato de claves ya está en curso",
		ErrEncryptionBackupUnavailable:        "La copia de seguridad de la instancia no está disponible en este nodo, así que el cambio no puede hacer antes una copia",
		ErrEncryptionBackupPassphraseRequired: "Introduzca una frase de contraseña para la copia: ninguna programación de copia de la instancia tiene una clave guardada que este nodo pueda usar",
		ErrEncryptionBackupPassphraseInvalid:  "La frase de contraseña de la copia debe tener al menos 12 caracteres",
		ErrEncryptionBackupFailed:             "La copia de seguridad previa al cambio falló; no se cambió nada",
		ErrEncryptionMasterChangeFailed:       "No se pudo cambiar la clave maestra",
		ErrEncryptionMasterSealOn:             "El sello del almacén está activado: sustituya la clave maestra con el botón del propio sello",
		ErrEncryptionMasterDemo:               "La clave maestra no se puede cambiar en el modo de demostración",
		ErrEncryptionMasterPending:            "Ya hay una nueva clave maestra a la espera de un reinicio; termine o cancele antes ese cambio",
		ErrEncryptionMasterNoPending:          "No hay ningún cambio de clave maestra que cancelar",
		ErrEncryptionMasterInUse:              "Un servidor ya funciona con la nueva clave maestra, así que el cambio ya no se puede cancelar",
		ErrEncryptionMasterPreviousInUse:      "Algunos valores guardados aún necesitan la clave maestra anterior; deje que termine antes el recifrado",
		ErrEncryptionMasterNodesOffline:       "Un servidor de esta instalación está desconectado; inícielo o confirme que le dará la nueva clave más tarde",
		ErrEncryptionMasterBusy:               "Hay otro cambio de las claves de cifrado en curso; inténtelo de nuevo en un momento",
		ErrEncryptionMasterNeedsSession:       "Inicie sesión como persona para cambiar la clave maestra; una clave de API no puede hacerlo",
	},
	i18n.FR: { //nolint:gosec // G101: message text keyed by encryption codes, not a credential
		ErrEncryptionStatusFailed:             "Impossible de lire l'état des clés de chiffrement",
		ErrEncryptionPendingSwitch:            "Passez d'abord au nouveau format de clés ; d'ici là, aucun trousseau de clés ne permet de faire une rotation ou de rechiffrer",
		ErrEncryptionNoRing:                   "Aucun trousseau de clés n'est chargé sur ce nœud ; vérifiez que sa clé maîtresse est celle des autres nœuds",
		ErrEncryptionRunActive:                "Un rechiffrement est encore en cours ; attendez qu'il se termine",
		ErrEncryptionRotateFailed:             "Échec de la rotation de la clé de données",
		ErrEncryptionRotationRace:             "Un autre nœud a fait tourner la clé de données en même temps ; sa clé est désormais active",
		ErrEncryptionReencryptFailed:          "Impossible de lancer le rechiffrement",
		ErrEncryptionSwitchFailed:             "Échec du passage au nouveau format de clés",
		ErrEncryptionNotPendingSwitch:         "Ce nœud n'attend pas le passage au nouveau format de clés",
		ErrEncryptionAlreadySwitched:          "Le nouveau format de clés est déjà utilisé",
		ErrEncryptionSwitchRunning:            "Le passage au nouveau format de clés est déjà en cours",
		ErrEncryptionBackupUnavailable:        "La sauvegarde d'instance n'est pas disponible sur ce nœud ; le passage ne peut donc pas sauvegarder d'abord",
		ErrEncryptionBackupPassphraseRequired: "Saisissez une phrase de passe de sauvegarde : aucune planification de sauvegarde d'instance n'a de clé enregistrée utilisable par ce nœud",
		ErrEncryptionBackupPassphraseInvalid:  "La phrase de passe de sauvegarde doit comporter au moins 12 caractères",
		ErrEncryptionBackupFailed:             "La sauvegarde précédant le passage a échoué ; rien n'a été modifié",
		ErrEncryptionMasterChangeFailed:       "Impossible de changer la clé maîtresse",
		ErrEncryptionMasterSealOn:             "Le scellement du coffre est actif : remplacez la clé maîtresse avec le bouton du scellement",
		ErrEncryptionMasterDemo:               "La clé maîtresse ne peut pas être changée en mode démo",
		ErrEncryptionMasterPending:            "Une nouvelle clé maîtresse attend déjà un redémarrage ; terminez ou annulez d'abord ce changement",
		ErrEncryptionMasterNoPending:          "Aucun changement de clé maîtresse à annuler",
		ErrEncryptionMasterInUse:              "Un serveur utilise déjà la nouvelle clé maîtresse ; le changement ne peut plus être annulé",
		ErrEncryptionMasterPreviousInUse:      "Certaines valeurs stockées ont encore besoin de la clé maîtresse précédente ; laissez d'abord le rechiffrement se terminer",
		ErrEncryptionMasterNodesOffline:       "Un serveur de cette installation est hors ligne ; démarrez-le ou confirmez que vous lui donnerez la nouvelle clé plus tard",
		ErrEncryptionMasterBusy:               "Un autre changement des clés de chiffrement est en cours ; réessayez dans un instant",
		ErrEncryptionMasterNeedsSession:       "Connectez-vous en tant que personne pour changer la clé maîtresse ; une clé API ne le permet pas",
	},
	i18n.PT: { //nolint:gosec // G101: message text keyed by encryption codes, not a credential
		ErrEncryptionStatusFailed:             "Não foi possível ler o estado das chaves de cifragem",
		ErrEncryptionPendingSwitch:            "Mude primeiro para o novo formato de chaves; até lá não existe anel de chaves para rodar ou voltar a cifrar",
		ErrEncryptionNoRing:                   "Este nó não tem nenhum anel de chaves carregado; verifique se a chave mestra coincide com a dos outros nós",
		ErrEncryptionRunActive:                "Ainda está em curso uma nova cifragem; aguarde que termine",
		ErrEncryptionRotateFailed:             "Não foi possível rodar a chave de dados",
		ErrEncryptionRotationRace:             "Outro nó rodou a chave de dados ao mesmo tempo; a chave dele está agora ativa",
		ErrEncryptionReencryptFailed:          "Não foi possível iniciar a nova cifragem",
		ErrEncryptionSwitchFailed:             "Não foi possível mudar para o novo formato de chaves",
		ErrEncryptionNotPendingSwitch:         "Este nó não está à espera da mudança para o novo formato de chaves",
		ErrEncryptionAlreadySwitched:          "O novo formato de chaves já está em uso",
		ErrEncryptionSwitchRunning:            "A mudança para o novo formato de chaves já está em curso",
		ErrEncryptionBackupUnavailable:        "A cópia de segurança da instância não está disponível neste nó, pelo que a mudança não pode fazer primeiro uma cópia",
		ErrEncryptionBackupPassphraseRequired: "Introduza uma frase-passe para a cópia: nenhum agendamento de cópia da instância tem uma chave guardada que este nó possa usar",
		ErrEncryptionBackupPassphraseInvalid:  "A frase-passe da cópia tem de ter pelo menos 12 caracteres",
		ErrEncryptionBackupFailed:             "A cópia de segurança antes da mudança falhou; nada foi alterado",
		ErrEncryptionMasterChangeFailed:       "Não foi possível alterar a chave mestra",
		ErrEncryptionMasterSealOn:             "O selo do cofre está ativo: substitua a chave mestra com o botão do próprio selo",
		ErrEncryptionMasterDemo:               "A chave mestra não pode ser alterada no modo de demonstração",
		ErrEncryptionMasterPending:            "Já existe uma nova chave mestra à espera de um reinício; conclua ou cancele primeiro essa alteração",
		ErrEncryptionMasterNoPending:          "Não há nenhuma alteração da chave mestra para cancelar",
		ErrEncryptionMasterInUse:              "Um servidor já usa a nova chave mestra, por isso a alteração já não pode ser cancelada",
		ErrEncryptionMasterPreviousInUse:      "Alguns valores guardados ainda precisam da chave mestra anterior; deixe primeiro a nova cifragem terminar",
		ErrEncryptionMasterNodesOffline:       "Um servidor desta instalação está offline; inicie-o ou confirme que lhe dará a nova chave mais tarde",
		ErrEncryptionMasterBusy:               "Está em curso outra alteração das chaves de cifragem; tente novamente dentro de momentos",
		ErrEncryptionMasterNeedsSession:       "Inicie sessão como pessoa para alterar a chave mestra; uma chave de API não o pode fazer",
	},
}

func init() {
	if err := i18n.ModuleMessages.RegisterModule("encryptionkeys", encryptionMessages); err != nil {
		panic(err) // panic-ok: a code two owners claim, or one missing a language, must abort start-up
	}
}
