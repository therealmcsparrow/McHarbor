// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package volumes

import "github.com/therealmcsparrow/mcharbor/core/i18n"

// Message codes only this package returns. They moved out of core/i18n/codes.go with
// their translations unchanged, so the code strings the frontend reads are the same.
const (
	ErrVolumeNotFound      i18n.MsgCode = "err.volume.not_found"
	ErrVolumeListFailed    i18n.MsgCode = "err.volume.list_failed"
	ErrVolumeInspectFailed i18n.MsgCode = "err.volume.inspect_failed"
	ErrVolumeCreateFailed  i18n.MsgCode = "err.volume.create_failed"
	ErrVolumeRemoveFailed  i18n.MsgCode = "err.volume.remove_failed"
	ErrVolumePruneFailed   i18n.MsgCode = "err.volume.prune_failed"
	ErrVolumeNameRequired  i18n.MsgCode = "err.volume.name_required"
)

// Message codes of the volume file browser.
const (
	ErrVolumeFilePathInvalid    i18n.MsgCode = "err.volume.file_path_invalid"
	ErrVolumeFileNameInvalid    i18n.MsgCode = "err.volume.file_name_invalid"
	ErrVolumeFileNotFound       i18n.MsgCode = "err.volume.file_not_found"
	ErrVolumeFileSymlink        i18n.MsgCode = "err.volume.file_symlink"
	ErrVolumeFileNotDir         i18n.MsgCode = "err.volume.file_not_dir"
	ErrVolumeFileIsDir          i18n.MsgCode = "err.volume.file_is_dir"
	ErrVolumeFileNotRegular     i18n.MsgCode = "err.volume.file_not_regular"
	ErrVolumeFileTooLarge       i18n.MsgCode = "err.volume.file_too_large"
	ErrVolumeFileTooLargeToEdit i18n.MsgCode = "err.volume.file_too_large_to_edit"
	ErrVolumeFileNotText        i18n.MsgCode = "err.volume.file_not_text"
	ErrVolumeFileExists         i18n.MsgCode = "err.volume.file_exists"
	ErrVolumeFileRootRefused    i18n.MsgCode = "err.volume.file_root_refused"
	ErrVolumeUploadTooLarge     i18n.MsgCode = "err.volume.upload_too_large"
	ErrVolumeUploadEmpty        i18n.MsgCode = "err.volume.upload_empty"
	ErrVolumeBindBacked         i18n.MsgCode = "err.volume.bind_backed"
	ErrVolumeHelperImage        i18n.MsgCode = "err.volume.helper_image_unavailable"
	ErrVolumeFileBrowseFailed   i18n.MsgCode = "err.volume.file_browse_failed"
	ErrVolumeFileDownloadFailed i18n.MsgCode = "err.volume.file_download_failed"
	ErrVolumeFileWriteFailed    i18n.MsgCode = "err.volume.file_write_failed"
	ErrVolumeFileDeleteFailed   i18n.MsgCode = "err.volume.file_delete_failed"
)

// volumesMessages holds the six translations of every code above.
var volumesMessages = i18n.Messages{
	i18n.EN: {
		ErrVolumeNotFound:      "Volume not found",
		ErrVolumeListFailed:    "Failed to list volumes",
		ErrVolumeInspectFailed: "Failed to inspect volume",
		ErrVolumeCreateFailed:  "Failed to create volume",
		ErrVolumeRemoveFailed:  "Failed to remove volume",
		ErrVolumePruneFailed:   "Failed to prune volumes",
		ErrVolumeNameRequired:  "Volume name is required",

		ErrVolumeFilePathInvalid:    "The path is not valid inside a volume",
		ErrVolumeFileNameInvalid:    "The name must be a single file or folder name",
		ErrVolumeFileNotFound:       "File or folder not found in the volume",
		ErrVolumeFileSymlink:        "Symbolic links are listed but never followed",
		ErrVolumeFileNotDir:         "The path is not a folder",
		ErrVolumeFileIsDir:          "A folder cannot be opened as a text file",
		ErrVolumeFileNotRegular:     "Only regular files and folders can be downloaded",
		ErrVolumeFileTooLarge:       "The file or folder is larger than 512 MiB and cannot be downloaded here",
		ErrVolumeFileTooLargeToEdit: "Only text files of 1 MiB or less can be edited",
		ErrVolumeFileNotText:        "This file is not UTF-8 text; download it instead",
		ErrVolumeFileExists:         "A file or folder with that name already exists",
		ErrVolumeFileRootRefused:    "The volume root cannot be renamed or deleted",
		ErrVolumeUploadTooLarge:     "An upload may hold at most 512 MiB and 1,000 files",
		ErrVolumeUploadEmpty:        "The upload holds no files",
		ErrVolumeBindBacked:         "This volume is a bind mount of a host folder; the file browser does not open it",
		ErrVolumeHelperImage:        "The file browser's helper image is missing and could not be pulled; on an offline host, load it as the documentation describes",
		ErrVolumeFileBrowseFailed:   "Failed to list the folder",
		ErrVolumeFileDownloadFailed: "Failed to download the file",
		ErrVolumeFileWriteFailed:    "Failed to change the files in the volume",
		ErrVolumeFileDeleteFailed:   "Failed to delete the file or folder",
	},
	i18n.NL: {
		ErrVolumeNotFound:      "Volume niet gevonden",
		ErrVolumeListFailed:    "Kan volumes niet ophalen",
		ErrVolumeInspectFailed: "Kan volume niet inspecteren",
		ErrVolumeCreateFailed:  "Kan volume niet aanmaken",
		ErrVolumeRemoveFailed:  "Kan volume niet verwijderen",
		ErrVolumePruneFailed:   "Kan volumes niet opschonen",
		ErrVolumeNameRequired:  "Volumenaam is vereist",

		ErrVolumeFilePathInvalid:    "Het pad is niet geldig binnen een volume",
		ErrVolumeFileNameInvalid:    "De naam moet één bestands- of mapnaam zijn",
		ErrVolumeFileNotFound:       "Bestand of map niet gevonden in het volume",
		ErrVolumeFileSymlink:        "Symbolische koppelingen worden getoond maar nooit gevolgd",
		ErrVolumeFileNotDir:         "Het pad is geen map",
		ErrVolumeFileIsDir:          "Een map kan niet als tekstbestand worden geopend",
		ErrVolumeFileNotRegular:     "Alleen gewone bestanden en mappen kunnen worden gedownload",
		ErrVolumeFileTooLarge:       "Het bestand of de map is groter dan 512 MiB en kan hier niet worden gedownload",
		ErrVolumeFileTooLargeToEdit: "Alleen tekstbestanden van 1 MiB of kleiner kunnen worden bewerkt",
		ErrVolumeFileNotText:        "Dit bestand is geen UTF-8-tekst; download het in plaats daarvan",
		ErrVolumeFileExists:         "Er bestaat al een bestand of map met die naam",
		ErrVolumeFileRootRefused:    "De hoofdmap van het volume kan niet worden hernoemd of verwijderd",
		ErrVolumeUploadTooLarge:     "Een upload mag hoogstens 512 MiB en 1.000 bestanden bevatten",
		ErrVolumeUploadEmpty:        "De upload bevat geen bestanden",
		ErrVolumeBindBacked:         "Dit volume is een bind-mount van een hostmap; de bestandsbrowser opent het niet",
		ErrVolumeHelperImage:        "De hulpimage van de bestandsbrowser ontbreekt en kon niet worden opgehaald; laad hem op een offline host zoals de documentatie beschrijft",
		ErrVolumeFileBrowseFailed:   "Kan de map niet weergeven",
		ErrVolumeFileDownloadFailed: "Kan het bestand niet downloaden",
		ErrVolumeFileWriteFailed:    "Kan de bestanden in het volume niet wijzigen",
		ErrVolumeFileDeleteFailed:   "Kan het bestand of de map niet verwijderen",
	},
	i18n.DE: {
		ErrVolumeNotFound:      "Volume nicht gefunden",
		ErrVolumeListFailed:    "Volumes konnten nicht aufgelistet werden",
		ErrVolumeInspectFailed: "Volume konnte nicht inspiziert werden",
		ErrVolumeCreateFailed:  "Volume konnte nicht erstellt werden",
		ErrVolumeRemoveFailed:  "Volume konnte nicht entfernt werden",
		ErrVolumePruneFailed:   "Volumes konnten nicht bereinigt werden",
		ErrVolumeNameRequired:  "Volumename ist erforderlich",

		ErrVolumeFilePathInvalid:    "Der Pfad ist innerhalb eines Volumes ungültig",
		ErrVolumeFileNameInvalid:    "Der Name muss ein einzelner Datei- oder Ordnername sein",
		ErrVolumeFileNotFound:       "Datei oder Ordner im Volume nicht gefunden",
		ErrVolumeFileSymlink:        "Symbolische Links werden angezeigt, aber nie verfolgt",
		ErrVolumeFileNotDir:         "Der Pfad ist kein Ordner",
		ErrVolumeFileIsDir:          "Ein Ordner kann nicht als Textdatei geöffnet werden",
		ErrVolumeFileNotRegular:     "Nur normale Dateien und Ordner können heruntergeladen werden",
		ErrVolumeFileTooLarge:       "Die Datei oder der Ordner ist größer als 512 MiB und kann hier nicht heruntergeladen werden",
		ErrVolumeFileTooLargeToEdit: "Nur Textdateien bis 1 MiB können bearbeitet werden",
		ErrVolumeFileNotText:        "Diese Datei ist kein UTF-8-Text; laden Sie sie stattdessen herunter",
		ErrVolumeFileExists:         "Eine Datei oder ein Ordner mit diesem Namen existiert bereits",
		ErrVolumeFileRootRefused:    "Das Stammverzeichnis des Volumes kann nicht umbenannt oder gelöscht werden",
		ErrVolumeUploadTooLarge:     "Ein Upload darf höchstens 512 MiB und 1.000 Dateien enthalten",
		ErrVolumeUploadEmpty:        "Der Upload enthält keine Dateien",
		ErrVolumeBindBacked:         "Dieses Volume ist ein Bind-Mount eines Host-Ordners; der Dateibrowser öffnet es nicht",
		ErrVolumeHelperImage:        "Das Hilfsimage des Dateibrowsers fehlt und konnte nicht geladen werden; laden Sie es auf einem Offline-Host wie in der Dokumentation beschrieben",
		ErrVolumeFileBrowseFailed:   "Ordner konnte nicht aufgelistet werden",
		ErrVolumeFileDownloadFailed: "Datei konnte nicht heruntergeladen werden",
		ErrVolumeFileWriteFailed:    "Dateien im Volume konnten nicht geändert werden",
		ErrVolumeFileDeleteFailed:   "Datei oder Ordner konnte nicht gelöscht werden",
	},
	i18n.ES: {
		ErrVolumeNotFound:      "Volumen no encontrado",
		ErrVolumeListFailed:    "No se pudieron enumerar los volúmenes",
		ErrVolumeInspectFailed: "No se pudo inspeccionar el volumen",
		ErrVolumeCreateFailed:  "No se pudo crear volumen",
		ErrVolumeRemoveFailed:  "No se pudo eliminar el volumen",
		ErrVolumePruneFailed:   "No se pudieron podar los volúmenes",
		ErrVolumeNameRequired:  "El nombre del volumen es obligatorio.",

		ErrVolumeFilePathInvalid:    "La ruta no es válida dentro de un volumen",
		ErrVolumeFileNameInvalid:    "El nombre debe ser un único nombre de archivo o carpeta",
		ErrVolumeFileNotFound:       "Archivo o carpeta no encontrado en el volumen",
		ErrVolumeFileSymlink:        "Los enlaces simbólicos se muestran pero nunca se siguen",
		ErrVolumeFileNotDir:         "La ruta no es una carpeta",
		ErrVolumeFileIsDir:          "Una carpeta no se puede abrir como archivo de texto",
		ErrVolumeFileNotRegular:     "Solo se pueden descargar archivos normales y carpetas",
		ErrVolumeFileTooLarge:       "El archivo o la carpeta supera los 512 MiB y no se puede descargar aquí",
		ErrVolumeFileTooLargeToEdit: "Solo se pueden editar archivos de texto de 1 MiB o menos",
		ErrVolumeFileNotText:        "Este archivo no es texto UTF-8; descárguelo en su lugar",
		ErrVolumeFileExists:         "Ya existe un archivo o carpeta con ese nombre",
		ErrVolumeFileRootRefused:    "La raíz del volumen no se puede renombrar ni eliminar",
		ErrVolumeUploadTooLarge:     "Una subida puede contener como máximo 512 MiB y 1.000 archivos",
		ErrVolumeUploadEmpty:        "La subida no contiene archivos",
		ErrVolumeBindBacked:         "Este volumen es un montaje bind de una carpeta del host; el explorador de archivos no lo abre",
		ErrVolumeHelperImage:        "Falta la imagen auxiliar del explorador de archivos y no se pudo descargar; en un host sin conexión, cárguela como indica la documentación",
		ErrVolumeFileBrowseFailed:   "No se pudo listar la carpeta",
		ErrVolumeFileDownloadFailed: "No se pudo descargar el archivo",
		ErrVolumeFileWriteFailed:    "No se pudieron cambiar los archivos del volumen",
		ErrVolumeFileDeleteFailed:   "No se pudo eliminar el archivo o la carpeta",
	},
	i18n.FR: {
		ErrVolumeNotFound:      "Volume introuvable",
		ErrVolumeListFailed:    "Échec de la liste des volumes",
		ErrVolumeInspectFailed: "Échec de l'inspection du volume",
		ErrVolumeCreateFailed:  "Échec de la création du volume",
		ErrVolumeRemoveFailed:  "Échec de la suppression du volume",
		ErrVolumePruneFailed:   "Échec de l'élagage des volumes",
		ErrVolumeNameRequired:  "Le nom du volume est requis",

		ErrVolumeFilePathInvalid:    "Le chemin n'est pas valide dans un volume",
		ErrVolumeFileNameInvalid:    "Le nom doit être un seul nom de fichier ou de dossier",
		ErrVolumeFileNotFound:       "Fichier ou dossier introuvable dans le volume",
		ErrVolumeFileSymlink:        "Les liens symboliques sont affichés mais jamais suivis",
		ErrVolumeFileNotDir:         "Le chemin n'est pas un dossier",
		ErrVolumeFileIsDir:          "Un dossier ne peut pas être ouvert comme fichier texte",
		ErrVolumeFileNotRegular:     "Seuls les fichiers ordinaires et les dossiers peuvent être téléchargés",
		ErrVolumeFileTooLarge:       "Le fichier ou le dossier dépasse 512 Mio et ne peut pas être téléchargé ici",
		ErrVolumeFileTooLargeToEdit: "Seuls les fichiers texte de 1 Mio ou moins peuvent être modifiés",
		ErrVolumeFileNotText:        "Ce fichier n'est pas du texte UTF-8 ; téléchargez-le plutôt",
		ErrVolumeFileExists:         "Un fichier ou un dossier portant ce nom existe déjà",
		ErrVolumeFileRootRefused:    "La racine du volume ne peut pas être renommée ni supprimée",
		ErrVolumeUploadTooLarge:     "Un envoi peut contenir au plus 512 Mio et 1 000 fichiers",
		ErrVolumeUploadEmpty:        "L'envoi ne contient aucun fichier",
		ErrVolumeBindBacked:         "Ce volume est un montage bind d'un dossier de l'hôte ; le navigateur de fichiers ne l'ouvre pas",
		ErrVolumeHelperImage:        "L'image d'assistance du navigateur de fichiers est absente et n'a pas pu être récupérée ; sur un hôte hors ligne, chargez-la comme l'indique la documentation",
		ErrVolumeFileBrowseFailed:   "Échec de l'affichage du dossier",
		ErrVolumeFileDownloadFailed: "Échec du téléchargement du fichier",
		ErrVolumeFileWriteFailed:    "Échec de la modification des fichiers du volume",
		ErrVolumeFileDeleteFailed:   "Échec de la suppression du fichier ou du dossier",
	},
	i18n.PT: {
		ErrVolumeNotFound:      "Volume não encontrado",
		ErrVolumeListFailed:    "Falha ao listar volumes",
		ErrVolumeInspectFailed: "Falha ao inspecionar o volume",
		ErrVolumeCreateFailed:  "Falha ao criar volume",
		ErrVolumeRemoveFailed:  "Falha ao remover o volume",
		ErrVolumePruneFailed:   "Falha ao remover volumes",
		ErrVolumeNameRequired:  "O nome do volume é obrigatório",

		ErrVolumeFilePathInvalid:    "O caminho não é válido dentro de um volume",
		ErrVolumeFileNameInvalid:    "O nome deve ser um único nome de arquivo ou pasta",
		ErrVolumeFileNotFound:       "Arquivo ou pasta não encontrado no volume",
		ErrVolumeFileSymlink:        "Links simbólicos são listados, mas nunca seguidos",
		ErrVolumeFileNotDir:         "O caminho não é uma pasta",
		ErrVolumeFileIsDir:          "Uma pasta não pode ser aberta como arquivo de texto",
		ErrVolumeFileNotRegular:     "Apenas arquivos comuns e pastas podem ser baixados",
		ErrVolumeFileTooLarge:       "O arquivo ou a pasta tem mais de 512 MiB e não pode ser baixado aqui",
		ErrVolumeFileTooLargeToEdit: "Apenas arquivos de texto de 1 MiB ou menos podem ser editados",
		ErrVolumeFileNotText:        "Este arquivo não é texto UTF-8; baixe-o em vez disso",
		ErrVolumeFileExists:         "Já existe um arquivo ou pasta com esse nome",
		ErrVolumeFileRootRefused:    "A raiz do volume não pode ser renomeada nem excluída",
		ErrVolumeUploadTooLarge:     "Um envio pode conter no máximo 512 MiB e 1.000 arquivos",
		ErrVolumeUploadEmpty:        "O envio não contém arquivos",
		ErrVolumeBindBacked:         "Este volume é um bind mount de uma pasta do host; o navegador de arquivos não o abre",
		ErrVolumeHelperImage:        "A imagem auxiliar do navegador de arquivos está ausente e não pôde ser baixada; em um host offline, carregue-a como a documentação descreve",
		ErrVolumeFileBrowseFailed:   "Falha ao listar a pasta",
		ErrVolumeFileDownloadFailed: "Falha ao baixar o arquivo",
		ErrVolumeFileWriteFailed:    "Falha ao alterar os arquivos do volume",
		ErrVolumeFileDeleteFailed:   "Falha ao excluir o arquivo ou a pasta",
	},
}

func init() {
	if err := i18n.ModuleMessages.RegisterModule("volumes", volumesMessages); err != nil {
		panic(err) // panic-ok: a code two owners claim, or one missing a language, must abort start-up
	}
}
