// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package gitops

import "github.com/therealmcsparrow/mcharbor/core/i18n"

// Stack configuration backup to Git: plans, runs and restoring a commit.
const (
	ErrGitopsBackupInvalid        i18n.MsgCode = "err.gitops.backup.invalid"
	ErrGitopsBackupNotFound       i18n.MsgCode = "err.gitops.backup.not_found"
	ErrGitopsBackupScopeImmutable i18n.MsgCode = "err.gitops.backup.scope_immutable"
	ErrGitopsBackupEnvNotFound    i18n.MsgCode = "err.gitops.backup.environment_not_found"
	ErrGitopsBackupUnavailable    i18n.MsgCode = "err.gitops.backup.unavailable"
	ErrGitopsBackupFailed         i18n.MsgCode = "err.gitops.backup.failed"
	ErrGitopsBackupSaveFailed     i18n.MsgCode = "err.gitops.backup.save_failed"
	ErrGitopsBackupRemoteMoved    i18n.MsgCode = "err.gitops.backup.remote_moved"
	ErrGitopsBackupCommitNotFound i18n.MsgCode = "err.gitops.backup.commit_not_found"
	ErrGitopsBackupStalePlan      i18n.MsgCode = "err.gitops.backup.stale_plan"
	ErrGitopsBackupPlanInvalid    i18n.MsgCode = "err.gitops.backup.plan_invalid"
	ErrGitopsBackupRestoreFailed  i18n.MsgCode = "err.gitops.backup.restore_failed"
)

// gitopsBackupMessages holds the six translations of the codes above.
var gitopsBackupMessages = i18n.Messages{
	i18n.EN: {
		ErrGitopsBackupInvalid:        "The backup plan settings are not valid: check the name, repository, branch, folder and schedule",
		ErrGitopsBackupNotFound:       "That backup plan was not found",
		ErrGitopsBackupScopeImmutable: "A backup plan keeps the environment it was created for",
		ErrGitopsBackupEnvNotFound:    "The environment for that backup plan was not found",
		ErrGitopsBackupUnavailable:    "Stack configuration backup to Git is not available on this server",
		ErrGitopsBackupFailed:         "The stack configuration backup failed",
		ErrGitopsBackupSaveFailed:     "Could not save the backup plan",
		ErrGitopsBackupRemoteMoved:    "The branch moved while the backup was being pushed; nothing was overwritten, run the backup again",
		ErrGitopsBackupCommitNotFound: "That commit is not in the backup repository",
		ErrGitopsBackupStalePlan:      "The restore plan no longer matches the current state; review it again",
		ErrGitopsBackupPlanInvalid:    "The backup contains documents that cannot be restored",
		ErrGitopsBackupRestoreFailed:  "Restoring the stack configuration failed",
	},
	i18n.NL: {
		ErrGitopsBackupInvalid:        "De instellingen van het back-upplan zijn ongeldig: controleer naam, repository, branch, map en schema",
		ErrGitopsBackupNotFound:       "Dat back-upplan is niet gevonden",
		ErrGitopsBackupScopeImmutable: "Een back-upplan behoudt de omgeving waarvoor het is gemaakt",
		ErrGitopsBackupEnvNotFound:    "De omgeving voor dat back-upplan is niet gevonden",
		ErrGitopsBackupUnavailable:    "Back-up van de stackconfiguratie naar Git is op deze server niet beschikbaar",
		ErrGitopsBackupFailed:         "De back-up van de stackconfiguratie is mislukt",
		ErrGitopsBackupSaveFailed:     "Het back-upplan kon niet worden opgeslagen",
		ErrGitopsBackupRemoteMoved:    "De branch is verder gegaan terwijl de back-up werd gepusht; er is niets overschreven, voer de back-up opnieuw uit",
		ErrGitopsBackupCommitNotFound: "Die commit staat niet in de back-uprepository",
		ErrGitopsBackupStalePlan:      "Het herstelplan komt niet meer overeen met de huidige staat; bekijk het opnieuw",
		ErrGitopsBackupPlanInvalid:    "De back-up bevat documenten die niet kunnen worden hersteld",
		ErrGitopsBackupRestoreFailed:  "Het herstellen van de stackconfiguratie is mislukt",
	},
	i18n.DE: {
		ErrGitopsBackupInvalid:        "Die Einstellungen des Backup-Plans sind ungültig: Name, Repository, Branch, Ordner und Zeitplan prüfen",
		ErrGitopsBackupNotFound:       "Dieser Backup-Plan wurde nicht gefunden",
		ErrGitopsBackupScopeImmutable: "Ein Backup-Plan behält die Umgebung, für die er erstellt wurde",
		ErrGitopsBackupEnvNotFound:    "Die Umgebung für diesen Backup-Plan wurde nicht gefunden",
		ErrGitopsBackupUnavailable:    "Die Sicherung der Stack-Konfiguration in Git ist auf diesem Server nicht verfügbar",
		ErrGitopsBackupFailed:         "Die Sicherung der Stack-Konfiguration ist fehlgeschlagen",
		ErrGitopsBackupSaveFailed:     "Der Backup-Plan konnte nicht gespeichert werden",
		ErrGitopsBackupRemoteMoved:    "Der Branch hat sich während des Pushs bewegt; nichts wurde überschrieben, die Sicherung erneut ausführen",
		ErrGitopsBackupCommitNotFound: "Dieser Commit ist nicht im Backup-Repository",
		ErrGitopsBackupStalePlan:      "Der Wiederherstellungsplan passt nicht mehr zum aktuellen Stand; bitte erneut prüfen",
		ErrGitopsBackupPlanInvalid:    "Das Backup enthält Dokumente, die sich nicht wiederherstellen lassen",
		ErrGitopsBackupRestoreFailed:  "Die Wiederherstellung der Stack-Konfiguration ist fehlgeschlagen",
	},
	i18n.ES: {
		ErrGitopsBackupInvalid:        "La configuración del plan de copia no es válida: revisa el nombre, el repositorio, la rama, la carpeta y la programación",
		ErrGitopsBackupNotFound:       "No se encontró ese plan de copia",
		ErrGitopsBackupScopeImmutable: "Un plan de copia conserva el entorno para el que se creó",
		ErrGitopsBackupEnvNotFound:    "No se encontró el entorno de ese plan de copia",
		ErrGitopsBackupUnavailable:    "La copia de la configuración de pilas en Git no está disponible en este servidor",
		ErrGitopsBackupFailed:         "La copia de la configuración de pilas ha fallado",
		ErrGitopsBackupSaveFailed:     "No se pudo guardar el plan de copia",
		ErrGitopsBackupRemoteMoved:    "La rama avanzó mientras se enviaba la copia; no se sobrescribió nada, vuelve a ejecutar la copia",
		ErrGitopsBackupCommitNotFound: "Ese commit no está en el repositorio de copias",
		ErrGitopsBackupStalePlan:      "El plan de restauración ya no coincide con el estado actual; revísalo de nuevo",
		ErrGitopsBackupPlanInvalid:    "La copia contiene documentos que no se pueden restaurar",
		ErrGitopsBackupRestoreFailed:  "La restauración de la configuración de pilas ha fallado",
	},
	i18n.FR: {
		ErrGitopsBackupInvalid:        "Les paramètres du plan de sauvegarde ne sont pas valides : vérifiez le nom, le dépôt, la branche, le dossier et la planification",
		ErrGitopsBackupNotFound:       "Ce plan de sauvegarde est introuvable",
		ErrGitopsBackupScopeImmutable: "Un plan de sauvegarde garde l’environnement pour lequel il a été créé",
		ErrGitopsBackupEnvNotFound:    "L’environnement de ce plan de sauvegarde est introuvable",
		ErrGitopsBackupUnavailable:    "La sauvegarde de la configuration des piles vers Git n'est pas disponible sur ce serveur",
		ErrGitopsBackupFailed:         "La sauvegarde de la configuration des piles a échoué",
		ErrGitopsBackupSaveFailed:     "Le plan de sauvegarde n'a pas pu être enregistré",
		ErrGitopsBackupRemoteMoved:    "La branche a avancé pendant l'envoi de la sauvegarde ; rien n'a été écrasé, relancez la sauvegarde",
		ErrGitopsBackupCommitNotFound: "Ce commit n'est pas dans le dépôt de sauvegarde",
		ErrGitopsBackupStalePlan:      "Le plan de restauration ne correspond plus à l'état actuel ; examinez-le à nouveau",
		ErrGitopsBackupPlanInvalid:    "La sauvegarde contient des documents qui ne peuvent pas être restaurés",
		ErrGitopsBackupRestoreFailed:  "La restauration de la configuration des piles a échoué",
	},
	i18n.PT: {
		ErrGitopsBackupInvalid:        "As definições do plano de cópia não são válidas: verifique o nome, o repositório, o ramo, a pasta e o agendamento",
		ErrGitopsBackupNotFound:       "Esse plano de cópia não foi encontrado",
		ErrGitopsBackupScopeImmutable: "Um plano de cópia mantém o ambiente para o qual foi criado",
		ErrGitopsBackupEnvNotFound:    "O ambiente desse plano de cópia não foi encontrado",
		ErrGitopsBackupUnavailable:    "A cópia da configuração de stacks para o Git não está disponível neste servidor",
		ErrGitopsBackupFailed:         "A cópia da configuração de stacks falhou",
		ErrGitopsBackupSaveFailed:     "Não foi possível guardar o plano de cópia",
		ErrGitopsBackupRemoteMoved:    "O ramo avançou enquanto a cópia era enviada; nada foi substituído, execute a cópia novamente",
		ErrGitopsBackupCommitNotFound: "Esse commit não está no repositório de cópias",
		ErrGitopsBackupStalePlan:      "O plano de restauro já não corresponde ao estado atual; reveja-o novamente",
		ErrGitopsBackupPlanInvalid:    "A cópia contém documentos que não podem ser restaurados",
		ErrGitopsBackupRestoreFailed:  "O restauro da configuração de stacks falhou",
	},
}

func init() {
	if err := i18n.ModuleMessages.RegisterModule("gitops", gitopsBackupMessages); err != nil {
		panic(err) // panic-ok: a code two owners claim, or one missing a language, must abort start-up
	}
}
