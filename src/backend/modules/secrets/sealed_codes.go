// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package secrets

import "github.com/therealmcsparrow/mcharbor/core/i18n"

// Message codes for sealed secret mounts; ErrSudoRequired is reused from core.
const (
	ErrSealedNotOwner           i18n.MsgCode = "err.sealed.not_owner"
	ErrSealedNoOwner            i18n.MsgCode = "err.sealed.no_owner"
	ErrSealedNotReadable        i18n.MsgCode = "err.sealed.not_readable"
	ErrSealedBackupKeyMissing   i18n.MsgCode = "err.sealed.backup_key_missing"
	ErrSealedRootMissing        i18n.MsgCode = "err.sealed.root_missing"
	ErrSealedStorageUnsupported i18n.MsgCode = "err.sealed.storage_unsupported"
)

// sealedMessages holds the six translations of every code above.
var sealedMessages = i18n.Messages{
	i18n.EN: {
		ErrSealedNotOwner:           "This sealed volume belongs to another stack or container, so it was not mounted",
		ErrSealedNoOwner:            "This sealed volume has no owner label, so it cannot be mounted",
		ErrSealedNotReadable:        "The sealed files cannot be read here",
		ErrSealedBackupKeyMissing:   "No sealed backup passphrase is set; set one before backing up or restoring sealed volumes",
		ErrSealedRootMissing:        "The sealed storage root is not available, so sealed volumes are not created or started by McHarbor",
		ErrSealedStorageUnsupported: "Sealed storage in the TPM-protected folder is not available on this host",
	},
	i18n.NL: {
		ErrSealedNotOwner:           "Dit verzegelde volume is van een andere stack of container en is daarom niet gekoppeld",
		ErrSealedNoOwner:            "Dit verzegelde volume heeft geen eigenaarlabel en kan daarom niet worden gekoppeld",
		ErrSealedNotReadable:        "De verzegelde bestanden kunnen hier niet worden gelezen",
		ErrSealedBackupKeyMissing:   "Er is geen wachtwoordzin voor verzegelde back-ups ingesteld; stel er een in voordat je verzegelde volumes back-upt of herstelt",
		ErrSealedRootMissing:        "De verzegelde opslagroot is niet beschikbaar, daarom maakt of start McHarbor geen verzegelde volumes",
		ErrSealedStorageUnsupported: "Verzegelde opslag in de TPM-beveiligde map is op deze host niet beschikbaar",
	},
	i18n.DE: {
		ErrSealedNotOwner:           "Dieses versiegelte Volume gehört zu einem anderen Stack oder Container und wurde deshalb nicht eingebunden",
		ErrSealedNoOwner:            "Dieses versiegelte Volume hat kein Besitzer-Label und kann deshalb nicht eingebunden werden",
		ErrSealedNotReadable:        "Die versiegelten Dateien können hier nicht gelesen werden",
		ErrSealedBackupKeyMissing:   "Es ist keine Passphrase für versiegelte Backups gesetzt; setze eine, bevor du versiegelte Volumes sicherst oder wiederherstellst",
		ErrSealedRootMissing:        "Das versiegelte Speicherverzeichnis ist nicht verfügbar, daher erstellt oder startet McHarbor keine versiegelten Volumes",
		ErrSealedStorageUnsupported: "Versiegelter Speicher im TPM-geschützten Ordner ist auf diesem Host nicht verfügbar",
	},
	i18n.ES: {
		ErrSealedNotOwner:           "Este volumen sellado pertenece a otra pila o contenedor, por lo que no se montó",
		ErrSealedNoOwner:            "Este volumen sellado no tiene etiqueta de propietario, por lo que no se puede montar",
		ErrSealedNotReadable:        "Los archivos sellados no se pueden leer aquí",
		ErrSealedBackupKeyMissing:   "No hay una frase de contraseña para copias selladas; define una antes de respaldar o restaurar volúmenes sellados",
		ErrSealedRootMissing:        "La raíz del almacenamiento sellado no está disponible, por lo que McHarbor no crea ni inicia volúmenes sellados",
		ErrSealedStorageUnsupported: "El almacenamiento sellado en la carpeta protegida por TPM no está disponible en este host",
	},
	i18n.FR: {
		ErrSealedNotOwner:           "Ce volume scellé appartient à une autre pile ou à un autre conteneur et n'a donc pas été monté",
		ErrSealedNoOwner:            "Ce volume scellé n'a pas d'étiquette de propriétaire et ne peut donc pas être monté",
		ErrSealedNotReadable:        "Les fichiers scellés ne peuvent pas être lus ici",
		ErrSealedBackupKeyMissing:   "Aucune phrase secrète de sauvegarde scellée n'est définie ; définissez-en une avant de sauvegarder ou restaurer des volumes scellés",
		ErrSealedRootMissing:        "La racine du stockage scellé est indisponible, McHarbor ne crée ni ne démarre donc de volumes scellés",
		ErrSealedStorageUnsupported: "Le stockage scellé dans le dossier protégé par TPM n'est pas disponible sur cet hôte",
	},
	i18n.PT: {
		ErrSealedNotOwner:           "Este volume selado pertence a outra stack ou contêiner e por isso não foi montado",
		ErrSealedNoOwner:            "Este volume selado não tem rótulo de proprietário e por isso não pode ser montado",
		ErrSealedNotReadable:        "Os arquivos selados não podem ser lidos aqui",
		ErrSealedBackupKeyMissing:   "Nenhuma frase secreta de backup selado está definida; defina uma antes de fazer backup ou restaurar volumes selados",
		ErrSealedRootMissing:        "A raiz do armazenamento selado não está disponível, por isso o McHarbor não cria nem inicia volumes selados",
		ErrSealedStorageUnsupported: "O armazenamento selado na pasta protegida por TPM não está disponível neste host",
	},
}
