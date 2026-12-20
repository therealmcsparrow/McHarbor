// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package dataroot

import "github.com/therealmcsparrow/mcharbor/core/i18n"

// Data root codes: validation refusals the agent reports, allocation clashes and request failures.
const (
	ErrDataRootUnsupported      i18n.MsgCode = "err.data_root.unsupported"
	ErrDataRootInvalidPath      i18n.MsgCode = "err.data_root.invalid_path"
	ErrDataRootNotAbsolute      i18n.MsgCode = "err.data_root.not_absolute"
	ErrDataRootDeniedPath       i18n.MsgCode = "err.data_root.denied_path"
	ErrDataRootNotRootOwned     i18n.MsgCode = "err.data_root.not_root_owned"
	ErrDataRootWorldWritable    i18n.MsgCode = "err.data_root.world_writable"
	ErrDataRootAncestorUnsafe   i18n.MsgCode = "err.data_root.ancestor_unsafe"
	ErrDataRootNotDirectory     i18n.MsgCode = "err.data_root.not_directory"
	ErrDataRootMissing          i18n.MsgCode = "err.data_root.missing"
	ErrDataRootNotWritable      i18n.MsgCode = "err.data_root.not_writable"
	ErrDataRootNotMounted       i18n.MsgCode = "err.data_root.not_mounted_in_agent"
	ErrDataRootRootMismatch     i18n.MsgCode = "err.data_root.root_mismatch"
	ErrDataRootSymlinkInPath    i18n.MsgCode = "err.data_root.symlink_in_path"
	ErrDataRootTargetExists     i18n.MsgCode = "err.data_root.target_exists"
	ErrDataRootNoSpace          i18n.MsgCode = "err.data_root.no_space"
	ErrDataRootChecksumMismatch i18n.MsgCode = "err.data_root.checksum_mismatch"
	ErrDataRootOldCopyChanged   i18n.MsgCode = "err.data_root.old_copy_changed"
	ErrDataRootHealthUnknown    i18n.MsgCode = "err.data_root.health_unknown"
	ErrDataRootInUse            i18n.MsgCode = "err.data_root.in_use"
	ErrDataRootNameTaken        i18n.MsgCode = "err.data_root.name_taken"
	ErrDataRootReservedName     i18n.MsgCode = "err.data_root.reserved_name"
	ErrDataRootMoveRunning      i18n.MsgCode = "err.data_root.move_running"
	ErrDataRootInvalidGrace     i18n.MsgCode = "err.data_root.invalid_grace"
	ErrDataRootDemoMode         i18n.MsgCode = "err.data_root.demo_mode"
	ErrDataRootAgentOffline     i18n.MsgCode = "err.data_root.agent_offline"
	ErrDataRootApplyFailed      i18n.MsgCode = "err.data_root.apply_failed"
	ErrDataRootSaveFailed       i18n.MsgCode = "err.data_root.save_failed"
	ErrDataRootLoadFailed       i18n.MsgCode = "err.data_root.load_failed"
	ErrDataRootAllocateFailed   i18n.MsgCode = "err.data_root.allocate_failed"
	ErrDataRootAgentFailed      i18n.MsgCode = "err.data_root.agent_failed"
	// ErrDataRootWarningsNotAcknowledged is the PUT refusal while the validation warned and the admin
	// has not accepted it (CEO decision 3: ownership problems warn, they do not refuse).
	ErrDataRootWarningsNotAcknowledged i18n.MsgCode = "err.data_root.warnings_not_acknowledged"
	// ErrDataRootNetworkFilesystem is the agent's network_filesystem finding: NFS, SMB or FUSE under the root.
	ErrDataRootNetworkFilesystem i18n.MsgCode = "err.data_root.network_filesystem"
	// ErrDataRootCancelled is the agent's answer to an op it stopped because the host cancelled it.
	ErrDataRootCancelled i18n.MsgCode = "err.data_root.cancelled"
	// ErrDataRootDaemonNotLocal refuses a local op when the socket's daemon cannot be shown to run on
	// McHarbor's own host, so a path is never checked on one machine and used on another.
	ErrDataRootDaemonNotLocal i18n.MsgCode = "err.data_root.daemon_not_local"
	// ErrDataRootNotSet refuses a move plan on an environment with no root: there is nothing to move from.
	ErrDataRootNotSet i18n.MsgCode = "err.data_root.not_set"
	// ErrDataRootRootsOverlap refuses a move target that is, contains or sits inside the current root.
	ErrDataRootRootsOverlap i18n.MsgCode = "err.data_root.roots_overlap"
	// ErrDataRootNotMovable refuses a ticked workload the plan does not list as movable.
	ErrDataRootNotMovable i18n.MsgCode = "err.data_root.not_movable"
	// ErrDataRootPlanFailed is a move plan that could not be built, such as a participant failing to list.
	ErrDataRootPlanFailed i18n.MsgCode = "err.data_root.plan_failed"
	// Browse codes: the folder picker behind every host-path field. They name the folder, not a data
	// root, because the picker is used for any bind path.
	ErrDataRootBrowseUnavailable i18n.MsgCode = "err.data_root.browse_unavailable"
	ErrDataRootBrowseMissing     i18n.MsgCode = "err.data_root.browse_missing"
	ErrDataRootBrowseNotFolder   i18n.MsgCode = "err.data_root.browse_not_folder"
	ErrDataRootBrowseDenied      i18n.MsgCode = "err.data_root.browse_denied"
	ErrDataRootBrowseFailed      i18n.MsgCode = "err.data_root.browse_failed"
	// Move codes: the moves routes and the reason an item ended rolled back, failed or kept.
	ErrDataRootMoveNotFound     i18n.MsgCode = "err.data_root.move_not_found"
	ErrDataRootMoveItemNotFound i18n.MsgCode = "err.data_root.move_item_not_found"
	ErrDataRootNothingTicked    i18n.MsgCode = "err.data_root.nothing_ticked"
	ErrDataRootMoveStartFailed  i18n.MsgCode = "err.data_root.move_start_failed"
	ErrDataRootMoveLoadFailed   i18n.MsgCode = "err.data_root.move_load_failed"
	ErrDataRootItemNotKeepable  i18n.MsgCode = "err.data_root.item_not_keepable"
	ErrDataRootItemNotDeletable i18n.MsgCode = "err.data_root.item_not_deletable"
	ErrDataRootDeleteFailed     i18n.MsgCode = "err.data_root.delete_failed"
	ErrDataRootKeepFailed       i18n.MsgCode = "err.data_root.keep_failed"
	// ErrDataRootStepUpParked answers 202 to an API-key call that needed a step-up window: the call
	// waits in the approvals queue for an operator who steps up to approve it.
	ErrDataRootStepUpParked           i18n.MsgCode = "err.data_root.step_up_parked"
	ErrDataRootInterrupted            i18n.MsgCode = "err.data_root.interrupted"
	ErrDataRootStopFailed             i18n.MsgCode = "err.data_root.stop_failed"
	ErrDataRootRepointFailed          i18n.MsgCode = "err.data_root.repoint_failed"
	ErrDataRootStartFailed            i18n.MsgCode = "err.data_root.start_failed"
	ErrDataRootUnhealthy              i18n.MsgCode = "err.data_root.unhealthy"
	ErrDataRootParticipantMissing     i18n.MsgCode = "err.data_root.participant_missing"
	ErrDataRootRestartFailed          i18n.MsgCode = "err.data_root.restart_failed"
	ErrDataRootRollbackFailed         i18n.MsgCode = "err.data_root.rollback_failed"
	ErrDataRootKeptByOperator         i18n.MsgCode = "err.data_root.kept_by_operator"
	ErrDataRootBackupFailed           i18n.MsgCode = "err.data_root.backup_failed"
	ErrDataRootPathsNotCommitted      i18n.MsgCode = "err.data_root.paths_not_committed"
	ErrDataRootManifestMismatch       i18n.MsgCode = "err.data_root.manifest_mismatch"
	ErrDataRootDelegateFailed         i18n.MsgCode = "err.data_root.delegate_failed"
	ErrDataRootParticipantForbidden   i18n.MsgCode = "err.data_root.participant_forbidden"
	ErrDataRootParticipantUnavailable i18n.MsgCode = "err.data_root.participant_unavailable"
	// ErrDataRootRequesterInactive is a move paused because its requester is gone, disabled or lost
	// data_root.move: nothing more is done in their name until an admin restores the account.
	ErrDataRootRequesterInactive i18n.MsgCode = "err.data_root.requester_inactive"
)

// agentCodes maps the closed set of errorCode values an agent reports to this module's codes;
// the free-text Error an agent sends is never parsed or shown.
var agentCodes = map[string]i18n.MsgCode{
	"unsupported":          ErrDataRootUnsupported,
	"not_absolute":         ErrDataRootNotAbsolute,
	"denied_path":          ErrDataRootDeniedPath,
	"not_root_owned":       ErrDataRootNotRootOwned,
	"world_writable":       ErrDataRootWorldWritable,
	"ancestor_unsafe":      ErrDataRootAncestorUnsafe,
	"not_directory":        ErrDataRootNotDirectory,
	"missing":              ErrDataRootMissing,
	"not_writable":         ErrDataRootNotWritable,
	"not_mounted_in_agent": ErrDataRootNotMounted,
	"root_mismatch":        ErrDataRootRootMismatch,
	"symlink_in_path":      ErrDataRootSymlinkInPath,
	"target_exists":        ErrDataRootTargetExists,
	"no_space":             ErrDataRootNoSpace,
	"checksum_mismatch":    ErrDataRootChecksumMismatch,
	"old_copy_changed":     ErrDataRootOldCopyChanged,
	"in_use":               ErrDataRootInUse,
	"invalid_path":         ErrDataRootInvalidPath,
	"network_filesystem":   ErrDataRootNetworkFilesystem,
	"cancelled":            ErrDataRootCancelled,
	"failed":               ErrDataRootAgentFailed,
}

// CodeForAgent returns the i18n code for an agent errorCode, and ErrDataRootAgentFailed for one it does not know.
func CodeForAgent(errorCode string) i18n.MsgCode {
	if c, ok := agentCodes[errorCode]; ok {
		return c
	}
	return ErrDataRootAgentFailed
}

// dataRootMessages holds the six translations of the codes above.
var dataRootMessages = i18n.Messages{
	i18n.EN: { //nolint:gosec // G101: i18n message text, not a credential
		ErrDataRootUnsupported:             "Data roots are not supported on this environment: it needs a Linux agent that reports data-root support, or the local socket",
		ErrDataRootInvalidPath:             "The data root must be an absolute path of at most 512 bytes with no control characters",
		ErrDataRootNotAbsolute:             "The data root must be an absolute path without \"..\" segments",
		ErrDataRootDeniedPath:              "That path is, contains or sits inside a system location (for example /, /etc, /var/lib/docker or the agent's own data) and cannot be a data root",
		ErrDataRootNotRootOwned:            "The data root and every folder above it must be owned by root",
		ErrDataRootWorldWritable:           "The data root and every folder above it must not be writable by everyone",
		ErrDataRootAncestorUnsafe:          "A folder above the data root can be changed by someone other than root, so the path cannot be trusted",
		ErrDataRootNotDirectory:            "The data root exists but is not a folder",
		ErrDataRootMissing:                 "The data root does not exist on the host; create the folder first",
		ErrDataRootNotWritable:             "The agent cannot write to the data root",
		ErrDataRootNotMounted:              "The agent runs in a container and cannot see this path on the host; recreate the agent with the folder mounted at the same path (-v <root>:<root>)",
		ErrDataRootRootMismatch:            "A data root bound into the helper is not the folder its path names on the host (the path is, or passes through, a symlink), so nothing was touched",
		ErrDataRootSymlinkInPath:           "The path goes through a symbolic link that leads somewhere else; use the real path",
		ErrDataRootTargetExists:            "The target folder already exists and is not empty",
		ErrDataRootNoSpace:                 "There is not enough free space on the target",
		ErrDataRootChecksumMismatch:        "The copy does not match the original, so nothing was switched over",
		ErrDataRootOldCopyChanged:          "The old copy was changed after the move, so it was kept instead of deleted",
		ErrDataRootHealthUnknown:           "Its health could not be read for 24 hours, so the old copy was kept and the environment released; check the workload, then delete the copy yourself",
		ErrDataRootInUse:                   "A container still uses a path inside this folder",
		ErrDataRootNameTaken:               "Another workload already uses that folder name under the data root",
		ErrDataRootReservedName:            "That folder name is reserved by McHarbor",
		ErrDataRootMoveRunning:             "A data root move is still running on this environment",
		ErrDataRootInvalidGrace:            "The grace period must be between 0 and 720 hours",
		ErrDataRootDemoMode:                "Data roots cannot be changed in demo mode",
		ErrDataRootAgentOffline:            "The agent of this environment is not connected, so the data root cannot be checked",
		ErrDataRootApplyFailed:             "The agent did not confirm the data root; it is saved but not applied yet",
		ErrDataRootSaveFailed:              "Could not save the data root",
		ErrDataRootLoadFailed:              "Could not load the data root",
		ErrDataRootAllocateFailed:          "Could not reserve a folder under the data root",
		ErrDataRootAgentFailed:             "The agent could not complete the data root request",
		ErrDataRootWarningsNotAcknowledged: "The path passed with warnings; review them and confirm to use it anyway",
		ErrDataRootNetworkFilesystem:       "The data root is on a network filesystem (NFS, SMB or FUSE); file ownership and locking may not behave as on a local disk",
		ErrDataRootCancelled:               "The agent stopped the data root request because it was cancelled",
		ErrDataRootDaemonNotLocal:          "This environment's Docker daemon does not run on the host McHarbor runs on, so a data root cannot be checked here",
		ErrDataRootNotSet:                  "There is no data root set on this environment, so there is nothing to move",
		ErrDataRootRootsOverlap:            "The new data root is the current one, or one of them sits inside the other",
		ErrDataRootNotMovable:              "One of the selected workloads cannot be moved; clear it and plan again",
		ErrDataRootPlanFailed:              "Could not work out what the data root move would take",
		ErrDataRootBrowseUnavailable:       "Folder browsing is not available on this environment: it needs the local socket or a Linux agent of this McHarbor version or newer. Type the path instead",
		ErrDataRootBrowseMissing:           "That folder does not exist on the host",
		ErrDataRootBrowseNotFolder:         "That path is not a folder on the host",
		ErrDataRootBrowseDenied:            "The agent is not allowed to read that folder",
		ErrDataRootBrowseFailed:            "Could not list the folders on the host",
		ErrDataRootMoveNotFound:            "The data root move was not found",
		ErrDataRootMoveItemNotFound:        "The workload was not found in this data root move",
		ErrDataRootNothingTicked:           "Select at least one workload to move",
		ErrDataRootMoveStartFailed:         "Could not start the data root move",
		ErrDataRootMoveLoadFailed:          "Could not load the data root moves",
		ErrDataRootItemNotKeepable:         "Only an old copy that is waiting for its scheduled delete can be kept",
		ErrDataRootItemNotDeletable:        "Only an old copy that is waiting for its delete or was kept can be deleted now",
		ErrDataRootDeleteFailed:            "Could not delete the old copy; it is still on disk",
		ErrDataRootKeepFailed:              "Could not keep the old copy",
		ErrDataRootStepUpParked:            "Held for approval: an API key cannot step up, so an operator who steps up for data_root.move must approve it",
		ErrDataRootInterrupted:             "McHarbor stopped while this workload was moving, so it was rolled back to its old folder",
		ErrDataRootStopFailed:              "The workload could not be stopped, so it was not moved",
		ErrDataRootRepointFailed:           "The workload could not be pointed at its new folder, so it was rolled back",
		ErrDataRootStartFailed:             "The workload did not start from its new folder, so it was rolled back",
		ErrDataRootUnhealthy:               "The workload was not healthy at the end of its 30-minute health window, so it was rolled back; changes made in that window are lost",
		ErrDataRootParticipantMissing:      "The module that manages this kind of workload is not available",
		ErrDataRootRestartFailed:           "The workload was rolled back but did not start again from its old folder",
		ErrDataRootRollbackFailed:          "The rollback could not finish; both copies were kept and the workload needs attention",
		ErrDataRootKeptByOperator:          "The old copy was kept on your request",
		ErrDataRootBackupFailed:            "The backup before deleting the old copy failed, so the old copy was kept",
		ErrDataRootPathsNotCommitted:       "The new folder is not yet recorded everywhere, so the old copy was kept",
		ErrDataRootManifestMismatch:        "The copy's checksum manifest does not match the agent's record, so the old copy was kept",
		ErrDataRootDelegateFailed:          "The plugin's own mover refused or failed; its data stays where it was",
		ErrDataRootParticipantForbidden:    "Your account lacks this plugin's own permission to list its workloads, so they are not in the plan; ask an administrator to grant it, then plan the move again",
		ErrDataRootParticipantUnavailable:  "This plugin could not list its workloads; they are left out of the plan",
		ErrDataRootRequesterInactive:       "Paused: the user who started this move no longer exists, is disabled or no longer holds data_root.move. Nothing more is done in their name until an administrator restores the account",
	},
	i18n.NL: { //nolint:gosec // G101: i18n message text, not a credential
		ErrDataRootUnsupported:             "Gegevensroots worden in deze omgeving niet ondersteund: er is een Linux-agent met ondersteuning voor gegevensroots nodig, of de lokale socket",
		ErrDataRootInvalidPath:             "De gegevensroot moet een absoluut pad van maximaal 512 bytes zijn zonder stuurtekens",
		ErrDataRootNotAbsolute:             "De gegevensroot moet een absoluut pad zijn zonder \"..\"-segmenten",
		ErrDataRootDeniedPath:              "Dit pad is een systeemlocatie, bevat er een of ligt erin (bijvoorbeeld /, /etc, /var/lib/docker of de eigen gegevens van de agent) en kan geen gegevensroot zijn",
		ErrDataRootNotRootOwned:            "De gegevensroot en elke map erboven moeten eigendom van root zijn",
		ErrDataRootWorldWritable:           "De gegevensroot en elke map erboven mogen niet voor iedereen schrijfbaar zijn",
		ErrDataRootAncestorUnsafe:          "Een map boven de gegevensroot kan door iemand anders dan root worden gewijzigd, dus het pad is niet te vertrouwen",
		ErrDataRootNotDirectory:            "De gegevensroot bestaat maar is geen map",
		ErrDataRootMissing:                 "De gegevensroot bestaat niet op de host; maak eerst de map aan",
		ErrDataRootNotWritable:             "De agent kan niet naar de gegevensroot schrijven",
		ErrDataRootNotMounted:              "De agent draait in een container en ziet dit pad niet op de host; maak de agent opnieuw aan met de map op hetzelfde pad aangekoppeld (-v <root>:<root>)",
		ErrDataRootRootMismatch:            "Een data-root die in de helper is gekoppeld is niet de map die het pad op de host aanwijst (het pad is of loopt via een symlink), dus er is niets aangeraakt",
		ErrDataRootSymlinkInPath:           "Het pad loopt via een symbolische link die naar een andere plek leidt; gebruik het echte pad",
		ErrDataRootTargetExists:            "De doelmap bestaat al en is niet leeg",
		ErrDataRootNoSpace:                 "Er is niet genoeg vrije ruimte op het doel",
		ErrDataRootChecksumMismatch:        "De kopie komt niet overeen met het origineel, dus er is niets omgeschakeld",
		ErrDataRootOldCopyChanged:          "De oude kopie is na de verplaatsing gewijzigd en is daarom bewaard in plaats van verwijderd",
		ErrDataRootHealthUnknown:           "De gezondheid kon 24 uur lang niet worden gelezen; de oude kopie is bewaard en de verplaatsing vrijgegeven. Controleer de workload en verwijder de kopie daarna zelf",
		ErrDataRootInUse:                   "Een container gebruikt nog een pad in deze map",
		ErrDataRootNameTaken:               "Een andere workload gebruikt die mapnaam al onder de gegevensroot",
		ErrDataRootReservedName:            "Deze mapnaam is gereserveerd door McHarbor",
		ErrDataRootMoveRunning:             "Er loopt nog een verplaatsing van de gegevensroot in deze omgeving",
		ErrDataRootInvalidGrace:            "De respijtperiode moet tussen 0 en 720 uur liggen",
		ErrDataRootDemoMode:                "Gegevensroots kunnen in de demomodus niet worden gewijzigd",
		ErrDataRootAgentOffline:            "De agent van deze omgeving is niet verbonden, dus de gegevensroot kan niet worden gecontroleerd",
		ErrDataRootApplyFailed:             "De agent heeft de gegevensroot niet bevestigd; die is opgeslagen maar nog niet toegepast",
		ErrDataRootSaveFailed:              "Kan de gegevensroot niet opslaan",
		ErrDataRootLoadFailed:              "Kan de gegevensroot niet laden",
		ErrDataRootAllocateFailed:          "Kan geen map onder de gegevensroot reserveren",
		ErrDataRootAgentFailed:             "De agent kon het verzoek voor de gegevensroot niet voltooien",
		ErrDataRootWarningsNotAcknowledged: "Het pad is goedgekeurd met waarschuwingen; bekijk ze en bevestig om het toch te gebruiken",
		ErrDataRootNetworkFilesystem:       "De gegevensroot staat op een netwerkbestandssysteem (NFS, SMB of FUSE); eigenaarschap en vergrendeling van bestanden werken mogelijk anders dan op een lokale schijf",
		ErrDataRootCancelled:               "De agent heeft het verzoek voor de gegevensroot gestopt omdat het werd geannuleerd",
		ErrDataRootDaemonNotLocal:          "De Docker-daemon van deze omgeving draait niet op de host waarop McHarbor draait, dus een gegevensroot kan hier niet worden gecontroleerd",
		ErrDataRootNotSet:                  "Er is in deze omgeving geen gegevensroot ingesteld, dus er valt niets te verplaatsen",
		ErrDataRootRootsOverlap:            "De nieuwe gegevensroot is de huidige, of de ene ligt binnen de andere",
		ErrDataRootNotMovable:              "Een van de geselecteerde workloads kan niet worden verplaatst; deselecteer deze en plan opnieuw",
		ErrDataRootPlanFailed:              "Kan niet bepalen wat de verplaatsing van de gegevensroot vergt",
		ErrDataRootBrowseUnavailable:       "Mappen bladeren is niet beschikbaar in deze omgeving: daarvoor is de lokale socket of een Linux-agent van deze McHarbor-versie of nieuwer nodig. Typ het pad in plaats daarvan",
		ErrDataRootBrowseMissing:           "Die map bestaat niet op de host",
		ErrDataRootBrowseNotFolder:         "Dat pad is geen map op de host",
		ErrDataRootBrowseDenied:            "De agent mag die map niet lezen",
		ErrDataRootBrowseFailed:            "De mappen op de host konden niet worden weergegeven",
		ErrDataRootMoveNotFound:            "De verplaatsing van de gegevensroot is niet gevonden",
		ErrDataRootMoveItemNotFound:        "De workload is niet gevonden in deze verplaatsing van de gegevensroot",
		ErrDataRootNothingTicked:           "Selecteer ten minste één workload om te verplaatsen",
		ErrDataRootMoveStartFailed:         "Kan de verplaatsing van de gegevensroot niet starten",
		ErrDataRootMoveLoadFailed:          "Kan de verplaatsingen van de gegevensroot niet laden",
		ErrDataRootItemNotKeepable:         "Alleen een oude kopie die op de geplande verwijdering wacht, kan worden bewaard",
		ErrDataRootItemNotDeletable:        "Alleen een oude kopie die op verwijdering wacht of is bewaard, kan nu worden verwijderd",
		ErrDataRootDeleteFailed:            "Kan de oude kopie niet verwijderen; ze staat nog op schijf",
		ErrDataRootKeepFailed:              "Kan de oude kopie niet bewaren",
		ErrDataRootStepUpParked:            "Wacht op goedkeuring: een API-sleutel kan zich niet opnieuw aanmelden, dus een operator die dat voor data_root.move doet, moet het goedkeuren",
		ErrDataRootInterrupted:             "McHarbor stopte terwijl deze workload werd verplaatst, dus is hij teruggezet naar zijn oude map",
		ErrDataRootStopFailed:              "De workload kon niet worden gestopt, dus is hij niet verplaatst",
		ErrDataRootRepointFailed:           "De workload kon niet naar zijn nieuwe map worden omgezet, dus is hij teruggezet",
		ErrDataRootStartFailed:             "De workload startte niet vanuit zijn nieuwe map, dus is hij teruggezet",
		ErrDataRootUnhealthy:               "De workload was aan het einde van zijn gezondheidsvenster van 30 minuten niet gezond, dus is hij teruggezet; wijzigingen in dat venster zijn verloren",
		ErrDataRootParticipantMissing:      "De module die dit soort workload beheert, is niet beschikbaar",
		ErrDataRootRestartFailed:           "De workload is teruggezet maar startte niet opnieuw vanuit zijn oude map",
		ErrDataRootRollbackFailed:          "Het terugzetten kon niet worden voltooid; beide kopieën zijn bewaard en de workload vraagt aandacht",
		ErrDataRootKeptByOperator:          "De oude kopie is op uw verzoek bewaard",
		ErrDataRootBackupFailed:            "De back-up vóór het verwijderen van de oude kopie is mislukt, dus is de oude kopie bewaard",
		ErrDataRootDelegateFailed:          "De eigen verplaatser van de plug-in weigerde of mislukte; de gegevens blijven waar ze waren",
		ErrDataRootParticipantForbidden:    "Je account mist de eigen rechten van deze plug-in om haar workloads te tonen, dus ze staan niet in het plan; vraag een beheerder ze toe te kennen en plan de verplaatsing opnieuw",
		ErrDataRootParticipantUnavailable:  "Deze plug-in kon haar workloads niet tonen; ze blijven buiten het plan",
		ErrDataRootRequesterInactive:       "Gepauzeerd: de gebruiker die deze verplaatsing startte bestaat niet meer, is uitgeschakeld of heeft data_root.move niet meer. Er gebeurt niets meer in zijn naam tot een beheerder het account herstelt",
		ErrDataRootPathsNotCommitted:       "De nieuwe map is nog niet overal vastgelegd, dus is de oude kopie bewaard",
		ErrDataRootManifestMismatch:        "Het checksummanifest van de kopie komt niet overeen met dat van de agent, dus is de oude kopie bewaard",
	},
	i18n.DE: { //nolint:gosec // G101: i18n message text, not a credential
		ErrDataRootUnsupported:             "Datenwurzeln werden in dieser Umgebung nicht unterstützt: sie benötigt einen Linux-Agenten mit Unterstützung für Datenwurzeln oder den lokalen Socket",
		ErrDataRootInvalidPath:             "Die Datenwurzel muss ein absoluter Pfad mit höchstens 512 Bytes ohne Steuerzeichen sein",
		ErrDataRootNotAbsolute:             "Die Datenwurzel muss ein absoluter Pfad ohne \"..\"-Segmente sein",
		ErrDataRootDeniedPath:              "Dieser Pfad ist ein Systemort, enthält einen oder liegt darin (zum Beispiel /, /etc, /var/lib/docker oder die eigenen Daten des Agenten) und kann keine Datenwurzel sein",
		ErrDataRootNotRootOwned:            "Die Datenwurzel und jeder übergeordnete Ordner müssen root gehören",
		ErrDataRootWorldWritable:           "Die Datenwurzel und jeder übergeordnete Ordner dürfen nicht für alle beschreibbar sein",
		ErrDataRootAncestorUnsafe:          "Ein Ordner oberhalb der Datenwurzel kann von jemand anderem als root geändert werden, daher ist dem Pfad nicht zu trauen",
		ErrDataRootNotDirectory:            "Die Datenwurzel existiert, ist aber kein Ordner",
		ErrDataRootMissing:                 "Die Datenwurzel existiert auf dem Host nicht; legen Sie den Ordner zuerst an",
		ErrDataRootNotWritable:             "Der Agent kann nicht in die Datenwurzel schreiben",
		ErrDataRootNotMounted:              "Der Agent läuft in einem Container und sieht diesen Pfad auf dem Host nicht; erstellen Sie den Agenten neu, mit dem Ordner am selben Pfad eingebunden (-v <root>:<root>)",
		ErrDataRootRootMismatch:            "Ein in den Helfer eingebundenes Datenverzeichnis ist nicht der Ordner, den sein Pfad auf dem Host bezeichnet (der Pfad ist oder durchläuft einen Symlink); es wurde nichts verändert",
		ErrDataRootSymlinkInPath:           "Der Pfad führt über einen symbolischen Link an eine andere Stelle; verwenden Sie den echten Pfad",
		ErrDataRootTargetExists:            "Der Zielordner existiert bereits und ist nicht leer",
		ErrDataRootNoSpace:                 "Auf dem Ziel ist nicht genug freier Speicherplatz vorhanden",
		ErrDataRootChecksumMismatch:        "Die Kopie stimmt nicht mit dem Original überein, daher wurde nichts umgeschaltet",
		ErrDataRootOldCopyChanged:          "Die alte Kopie wurde nach dem Verschieben geändert und wurde deshalb behalten statt gelöscht",
		ErrDataRootHealthUnknown:           "Der Zustand ließ sich 24 Stunden lang nicht lesen; die alte Kopie wurde behalten und die Umgebung freigegeben. Prüfen Sie den Workload und löschen Sie die Kopie dann selbst",
		ErrDataRootInUse:                   "Ein Container verwendet noch einen Pfad in diesem Ordner",
		ErrDataRootNameTaken:               "Ein anderer Workload verwendet diesen Ordnernamen unter der Datenwurzel bereits",
		ErrDataRootReservedName:            "Dieser Ordnername ist von McHarbor reserviert",
		ErrDataRootMoveRunning:             "In dieser Umgebung läuft noch eine Verschiebung der Datenwurzel",
		ErrDataRootInvalidGrace:            "Die Karenzzeit muss zwischen 0 und 720 Stunden liegen",
		ErrDataRootDemoMode:                "Datenwurzeln können im Demomodus nicht geändert werden",
		ErrDataRootAgentOffline:            "Der Agent dieser Umgebung ist nicht verbunden, daher kann die Datenwurzel nicht geprüft werden",
		ErrDataRootApplyFailed:             "Der Agent hat die Datenwurzel nicht bestätigt; sie ist gespeichert, aber noch nicht angewendet",
		ErrDataRootSaveFailed:              "Die Datenwurzel konnte nicht gespeichert werden",
		ErrDataRootLoadFailed:              "Die Datenwurzel konnte nicht geladen werden",
		ErrDataRootAllocateFailed:          "Unter der Datenwurzel konnte kein Ordner reserviert werden",
		ErrDataRootAgentFailed:             "Der Agent konnte die Datenwurzel-Anfrage nicht abschließen",
		ErrDataRootWarningsNotAcknowledged: "Der Pfad wurde mit Warnungen akzeptiert; prüfen Sie sie und bestätigen Sie, um ihn trotzdem zu verwenden",
		ErrDataRootNetworkFilesystem:       "Die Datenwurzel liegt auf einem Netzwerkdateisystem (NFS, SMB oder FUSE); Dateibesitz und Sperren verhalten sich möglicherweise anders als auf einer lokalen Festplatte",
		ErrDataRootCancelled:               "Der Agent hat die Datenwurzel-Anfrage beendet, weil sie abgebrochen wurde",
		ErrDataRootDaemonNotLocal:          "Der Docker-Daemon dieser Umgebung läuft nicht auf dem Host, auf dem McHarbor läuft, daher kann hier keine Datenwurzel geprüft werden",
		ErrDataRootNotSet:                  "In dieser Umgebung ist kein Datenstamm festgelegt, daher gibt es nichts zu verschieben",
		ErrDataRootRootsOverlap:            "Der neue Datenstamm ist der aktuelle, oder einer liegt im anderen",
		ErrDataRootNotMovable:              "Einer der ausgewählten Workloads kann nicht verschoben werden; heben Sie die Auswahl auf und planen Sie erneut",
		ErrDataRootPlanFailed:              "Der Aufwand für das Verschieben des Datenstamms konnte nicht ermittelt werden",
		ErrDataRootBrowseUnavailable:       "Das Durchsuchen von Ordnern ist in dieser Umgebung nicht verfügbar: Es braucht den lokalen Socket oder einen Linux-Agenten dieser McHarbor-Version oder neuer. Geben Sie den Pfad stattdessen ein",
		ErrDataRootBrowseMissing:           "Dieser Ordner existiert auf dem Host nicht",
		ErrDataRootBrowseNotFolder:         "Dieser Pfad ist auf dem Host kein Ordner",
		ErrDataRootBrowseDenied:            "Der Agent darf diesen Ordner nicht lesen",
		ErrDataRootBrowseFailed:            "Die Ordner auf dem Host konnten nicht aufgelistet werden",
		ErrDataRootMoveNotFound:            "Die Verschiebung des Datenstamms wurde nicht gefunden",
		ErrDataRootMoveItemNotFound:        "Der Workload wurde in dieser Verschiebung des Datenstamms nicht gefunden",
		ErrDataRootNothingTicked:           "Wählen Sie mindestens einen Workload zum Verschieben aus",
		ErrDataRootMoveStartFailed:         "Die Verschiebung des Datenstamms konnte nicht gestartet werden",
		ErrDataRootMoveLoadFailed:          "Die Verschiebungen des Datenstamms konnten nicht geladen werden",
		ErrDataRootItemNotKeepable:         "Nur eine alte Kopie, die auf ihre geplante Löschung wartet, kann behalten werden",
		ErrDataRootItemNotDeletable:        "Nur eine alte Kopie, die auf ihre Löschung wartet oder behalten wurde, kann jetzt gelöscht werden",
		ErrDataRootDeleteFailed:            "Die alte Kopie konnte nicht gelöscht werden; sie liegt noch auf dem Datenträger",
		ErrDataRootKeepFailed:              "Die alte Kopie konnte nicht behalten werden",
		ErrDataRootStepUpParked:            "Wartet auf Freigabe: Ein API-Schlüssel kann sich nicht erneut authentifizieren, daher muss eine Person mit erneuter Anmeldung für data_root.move zustimmen",
		ErrDataRootInterrupted:             "McHarbor wurde beendet, während dieser Workload verschoben wurde, daher wurde er auf seinen alten Ordner zurückgesetzt",
		ErrDataRootStopFailed:              "Der Workload konnte nicht gestoppt werden und wurde daher nicht verschoben",
		ErrDataRootRepointFailed:           "Der Workload konnte nicht auf seinen neuen Ordner umgestellt werden und wurde daher zurückgesetzt",
		ErrDataRootStartFailed:             "Der Workload startete nicht aus seinem neuen Ordner und wurde daher zurückgesetzt",
		ErrDataRootUnhealthy:               "Der Workload war am Ende seines 30-minütigen Integritätsfensters nicht gesund und wurde daher zurückgesetzt; Änderungen in diesem Fenster gehen verloren",
		ErrDataRootParticipantMissing:      "Das Modul, das diese Art von Workload verwaltet, ist nicht verfügbar",
		ErrDataRootRestartFailed:           "Der Workload wurde zurückgesetzt, startete aber nicht wieder aus seinem alten Ordner",
		ErrDataRootRollbackFailed:          "Das Zurücksetzen konnte nicht abgeschlossen werden; beide Kopien wurden behalten und der Workload braucht Aufmerksamkeit",
		ErrDataRootKeptByOperator:          "Die alte Kopie wurde auf Ihren Wunsch behalten",
		ErrDataRootBackupFailed:            "Die Sicherung vor dem Löschen der alten Kopie ist fehlgeschlagen, daher wurde die alte Kopie behalten",
		ErrDataRootDelegateFailed:          "Der eigene Verschiebevorgang des Plugins wurde abgelehnt oder ist fehlgeschlagen; seine Daten bleiben, wo sie waren",
		ErrDataRootParticipantForbidden:    "Ihrem Konto fehlt die eigene Berechtigung dieses Plugins zum Auflisten seiner Workloads, daher fehlen sie im Plan; bitten Sie einen Administrator, sie zu erteilen, und planen Sie die Verschiebung erneut",
		ErrDataRootParticipantUnavailable:  "Dieses Plugin konnte seine Workloads nicht auflisten; sie bleiben außerhalb des Plans",
		ErrDataRootRequesterInactive:       "Pausiert: Der Benutzer, der diesen Umzug gestartet hat, existiert nicht mehr, ist deaktiviert oder hat data_root.move nicht mehr. In seinem Namen geschieht nichts mehr, bis ein Administrator das Konto wiederherstellt",
		ErrDataRootPathsNotCommitted:       "Der neue Ordner ist noch nicht überall eingetragen, daher wurde die alte Kopie behalten",
		ErrDataRootManifestMismatch:        "Das Prüfsummenmanifest der Kopie stimmt nicht mit dem des Agenten überein, daher wurde die alte Kopie behalten",
	},
	i18n.ES: { //nolint:gosec // G101: i18n message text, not a credential
		ErrDataRootUnsupported:             "Las raíces de datos no son compatibles con este entorno: requiere un agente Linux que informe de esa compatibilidad, o el socket local",
		ErrDataRootInvalidPath:             "La raíz de datos debe ser una ruta absoluta de como máximo 512 bytes sin caracteres de control",
		ErrDataRootNotAbsolute:             "La raíz de datos debe ser una ruta absoluta sin segmentos \"..\"",
		ErrDataRootDeniedPath:              "Esa ruta es una ubicación del sistema, contiene una o está dentro de una (por ejemplo /, /etc, /var/lib/docker o los datos propios del agente) y no puede ser una raíz de datos",
		ErrDataRootNotRootOwned:            "La raíz de datos y cada carpeta superior deben pertenecer a root",
		ErrDataRootWorldWritable:           "La raíz de datos y cada carpeta superior no deben ser escribibles por todos",
		ErrDataRootAncestorUnsafe:          "Una carpeta por encima de la raíz de datos puede ser modificada por alguien que no es root, así que la ruta no es de fiar",
		ErrDataRootNotDirectory:            "La raíz de datos existe pero no es una carpeta",
		ErrDataRootMissing:                 "La raíz de datos no existe en el host; cree primero la carpeta",
		ErrDataRootNotWritable:             "El agente no puede escribir en la raíz de datos",
		ErrDataRootNotMounted:              "El agente se ejecuta en un contenedor y no ve esta ruta del host; vuelva a crear el agente con la carpeta montada en la misma ruta (-v <root>:<root>)",
		ErrDataRootRootMismatch:            "Una raíz de datos montada en el asistente no es la carpeta que su ruta indica en el host (la ruta es o atraviesa un enlace simbólico), así que no se tocó nada",
		ErrDataRootSymlinkInPath:           "La ruta pasa por un enlace simbólico que lleva a otro sitio; use la ruta real",
		ErrDataRootTargetExists:            "La carpeta de destino ya existe y no está vacía",
		ErrDataRootNoSpace:                 "No hay espacio libre suficiente en el destino",
		ErrDataRootChecksumMismatch:        "La copia no coincide con el original, así que no se cambió nada",
		ErrDataRootOldCopyChanged:          "La copia antigua se modificó después del traslado, así que se conservó en lugar de borrarse",
		ErrDataRootHealthUnknown:           "Su estado no se pudo leer durante 24 horas, así que se conservó la copia antigua y se liberó el entorno; revise la carga de trabajo y luego borre la copia usted mismo",
		ErrDataRootInUse:                   "Un contenedor sigue usando una ruta dentro de esta carpeta",
		ErrDataRootNameTaken:               "Otra carga de trabajo ya usa ese nombre de carpeta bajo la raíz de datos",
		ErrDataRootReservedName:            "Ese nombre de carpeta está reservado por McHarbor",
		ErrDataRootMoveRunning:             "Todavía hay un traslado de la raíz de datos en curso en este entorno",
		ErrDataRootInvalidGrace:            "El periodo de gracia debe estar entre 0 y 720 horas",
		ErrDataRootDemoMode:                "Las raíces de datos no se pueden cambiar en el modo de demostración",
		ErrDataRootAgentOffline:            "El agente de este entorno no está conectado, así que no se puede comprobar la raíz de datos",
		ErrDataRootApplyFailed:             "El agente no confirmó la raíz de datos; está guardada pero aún no aplicada",
		ErrDataRootSaveFailed:              "No se pudo guardar la raíz de datos",
		ErrDataRootLoadFailed:              "No se pudo cargar la raíz de datos",
		ErrDataRootAllocateFailed:          "No se pudo reservar una carpeta bajo la raíz de datos",
		ErrDataRootAgentFailed:             "El agente no pudo completar la solicitud de la raíz de datos",
		ErrDataRootWarningsNotAcknowledged: "La ruta se aceptó con advertencias; revíselas y confirme para usarla de todos modos",
		ErrDataRootNetworkFilesystem:       "La raíz de datos está en un sistema de archivos de red (NFS, SMB o FUSE); la propiedad y el bloqueo de archivos pueden no comportarse como en un disco local",
		ErrDataRootCancelled:               "El agente detuvo la solicitud de la raíz de datos porque se canceló",
		ErrDataRootDaemonNotLocal:          "El daemon de Docker de este entorno no se ejecuta en el host donde se ejecuta McHarbor, por lo que aquí no se puede comprobar una raíz de datos",
		ErrDataRootNotSet:                  "No hay ninguna raíz de datos definida en este entorno, así que no hay nada que mover",
		ErrDataRootRootsOverlap:            "La nueva raíz de datos es la actual, o una está dentro de la otra",
		ErrDataRootNotMovable:              "Una de las cargas de trabajo seleccionadas no se puede mover; desmárquela y vuelva a planificar",
		ErrDataRootPlanFailed:              "No se pudo determinar lo que supondría mover la raíz de datos",
		ErrDataRootBrowseUnavailable:       "La exploración de carpetas no está disponible en este entorno: necesita el socket local o un agente Linux de esta versión de McHarbor o posterior. Escriba la ruta en su lugar",
		ErrDataRootBrowseMissing:           "Esa carpeta no existe en el host",
		ErrDataRootBrowseNotFolder:         "Esa ruta no es una carpeta en el host",
		ErrDataRootBrowseDenied:            "El agente no tiene permiso para leer esa carpeta",
		ErrDataRootBrowseFailed:            "No se pudieron listar las carpetas del host",
		ErrDataRootMoveNotFound:            "No se encontró el traslado de la raíz de datos",
		ErrDataRootMoveItemNotFound:        "No se encontró la carga de trabajo en este traslado de la raíz de datos",
		ErrDataRootNothingTicked:           "Seleccione al menos una carga de trabajo para trasladar",
		ErrDataRootMoveStartFailed:         "No se pudo iniciar el traslado de la raíz de datos",
		ErrDataRootMoveLoadFailed:          "No se pudieron cargar los traslados de la raíz de datos",
		ErrDataRootItemNotKeepable:         "Solo se puede conservar una copia antigua que espera su eliminación programada",
		ErrDataRootItemNotDeletable:        "Solo se puede eliminar ahora una copia antigua que espera su eliminación o que se conservó",
		ErrDataRootDeleteFailed:            "No se pudo eliminar la copia antigua; sigue en el disco",
		ErrDataRootKeepFailed:              "No se pudo conservar la copia antigua",
		ErrDataRootStepUpParked:            "Pendiente de aprobación: una clave de API no puede reautenticarse, así que debe aprobarlo un operador que se reautentique para data_root.move",
		ErrDataRootInterrupted:             "McHarbor se detuvo mientras esta carga de trabajo se trasladaba, así que se revirtió a su carpeta antigua",
		ErrDataRootStopFailed:              "No se pudo detener la carga de trabajo, así que no se trasladó",
		ErrDataRootRepointFailed:           "No se pudo apuntar la carga de trabajo a su nueva carpeta, así que se revirtió",
		ErrDataRootStartFailed:             "La carga de trabajo no arrancó desde su nueva carpeta, así que se revirtió",
		ErrDataRootUnhealthy:               "La carga de trabajo no estaba sana al final de su ventana de salud de 30 minutos, así que se revirtió; los cambios hechos en esa ventana se pierden",
		ErrDataRootParticipantMissing:      "El módulo que gestiona este tipo de carga de trabajo no está disponible",
		ErrDataRootRestartFailed:           "La carga de trabajo se revirtió pero no volvió a arrancar desde su carpeta antigua",
		ErrDataRootRollbackFailed:          "La reversión no pudo terminar; se conservaron ambas copias y la carga de trabajo necesita atención",
		ErrDataRootKeptByOperator:          "La copia antigua se conservó a petición suya",
		ErrDataRootBackupFailed:            "La copia de seguridad previa a la eliminación de la copia antigua falló, así que se conservó la copia antigua",
		ErrDataRootDelegateFailed:          "El propio proceso de traslado del complemento se negó o falló; sus datos siguen donde estaban",
		ErrDataRootParticipantForbidden:    "Tu cuenta no tiene el permiso propio de este complemento para listar sus cargas de trabajo, así que no figuran en el plan; pide a un administrador que lo conceda y vuelve a planificar el traslado",
		ErrDataRootParticipantUnavailable:  "Este complemento no pudo listar sus cargas de trabajo; quedan fuera del plan",
		ErrDataRootRequesterInactive:       "En pausa: el usuario que inició este traslado ya no existe, está deshabilitado o ya no tiene data_root.move. No se hace nada más en su nombre hasta que un administrador restaure la cuenta",
		ErrDataRootPathsNotCommitted:       "La nueva carpeta aún no está registrada en todas partes, así que se conservó la copia antigua",
		ErrDataRootManifestMismatch:        "El manifiesto de sumas de comprobación de la copia no coincide con el del agente, así que se conservó la copia antigua",
	},
	i18n.FR: { //nolint:gosec // G101: i18n message text, not a credential
		ErrDataRootUnsupported:             "Les racines de données ne sont pas prises en charge dans cet environnement : il faut un agent Linux qui les annonce, ou le socket local",
		ErrDataRootInvalidPath:             "La racine de données doit être un chemin absolu de 512 octets au plus, sans caractère de contrôle",
		ErrDataRootNotAbsolute:             "La racine de données doit être un chemin absolu sans segment \"..\"",
		ErrDataRootDeniedPath:              "Ce chemin est un emplacement système, en contient un ou s'y trouve (par exemple /, /etc, /var/lib/docker ou les données propres de l'agent) et ne peut pas être une racine de données",
		ErrDataRootNotRootOwned:            "La racine de données et chaque dossier au-dessus doivent appartenir à root",
		ErrDataRootWorldWritable:           "La racine de données et chaque dossier au-dessus ne doivent pas être accessibles en écriture à tous",
		ErrDataRootAncestorUnsafe:          "Un dossier au-dessus de la racine de données peut être modifié par quelqu'un d'autre que root, le chemin n'est donc pas fiable",
		ErrDataRootNotDirectory:            "La racine de données existe mais n'est pas un dossier",
		ErrDataRootMissing:                 "La racine de données n'existe pas sur l'hôte ; créez d'abord le dossier",
		ErrDataRootNotWritable:             "L'agent ne peut pas écrire dans la racine de données",
		ErrDataRootNotMounted:              "L'agent s'exécute dans un conteneur et ne voit pas ce chemin de l'hôte ; recréez l'agent avec le dossier monté au même chemin (-v <root>:<root>)",
		ErrDataRootRootMismatch:            "Une racine de données montée dans l'assistant n'est pas le dossier que son chemin désigne sur l'hôte (le chemin est ou traverse un lien symbolique) ; rien n'a été modifié",
		ErrDataRootSymlinkInPath:           "Le chemin passe par un lien symbolique qui mène ailleurs ; utilisez le chemin réel",
		ErrDataRootTargetExists:            "Le dossier cible existe déjà et n'est pas vide",
		ErrDataRootNoSpace:                 "Il n'y a pas assez d'espace libre sur la cible",
		ErrDataRootChecksumMismatch:        "La copie ne correspond pas à l'original, rien n'a donc été basculé",
		ErrDataRootOldCopyChanged:          "L'ancienne copie a été modifiée après le déplacement ; elle a été conservée au lieu d'être supprimée",
		ErrDataRootHealthUnknown:           "Son état n'a pas pu être lu pendant 24 heures ; l'ancienne copie a été conservée et l'environnement libéré. Vérifiez la charge de travail, puis supprimez la copie vous-même",
		ErrDataRootInUse:                   "Un conteneur utilise encore un chemin dans ce dossier",
		ErrDataRootNameTaken:               "Une autre charge de travail utilise déjà ce nom de dossier sous la racine de données",
		ErrDataRootReservedName:            "Ce nom de dossier est réservé par McHarbor",
		ErrDataRootMoveRunning:             "Un déplacement de la racine de données est encore en cours dans cet environnement",
		ErrDataRootInvalidGrace:            "Le délai de grâce doit être compris entre 0 et 720 heures",
		ErrDataRootDemoMode:                "Les racines de données ne peuvent pas être modifiées en mode démo",
		ErrDataRootAgentOffline:            "L'agent de cet environnement n'est pas connecté, la racine de données ne peut donc pas être vérifiée",
		ErrDataRootApplyFailed:             "L'agent n'a pas confirmé la racine de données ; elle est enregistrée mais pas encore appliquée",
		ErrDataRootSaveFailed:              "Impossible d'enregistrer la racine de données",
		ErrDataRootLoadFailed:              "Impossible de charger la racine de données",
		ErrDataRootAllocateFailed:          "Impossible de réserver un dossier sous la racine de données",
		ErrDataRootAgentFailed:             "L'agent n'a pas pu terminer la demande de racine de données",
		ErrDataRootWarningsNotAcknowledged: "Le chemin est accepté avec des avertissements ; examinez-les et confirmez pour l'utiliser quand même",
		ErrDataRootNetworkFilesystem:       "La racine de données se trouve sur un système de fichiers réseau (NFS, SMB ou FUSE) ; la propriété et le verrouillage des fichiers peuvent se comporter autrement que sur un disque local",
		ErrDataRootCancelled:               "L'agent a arrêté la demande de racine de données parce qu'elle a été annulée",
		ErrDataRootDaemonNotLocal:          "Le démon Docker de cet environnement ne s'exécute pas sur l'hôte de McHarbor, une racine de données ne peut donc pas être vérifiée ici",
		ErrDataRootNotSet:                  "Aucune racine de données n'est définie dans cet environnement, il n'y a donc rien à déplacer",
		ErrDataRootRootsOverlap:            "La nouvelle racine de données est l'actuelle, ou l'une se trouve dans l'autre",
		ErrDataRootNotMovable:              "L'une des charges de travail sélectionnées ne peut pas être déplacée ; désélectionnez-la et planifiez à nouveau",
		ErrDataRootPlanFailed:              "Impossible de déterminer ce que nécessiterait le déplacement de la racine de données",
		ErrDataRootBrowseUnavailable:       "La navigation dans les dossiers n’est pas disponible dans cet environnement : elle nécessite le socket local ou un agent Linux de cette version de McHarbor ou plus récente. Saisissez plutôt le chemin",
		ErrDataRootBrowseMissing:           "Ce dossier n’existe pas sur l’hôte",
		ErrDataRootBrowseNotFolder:         "Ce chemin n’est pas un dossier sur l’hôte",
		ErrDataRootBrowseDenied:            "L’agent n’est pas autorisé à lire ce dossier",
		ErrDataRootBrowseFailed:            "Impossible de lister les dossiers de l’hôte",
		ErrDataRootMoveNotFound:            "Le déplacement de la racine de données est introuvable",
		ErrDataRootMoveItemNotFound:        "La charge de travail est introuvable dans ce déplacement de la racine de données",
		ErrDataRootNothingTicked:           "Sélectionnez au moins une charge de travail à déplacer",
		ErrDataRootMoveStartFailed:         "Impossible de démarrer le déplacement de la racine de données",
		ErrDataRootMoveLoadFailed:          "Impossible de charger les déplacements de la racine de données",
		ErrDataRootItemNotKeepable:         "Seule une ancienne copie en attente de sa suppression planifiée peut être conservée",
		ErrDataRootItemNotDeletable:        "Seule une ancienne copie en attente de suppression ou conservée peut être supprimée maintenant",
		ErrDataRootDeleteFailed:            "Impossible de supprimer l'ancienne copie ; elle est toujours sur le disque",
		ErrDataRootKeepFailed:              "Impossible de conserver l'ancienne copie",
		ErrDataRootStepUpParked:            "En attente d'approbation : une clé d'API ne peut pas se réauthentifier, un opérateur qui se réauthentifie pour data_root.move doit donc l'approuver",
		ErrDataRootInterrupted:             "McHarbor s'est arrêté pendant le déplacement de cette charge de travail, elle a donc été ramenée à son ancien dossier",
		ErrDataRootStopFailed:              "La charge de travail n'a pas pu être arrêtée, elle n'a donc pas été déplacée",
		ErrDataRootRepointFailed:           "La charge de travail n'a pas pu être redirigée vers son nouveau dossier, elle a donc été ramenée",
		ErrDataRootStartFailed:             "La charge de travail n'a pas démarré depuis son nouveau dossier, elle a donc été ramenée",
		ErrDataRootUnhealthy:               "La charge de travail n'était pas saine à la fin de sa fenêtre de santé de 30 minutes, elle a donc été ramenée ; les modifications faites pendant cette fenêtre sont perdues",
		ErrDataRootParticipantMissing:      "Le module qui gère ce type de charge de travail n'est pas disponible",
		ErrDataRootRestartFailed:           "La charge de travail a été ramenée mais n'a pas redémarré depuis son ancien dossier",
		ErrDataRootRollbackFailed:          "Le retour arrière n'a pas pu aboutir ; les deux copies ont été conservées et la charge de travail demande votre attention",
		ErrDataRootKeptByOperator:          "L'ancienne copie a été conservée à votre demande",
		ErrDataRootBackupFailed:            "La sauvegarde précédant la suppression de l'ancienne copie a échoué, l'ancienne copie a donc été conservée",
		ErrDataRootDelegateFailed:          "Le déplacement propre au plugin a été refusé ou a échoué ; ses données restent où elles étaient",
		ErrDataRootParticipantForbidden:    "Votre compte n'a pas l'autorisation propre à ce plugin pour lister ses charges de travail, elles ne figurent donc pas dans le plan ; demandez à un administrateur de l'accorder, puis planifiez à nouveau le déplacement",
		ErrDataRootParticipantUnavailable:  "Ce plugin n'a pas pu lister ses charges de travail ; elles sont exclues du plan",
		ErrDataRootRequesterInactive:       "En pause : l'utilisateur qui a lancé ce déplacement n'existe plus, est désactivé ou ne détient plus data_root.move. Plus rien n'est fait en son nom tant qu'un administrateur n'a pas rétabli le compte",
		ErrDataRootPathsNotCommitted:       "Le nouveau dossier n'est pas encore enregistré partout, l'ancienne copie a donc été conservée",
		ErrDataRootManifestMismatch:        "Le manifeste des sommes de contrôle de la copie ne correspond pas à celui de l'agent, l'ancienne copie a donc été conservée",
	},
	i18n.PT: { //nolint:gosec // G101: i18n message text, not a credential
		ErrDataRootUnsupported:             "As raízes de dados não são suportadas neste ambiente: é necessário um agente Linux que as declare, ou o socket local",
		ErrDataRootInvalidPath:             "A raiz de dados deve ser um caminho absoluto de no máximo 512 bytes, sem caracteres de controlo",
		ErrDataRootNotAbsolute:             "A raiz de dados deve ser um caminho absoluto sem segmentos \"..\"",
		ErrDataRootDeniedPath:              "Esse caminho é uma localização do sistema, contém uma ou está dentro de uma (por exemplo /, /etc, /var/lib/docker ou os dados próprios do agente) e não pode ser uma raiz de dados",
		ErrDataRootNotRootOwned:            "A raiz de dados e cada pasta acima dela devem pertencer ao root",
		ErrDataRootWorldWritable:           "A raiz de dados e cada pasta acima dela não devem ser graváveis por todos",
		ErrDataRootAncestorUnsafe:          "Uma pasta acima da raiz de dados pode ser alterada por alguém que não é o root, por isso o caminho não é de confiança",
		ErrDataRootNotDirectory:            "A raiz de dados existe mas não é uma pasta",
		ErrDataRootMissing:                 "A raiz de dados não existe no anfitrião; crie primeiro a pasta",
		ErrDataRootNotWritable:             "O agente não consegue escrever na raiz de dados",
		ErrDataRootNotMounted:              "O agente corre num contentor e não vê este caminho do anfitrião; recrie o agente com a pasta montada no mesmo caminho (-v <root>:<root>)",
		ErrDataRootRootMismatch:            "Uma raiz de dados montada no auxiliar não é a pasta que o seu caminho indica no anfitrião (o caminho é ou atravessa uma ligação simbólica), por isso nada foi alterado",
		ErrDataRootSymlinkInPath:           "O caminho passa por uma ligação simbólica que leva a outro sítio; use o caminho real",
		ErrDataRootTargetExists:            "A pasta de destino já existe e não está vazia",
		ErrDataRootNoSpace:                 "Não há espaço livre suficiente no destino",
		ErrDataRootChecksumMismatch:        "A cópia não corresponde ao original, por isso nada foi comutado",
		ErrDataRootOldCopyChanged:          "A cópia antiga foi alterada após a mudança, por isso foi mantida em vez de apagada",
		ErrDataRootHealthUnknown:           "O estado não pôde ser lido durante 24 horas, por isso a cópia antiga foi mantida e o ambiente libertado; verifique a carga de trabalho e depois apague a cópia",
		ErrDataRootInUse:                   "Um contentor ainda usa um caminho dentro desta pasta",
		ErrDataRootNameTaken:               "Outra carga de trabalho já usa esse nome de pasta sob a raiz de dados",
		ErrDataRootReservedName:            "Esse nome de pasta está reservado pelo McHarbor",
		ErrDataRootMoveRunning:             "Ainda há uma mudança da raiz de dados em curso neste ambiente",
		ErrDataRootInvalidGrace:            "O período de tolerância deve estar entre 0 e 720 horas",
		ErrDataRootDemoMode:                "As raízes de dados não podem ser alteradas no modo de demonstração",
		ErrDataRootAgentOffline:            "O agente deste ambiente não está ligado, por isso a raiz de dados não pode ser verificada",
		ErrDataRootApplyFailed:             "O agente não confirmou a raiz de dados; está guardada mas ainda não aplicada",
		ErrDataRootSaveFailed:              "Não foi possível guardar a raiz de dados",
		ErrDataRootLoadFailed:              "Não foi possível carregar a raiz de dados",
		ErrDataRootAllocateFailed:          "Não foi possível reservar uma pasta sob a raiz de dados",
		ErrDataRootAgentFailed:             "O agente não conseguiu concluir o pedido da raiz de dados",
		ErrDataRootWarningsNotAcknowledged: "O caminho foi aceite com avisos; reveja-os e confirme para o usar mesmo assim",
		ErrDataRootNetworkFilesystem:       "A raiz de dados está num sistema de ficheiros de rede (NFS, SMB ou FUSE); a propriedade e o bloqueio de ficheiros podem não se comportar como num disco local",
		ErrDataRootCancelled:               "O agente parou o pedido da raiz de dados porque foi cancelado",
		ErrDataRootDaemonNotLocal:          "O daemon Docker deste ambiente não é executado no host onde o McHarbor é executado, por isso não é possível verificar uma raiz de dados aqui",
		ErrDataRootNotSet:                  "Não há nenhuma raiz de dados definida neste ambiente, por isso não há nada para mover",
		ErrDataRootRootsOverlap:            "A nova raiz de dados é a atual, ou uma está dentro da outra",
		ErrDataRootNotMovable:              "Uma das cargas de trabalho selecionadas não pode ser movida; desmarque-a e planeie novamente",
		ErrDataRootPlanFailed:              "Não foi possível determinar o que a mudança da raiz de dados implicaria",
		ErrDataRootBrowseUnavailable:       "A navegação de pastas não está disponível neste ambiente: requer o socket local ou um agente Linux desta versão do McHarbor ou mais recente. Digite o caminho em vez disso",
		ErrDataRootBrowseMissing:           "Essa pasta não existe no host",
		ErrDataRootBrowseNotFolder:         "Esse caminho não é uma pasta no host",
		ErrDataRootBrowseDenied:            "O agente não tem permissão para ler essa pasta",
		ErrDataRootBrowseFailed:            "Não foi possível listar as pastas do host",
		ErrDataRootMoveNotFound:            "A mudança da raiz de dados não foi encontrada",
		ErrDataRootMoveItemNotFound:        "A carga de trabalho não foi encontrada nesta mudança da raiz de dados",
		ErrDataRootNothingTicked:           "Selecione pelo menos uma carga de trabalho para mover",
		ErrDataRootMoveStartFailed:         "Não foi possível iniciar a mudança da raiz de dados",
		ErrDataRootMoveLoadFailed:          "Não foi possível carregar as mudanças da raiz de dados",
		ErrDataRootItemNotKeepable:         "Só pode ser mantida uma cópia antiga que aguarda a eliminação agendada",
		ErrDataRootItemNotDeletable:        "Só pode ser eliminada agora uma cópia antiga que aguarda a eliminação ou que foi mantida",
		ErrDataRootDeleteFailed:            "Não foi possível eliminar a cópia antiga; continua no disco",
		ErrDataRootKeepFailed:              "Não foi possível manter a cópia antiga",
		ErrDataRootStepUpParked:            "A aguardar aprovação: uma chave de API não pode reautenticar-se, por isso um operador que se reautentique para data_root.move tem de aprovar",
		ErrDataRootInterrupted:             "O McHarbor parou enquanto esta carga de trabalho era movida, por isso foi revertida para a sua pasta antiga",
		ErrDataRootStopFailed:              "Não foi possível parar a carga de trabalho, por isso não foi movida",
		ErrDataRootRepointFailed:           "Não foi possível apontar a carga de trabalho para a sua nova pasta, por isso foi revertida",
		ErrDataRootStartFailed:             "A carga de trabalho não arrancou a partir da sua nova pasta, por isso foi revertida",
		ErrDataRootUnhealthy:               "A carga de trabalho não estava saudável no fim da sua janela de saúde de 30 minutos, por isso foi revertida; as alterações feitas nessa janela perdem-se",
		ErrDataRootParticipantMissing:      "O módulo que gere este tipo de carga de trabalho não está disponível",
		ErrDataRootRestartFailed:           "A carga de trabalho foi revertida mas não voltou a arrancar a partir da sua pasta antiga",
		ErrDataRootRollbackFailed:          "A reversão não pôde terminar; ambas as cópias foram mantidas e a carga de trabalho precisa de atenção",
		ErrDataRootKeptByOperator:          "A cópia antiga foi mantida a seu pedido",
		ErrDataRootBackupFailed:            "A cópia de segurança antes de eliminar a cópia antiga falhou, por isso a cópia antiga foi mantida",
		ErrDataRootDelegateFailed:          "O processo de movimentação do próprio plugin recusou ou falhou; os dados ficam onde estavam",
		ErrDataRootParticipantForbidden:    "A tua conta não tem a permissão própria deste plugin para listar as tuas cargas de trabalho, por isso não constam do plano; pede a um administrador que a conceda e planeia a mudança novamente",
		ErrDataRootParticipantUnavailable:  "Este plugin não conseguiu listar as suas cargas de trabalho; ficam fora do plano",
		ErrDataRootRequesterInactive:       "Em pausa: o utilizador que iniciou esta mudança já não existe, está desativado ou já não tem data_root.move. Nada mais é feito em seu nome até que um administrador restaure a conta",
		ErrDataRootPathsNotCommitted:       "A nova pasta ainda não está registada em todo o lado, por isso a cópia antiga foi mantida",
		ErrDataRootManifestMismatch:        "O manifesto de somas de verificação da cópia não corresponde ao do agente, por isso a cópia antiga foi mantida",
	},
}

func init() {
	if err := i18n.ModuleMessages.RegisterModule("dataroot", dataRootMessages); err != nil {
		panic(err) // panic-ok: a code two owners claim, or one missing a language, must abort start-up
	}
}

// itemReasonCodes maps the move's own item reasons to their codes; agent errorCodes go through CodeForAgent.
var itemReasonCodes = map[string]i18n.MsgCode{
	ItemReasonInterrupted:        ErrDataRootInterrupted,
	ItemReasonStopFailed:         ErrDataRootStopFailed,
	ItemReasonRepointFailed:      ErrDataRootRepointFailed,
	ItemReasonStartFailed:        ErrDataRootStartFailed,
	ItemReasonUnhealthy:          ErrDataRootUnhealthy,
	ItemReasonChecksumMismatch:   ErrDataRootChecksumMismatch,
	ItemReasonParticipantMissing: ErrDataRootParticipantMissing,
	ItemReasonRestartFailed:      ErrDataRootRestartFailed,
	ItemReasonRollbackFailed:     ErrDataRootRollbackFailed,
	ItemReasonKeptByOperator:     ErrDataRootKeptByOperator,
	ItemReasonBackupFailed:       ErrDataRootBackupFailed,
	ItemReasonPathsNotCommitted:  ErrDataRootPathsNotCommitted,
	ItemReasonManifestMismatch:   ErrDataRootManifestMismatch,
	ItemReasonDelegateFailed:     ErrDataRootDelegateFailed,
	ReasonParticipantForbidden:   ErrDataRootParticipantForbidden,
	ReasonParticipantUnavailable: ErrDataRootParticipantUnavailable,
	MovePausedRequesterInactive:  ErrDataRootRequesterInactive,
	ItemReasonInUse:              ErrDataRootInUse,
	ItemReasonRootsOverlap:       ErrDataRootRootsOverlap,
	ItemReasonOldCopyChanged:     ErrDataRootOldCopyChanged,
	ItemReasonHealthUnknown:      ErrDataRootHealthUnknown,
}

// ItemReasonMessage returns the i18n code of an item's reason, an agent errorCode included.
func ItemReasonMessage(reason string) i18n.MsgCode {
	if c, ok := itemReasonCodes[reason]; ok {
		return c
	}
	return CodeForAgent(reason)
}
