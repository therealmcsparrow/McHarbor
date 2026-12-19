// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package envmigrate

import "github.com/therealmcsparrow/mcharbor/core/i18n"

// Codes of the environment migration's refusals and results.
const (
	ErrEnvMigrateInvalid           i18n.MsgCode = "err.envmigrate.invalid"
	ErrEnvMigrateSameEnvironment   i18n.MsgCode = "err.envmigrate.same_environment"
	ErrEnvMigrateForbidden         i18n.MsgCode = "err.envmigrate.forbidden"
	ErrEnvMigrateSourceUnreachable i18n.MsgCode = "err.envmigrate.source_unreachable"
	ErrEnvMigrateTargetUnreachable i18n.MsgCode = "err.envmigrate.target_unreachable"
	ErrEnvMigrateBlocked           i18n.MsgCode = "err.envmigrate.blocked"
	ErrEnvMigrateWrongState        i18n.MsgCode = "err.envmigrate.wrong_state"
	ErrEnvMigrateBusy              i18n.MsgCode = "err.envmigrate.busy"
	ErrEnvMigrateConfirm           i18n.MsgCode = "err.envmigrate.confirm"
	ErrEnvMigrateConfirmName       i18n.MsgCode = "err.envmigrate.confirm_name"
	ErrEnvMigrateBackupUnavailable i18n.MsgCode = "err.envmigrate.backup_unavailable"
	ErrEnvMigrateBackupKey         i18n.MsgCode = "err.envmigrate.backup_key"
	ErrEnvMigrateBackupFailed      i18n.MsgCode = "err.envmigrate.backup_failed"
	ErrEnvMigrateEnvNotFound       i18n.MsgCode = "err.envmigrate.env_not_found"
	ErrEnvMigrateNotFound          i18n.MsgCode = "err.envmigrate.not_found"
	ErrEnvMigratePlanFailed        i18n.MsgCode = "err.envmigrate.plan_failed"
	ErrEnvMigrateRollbackFailed    i18n.MsgCode = "err.envmigrate.rollback_failed"
	ErrEnvMigrateCommitPartial     i18n.MsgCode = "err.envmigrate.commit_partial"
	ErrEnvMigrateFailed            i18n.MsgCode = "err.envmigrate.failed"
	ErrEnvMigrateSourceRunning     i18n.MsgCode = "err.envmigrate.source_running"
	ErrEnvMigrateRetireBlocked     i18n.MsgCode = "err.envmigrate.retire_blocked"
	ErrEnvMigrateBothHostsAtRisk   i18n.MsgCode = "err.envmigrate.both_hosts_at_risk"
	ErrEnvMigrateSourceRemoved     i18n.MsgCode = "err.envmigrate.source_removed"
	ErrEnvMigrateSourceGone        i18n.MsgCode = "err.envmigrate.source_gone"
	ErrEnvMigrateOpBusy            i18n.MsgCode = "err.envmigrate.op_busy"
	ErrEnvMigrateLockLost          i18n.MsgCode = "err.envmigrate.lock_lost"
	ErrEnvMigrateDataRootMove      i18n.MsgCode = "err.envmigrate.data_root_move"
)

// envmigrateMessages holds the six translations of the codes above.
var envmigrateMessages = i18n.Messages{
	i18n.EN: {
		ErrEnvMigrateInvalid:           "The migration request is not valid",
		ErrEnvMigrateSameEnvironment:   "Pick a different environment as the target",
		ErrEnvMigrateForbidden:         "You need environments.migrate, and each item's own permission, at both the source and the target",
		ErrEnvMigrateSourceUnreachable: "The source environment cannot be reached",
		ErrEnvMigrateTargetUnreachable: "The target environment cannot be reached",
		ErrEnvMigrateBlocked:           "The plan has blocking findings. Fix them and plan again",
		ErrEnvMigrateWrongState:        "The migration is not in a state that allows this step",
		ErrEnvMigrateBusy:              "Another migration is running on the source or the target",
		ErrEnvMigrateConfirm:           "Confirm the step to continue",
		ErrEnvMigrateConfirmName:       "Type the source environment's name to remove its volumes",
		ErrEnvMigrateBackupUnavailable: "Instance backups are not available on this server",
		ErrEnvMigrateBackupKey:         "A backup passphrase is required: no instance-backup schedule has a usable key",
		ErrEnvMigrateBackupFailed:      "The instance backup did not complete",
		ErrEnvMigrateEnvNotFound:       "Environment not found",
		ErrEnvMigrateNotFound:          "Migration not found",
		ErrEnvMigratePlanFailed:        "The migration could not be planned",
		ErrEnvMigrateRollbackFailed:    "The rollback did not complete",
		ErrEnvMigrateCommitPartial:     "Some source containers or volumes could not be removed",
		ErrEnvMigrateFailed:            "The migration step failed",
		ErrEnvMigrateSourceRunning:     "A container of a moved workload is running on the old host. Stop it, or roll that workload back, first",
		ErrEnvMigrateRetireBlocked:     "The old environment cannot be retired yet",
		ErrEnvMigrateBothHostsAtRisk:   "The stack could not be stopped on the new host, so it was not started on the old one. Check both hosts",
		ErrEnvMigrateSourceRemoved:     "A commit step already removed part of the old copy, so it can no longer be rolled back or cancelled",
		ErrEnvMigrateSourceGone:        "The old copy is not complete on the old host, so the new copy was left in place",
		ErrEnvMigrateOpBusy:            "A commit step or a rollback of this migration is in progress. Try again when it has finished",
		ErrEnvMigrateLockLost:          "This step lost its lock to another node and stopped before its next change. Check the items, then run it again",
		ErrEnvMigrateDataRootMove:      "A data-root move is running for a workload this migration covers. Wait for it to finish, then plan again",
	},
	i18n.NL: {
		ErrEnvMigrateInvalid:           "Het migratieverzoek is niet geldig",
		ErrEnvMigrateSameEnvironment:   "Kies een andere omgeving als doel",
		ErrEnvMigrateForbidden:         "Je hebt environments.migrate en de eigen rechten van elk onderdeel nodig, op zowel de bron als het doel",
		ErrEnvMigrateSourceUnreachable: "De bronomgeving is niet bereikbaar",
		ErrEnvMigrateTargetUnreachable: "De doelomgeving is niet bereikbaar",
		ErrEnvMigrateBlocked:           "Het plan heeft blokkerende bevindingen. Los ze op en plan opnieuw",
		ErrEnvMigrateWrongState:        "De migratie staat niet in een toestand die deze stap toelaat",
		ErrEnvMigrateBusy:              "Er loopt al een andere migratie op de bron of het doel",
		ErrEnvMigrateConfirm:           "Bevestig de stap om door te gaan",
		ErrEnvMigrateConfirmName:       "Typ de naam van de bronomgeving om de volumes te verwijderen",
		ErrEnvMigrateBackupUnavailable: "Instantieback-ups zijn op deze server niet beschikbaar",
		ErrEnvMigrateBackupKey:         "Een back-upwachtzin is nodig: geen schema voor instantieback-ups heeft een bruikbare sleutel",
		ErrEnvMigrateBackupFailed:      "De instantieback-up is niet voltooid",
		ErrEnvMigrateEnvNotFound:       "Omgeving niet gevonden",
		ErrEnvMigrateNotFound:          "Migratie niet gevonden",
		ErrEnvMigratePlanFailed:        "De migratie kon niet worden gepland",
		ErrEnvMigrateRollbackFailed:    "Het terugdraaien is niet voltooid",
		ErrEnvMigrateCommitPartial:     "Sommige broncontainers of -volumes konden niet worden verwijderd",
		ErrEnvMigrateFailed:            "De migratiestap is mislukt",
		ErrEnvMigrateSourceRunning:     "Een container van een verhuisde workload draait op de oude host. Stop hem eerst, of draai die workload terug",
		ErrEnvMigrateRetireBlocked:     "De oude omgeving kan nog niet worden opgeheven",
		ErrEnvMigrateBothHostsAtRisk:   "De stack kon niet worden gestopt op de nieuwe host, dus is hij niet gestart op de oude. Controleer beide hosts",
		ErrEnvMigrateSourceRemoved:     "Een vastlegstap heeft al een deel van de oude kopie verwijderd, dus terugdraaien of annuleren kan niet meer",
		ErrEnvMigrateSourceGone:        "De oude kopie is niet compleet op de oude host, dus de nieuwe kopie is blijven staan",
		ErrEnvMigrateOpBusy:            "Er loopt een vastlegstap of terugdraaiing van deze migratie. Probeer het opnieuw als die klaar is",
		ErrEnvMigrateLockLost:          "Deze stap verloor zijn vergrendeling aan een andere node en stopte voor de volgende wijziging. Controleer de onderdelen en voer hem opnieuw uit",
		ErrEnvMigrateDataRootMove:      "Er loopt een verplaatsing van de datamap voor een workload die deze migratie omvat. Wacht tot die klaar is en plan opnieuw",
	},
	i18n.DE: {
		ErrEnvMigrateInvalid:           "Die Migrationsanfrage ist ungültig",
		ErrEnvMigrateSameEnvironment:   "Wähle eine andere Umgebung als Ziel",
		ErrEnvMigrateForbidden:         "Du brauchst environments.migrate und die eigene Berechtigung jedes Elements, sowohl an der Quelle als auch am Ziel",
		ErrEnvMigrateSourceUnreachable: "Die Quellumgebung ist nicht erreichbar",
		ErrEnvMigrateTargetUnreachable: "Die Zielumgebung ist nicht erreichbar",
		ErrEnvMigrateBlocked:           "Der Plan hat blockierende Befunde. Behebe sie und plane erneut",
		ErrEnvMigrateWrongState:        "Die Migration ist nicht in einem Zustand, der diesen Schritt erlaubt",
		ErrEnvMigrateBusy:              "Auf der Quelle oder dem Ziel läuft bereits eine andere Migration",
		ErrEnvMigrateConfirm:           "Bestätige den Schritt, um fortzufahren",
		ErrEnvMigrateConfirmName:       "Gib den Namen der Quellumgebung ein, um ihre Volumes zu entfernen",
		ErrEnvMigrateBackupUnavailable: "Instanz-Backups sind auf diesem Server nicht verfügbar",
		ErrEnvMigrateBackupKey:         "Eine Backup-Passphrase ist nötig: kein Instanz-Backup-Zeitplan hat einen nutzbaren Schlüssel",
		ErrEnvMigrateBackupFailed:      "Das Instanz-Backup wurde nicht abgeschlossen",
		ErrEnvMigrateEnvNotFound:       "Umgebung nicht gefunden",
		ErrEnvMigrateNotFound:          "Migration nicht gefunden",
		ErrEnvMigratePlanFailed:        "Die Migration konnte nicht geplant werden",
		ErrEnvMigrateRollbackFailed:    "Das Zurücksetzen wurde nicht abgeschlossen",
		ErrEnvMigrateCommitPartial:     "Einige Quellcontainer oder -volumes konnten nicht entfernt werden",
		ErrEnvMigrateFailed:            "Der Migrationsschritt ist fehlgeschlagen",
		ErrEnvMigrateSourceRunning:     "Ein Container eines umgezogenen Workloads läuft auf dem alten Host. Stoppe ihn zuerst oder setze diesen Workload zurück",
		ErrEnvMigrateRetireBlocked:     "Die alte Umgebung kann noch nicht stillgelegt werden",
		ErrEnvMigrateBothHostsAtRisk:   "Der Stack konnte auf dem neuen Host nicht gestoppt werden, daher wurde er auf dem alten nicht gestartet. Prüfe beide Hosts",
		ErrEnvMigrateSourceRemoved:     "Ein Abschlussschritt hat bereits einen Teil der alten Kopie entfernt; Zurücksetzen und Abbrechen sind nicht mehr möglich",
		ErrEnvMigrateSourceGone:        "Die alte Kopie ist auf dem alten Host nicht vollständig, daher wurde die neue Kopie belassen",
		ErrEnvMigrateOpBusy:            "Ein Abschlussschritt oder ein Zurücksetzen dieser Migration läuft. Versuche es erneut, wenn er beendet ist",
		ErrEnvMigrateLockLost:          "Dieser Schritt hat seine Sperre an einen anderen Knoten verloren und vor der nächsten Änderung angehalten. Prüfe die Elemente und führe ihn erneut aus",
		ErrEnvMigrateDataRootMove:      "Für eine Arbeitslast dieser Migration läuft eine Verschiebung des Datenverzeichnisses. Warte, bis sie beendet ist, und plane erneut",
	},
	i18n.ES: {
		ErrEnvMigrateInvalid:           "La solicitud de migración no es válida",
		ErrEnvMigrateSameEnvironment:   "Elige otro entorno como destino",
		ErrEnvMigrateForbidden:         "Necesitas environments.migrate y el permiso propio de cada elemento, tanto en el origen como en el destino",
		ErrEnvMigrateSourceUnreachable: "No se puede acceder al entorno de origen",
		ErrEnvMigrateTargetUnreachable: "No se puede acceder al entorno de destino",
		ErrEnvMigrateBlocked:           "El plan tiene hallazgos bloqueantes. Corrígelos y planifica de nuevo",
		ErrEnvMigrateWrongState:        "La migración no está en un estado que permita este paso",
		ErrEnvMigrateBusy:              "Ya hay otra migración en curso en el origen o el destino",
		ErrEnvMigrateConfirm:           "Confirma el paso para continuar",
		ErrEnvMigrateConfirmName:       "Escribe el nombre del entorno de origen para eliminar sus volúmenes",
		ErrEnvMigrateBackupUnavailable: "Las copias de seguridad de la instancia no están disponibles en este servidor",
		ErrEnvMigrateBackupKey:         "Se necesita una frase de contraseña: ninguna programación de copias de la instancia tiene una clave utilizable",
		ErrEnvMigrateBackupFailed:      "La copia de seguridad de la instancia no se completó",
		ErrEnvMigrateEnvNotFound:       "Entorno no encontrado",
		ErrEnvMigrateNotFound:          "Migración no encontrada",
		ErrEnvMigratePlanFailed:        "No se pudo planificar la migración",
		ErrEnvMigrateRollbackFailed:    "La reversión no se completó",
		ErrEnvMigrateCommitPartial:     "No se pudieron eliminar algunos contenedores o volúmenes de origen",
		ErrEnvMigrateFailed:            "El paso de migración falló",
		ErrEnvMigrateSourceRunning:     "Un contenedor de una carga movida se está ejecutando en el host antiguo. Detenlo o revierte esa carga primero",
		ErrEnvMigrateRetireBlocked:     "Todavía no se puede retirar el entorno antiguo",
		ErrEnvMigrateBothHostsAtRisk:   "No se pudo detener la stack en el host nuevo, así que no se arrancó en el antiguo. Revisa ambos hosts",
		ErrEnvMigrateSourceRemoved:     "Un paso de confirmación ya eliminó parte de la copia antigua, así que ya no se puede revertir ni cancelar",
		ErrEnvMigrateSourceGone:        "La copia antigua no está completa en el host antiguo, así que la copia nueva se dejó en su sitio",
		ErrEnvMigrateOpBusy:            "Hay un paso de confirmación o una reversión de esta migración en curso. Inténtalo de nuevo cuando termine",
		ErrEnvMigrateLockLost:          "Este paso perdió su bloqueo frente a otro nodo y se detuvo antes del siguiente cambio. Revisa los elementos y vuelve a ejecutarlo",
		ErrEnvMigrateDataRootMove:      "Hay un traslado de la raíz de datos en curso para una carga que cubre esta migración. Espera a que termine y vuelve a planificar",
	},
	i18n.FR: {
		ErrEnvMigrateInvalid:           "La demande de migration n'est pas valide",
		ErrEnvMigrateSameEnvironment:   "Choisissez un autre environnement comme cible",
		ErrEnvMigrateForbidden:         "Il faut environments.migrate et la permission propre à chaque élément, sur la source comme sur la cible",
		ErrEnvMigrateSourceUnreachable: "L'environnement source est injoignable",
		ErrEnvMigrateTargetUnreachable: "L'environnement cible est injoignable",
		ErrEnvMigrateBlocked:           "Le plan comporte des constats bloquants. Corrigez-les et planifiez de nouveau",
		ErrEnvMigrateWrongState:        "La migration n'est pas dans un état qui permet cette étape",
		ErrEnvMigrateBusy:              "Une autre migration est en cours sur la source ou la cible",
		ErrEnvMigrateConfirm:           "Confirmez l'étape pour continuer",
		ErrEnvMigrateConfirmName:       "Saisissez le nom de l'environnement source pour supprimer ses volumes",
		ErrEnvMigrateBackupUnavailable: "Les sauvegardes d'instance ne sont pas disponibles sur ce serveur",
		ErrEnvMigrateBackupKey:         "Une phrase secrète est requise : aucune planification de sauvegarde d'instance n'a de clé utilisable",
		ErrEnvMigrateBackupFailed:      "La sauvegarde d'instance n'a pas abouti",
		ErrEnvMigrateEnvNotFound:       "Environnement introuvable",
		ErrEnvMigrateNotFound:          "Migration introuvable",
		ErrEnvMigratePlanFailed:        "La migration n'a pas pu être planifiée",
		ErrEnvMigrateRollbackFailed:    "Le retour arrière n'a pas abouti",
		ErrEnvMigrateCommitPartial:     "Certains conteneurs ou volumes source n'ont pas pu être supprimés",
		ErrEnvMigrateFailed:            "L'étape de migration a échoué",
		ErrEnvMigrateSourceRunning:     "Un conteneur d'une charge déplacée tourne sur l'ancien hôte. Arrêtez-le ou ramenez d'abord cette charge",
		ErrEnvMigrateRetireBlocked:     "L'ancien environnement ne peut pas encore être retiré",
		ErrEnvMigrateBothHostsAtRisk:   "La stack n'a pas pu être arrêtée sur le nouvel hôte, elle n'a donc pas été démarrée sur l'ancien. Vérifiez les deux hôtes",
		ErrEnvMigrateSourceRemoved:     "Une étape de validation a déjà supprimé une partie de l'ancienne copie ; elle ne peut plus être ramenée ni annulée",
		ErrEnvMigrateSourceGone:        "L'ancienne copie n'est pas complète sur l'ancien hôte, la nouvelle copie a donc été laissée en place",
		ErrEnvMigrateOpBusy:            "Une étape de validation ou un retour arrière de cette migration est en cours. Réessayez quand il sera terminé",
		ErrEnvMigrateLockLost:          "Cette étape a perdu son verrou au profit d'un autre nœud et s'est arrêtée avant la modification suivante. Vérifiez les éléments, puis relancez-la",
		ErrEnvMigrateDataRootMove:      "Un déplacement de la racine de données est en cours pour une charge que couvre cette migration. Attendez sa fin, puis planifiez à nouveau",
	},
	i18n.PT: {
		ErrEnvMigrateInvalid:           "O pedido de migração não é válido",
		ErrEnvMigrateSameEnvironment:   "Escolha outro ambiente como destino",
		ErrEnvMigrateForbidden:         "Precisa de environments.migrate e da permissão própria de cada item, tanto na origem como no destino",
		ErrEnvMigrateSourceUnreachable: "O ambiente de origem não está acessível",
		ErrEnvMigrateTargetUnreachable: "O ambiente de destino não está acessível",
		ErrEnvMigrateBlocked:           "O plano tem constatações bloqueantes. Corrija-as e planeie de novo",
		ErrEnvMigrateWrongState:        "A migração não está num estado que permita este passo",
		ErrEnvMigrateBusy:              "Já está a decorrer outra migração na origem ou no destino",
		ErrEnvMigrateConfirm:           "Confirme o passo para continuar",
		ErrEnvMigrateConfirmName:       "Escreva o nome do ambiente de origem para remover os volumes",
		ErrEnvMigrateBackupUnavailable: "As cópias de segurança da instância não estão disponíveis neste servidor",
		ErrEnvMigrateBackupKey:         "É necessária uma frase-passe: nenhum agendamento de cópias da instância tem uma chave utilizável",
		ErrEnvMigrateBackupFailed:      "A cópia de segurança da instância não foi concluída",
		ErrEnvMigrateEnvNotFound:       "Ambiente não encontrado",
		ErrEnvMigrateNotFound:          "Migração não encontrada",
		ErrEnvMigratePlanFailed:        "Não foi possível planear a migração",
		ErrEnvMigrateRollbackFailed:    "A reversão não foi concluída",
		ErrEnvMigrateCommitPartial:     "Não foi possível remover alguns contentores ou volumes de origem",
		ErrEnvMigrateFailed:            "O passo da migração falhou",
		ErrEnvMigrateSourceRunning:     "Um contentor de uma carga mudada está a correr no host antigo. Pare-o ou reverta primeiro essa carga",
		ErrEnvMigrateRetireBlocked:     "O ambiente antigo ainda não pode ser retirado",
		ErrEnvMigrateBothHostsAtRisk:   "Não foi possível parar a stack no novo host, por isso não foi arrancada no antigo. Verifique ambos os hosts",
		ErrEnvMigrateSourceRemoved:     "Um passo de confirmação já removeu parte da cópia antiga, por isso já não pode ser revertida nem cancelada",
		ErrEnvMigrateSourceGone:        "A cópia antiga não está completa no host antigo, por isso a cópia nova ficou no lugar",
		ErrEnvMigrateOpBusy:            "Está a decorrer um passo de confirmação ou uma reversão desta migração. Tente de novo quando terminar",
		ErrEnvMigrateLockLost:          "Este passo perdeu o seu bloqueio para outro nó e parou antes da alteração seguinte. Verifique os itens e execute-o de novo",
		ErrEnvMigrateDataRootMove:      "Está a decorrer uma mudança da raiz de dados para uma carga que esta migração abrange. Aguarde que termine e planeie de novo",
	},
}

func init() {
	if err := i18n.ModuleMessages.RegisterModule("envmigrate", envmigrateMessages); err != nil {
		panic(err) // panic-ok: a code two owners claim, or one missing a language, must abort start-up
	}
}
