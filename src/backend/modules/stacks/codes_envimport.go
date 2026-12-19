// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package stacks

import "github.com/therealmcsparrow/mcharbor/core/i18n"

// Codes the .env import endpoints answer with.
const (
	ErrStackEnvImportInvalid     i18n.MsgCode = "err.stack.env_import_invalid"
	ErrStackEnvImportTooLarge    i18n.MsgCode = "err.stack.env_import_too_large"
	ErrStackEnvImportTooMany     i18n.MsgCode = "err.stack.env_import_too_many"
	ErrStackEnvImportVaultDenied i18n.MsgCode = "err.stack.env_import_vault_denied"
	ErrStackEnvImportVaultBad    i18n.MsgCode = "err.stack.env_import_vault_invalid"
	ErrStackEnvImportVaultExists i18n.MsgCode = "err.stack.env_import_vault_exists"
	ErrStackEnvImportSecretRef   i18n.MsgCode = "err.stack.env_import_secret_ref"
	ErrStackEnvVaultDiffers      i18n.MsgCode = "err.stack.env_import_vault_differs"
	MsgStackEnvImported          i18n.MsgCode = "msg.stack.env_imported"
)

// envImportMessages holds the six translations of the codes above.
var envImportMessages = i18n.Messages{
	i18n.EN: { //nolint:gosec // translated message text, not a credential
		ErrStackEnvImportInvalid:     "The .env text has lines that cannot be read; fix them and try again",
		ErrStackEnvImportTooLarge:    "The .env text is larger than 1 MiB",
		ErrStackEnvImportTooMany:     "The .env text defines more than 2,000 variables",
		ErrStackEnvImportVaultDenied: "Storing values in the vault needs the secrets manage and secrets use permissions",
		ErrStackEnvImportVaultBad:    "A vault row is invalid: check the secret names and that each value is not empty",
		ErrStackEnvImportVaultExists: "A vault secret with that name already exists; link it or choose another name",
		ErrStackEnvImportSecretRef:   "A value refers to a vault secret you may not use, or that does not exist; the secrets.use permission is needed for every secret an import refers to",
		ErrStackEnvVaultDiffers:      "The variable's value differs from the vault secret it would link; linking would change it. Accept the secret's value explicitly, or choose another name",
		MsgStackEnvImported:          "Environment variables imported",
	},
	i18n.NL: { //nolint:gosec // translated message text, not a credential
		ErrStackEnvImportInvalid:     "De .env-tekst bevat regels die niet gelezen kunnen worden; herstel ze en probeer opnieuw",
		ErrStackEnvImportTooLarge:    "De .env-tekst is groter dan 1 MiB",
		ErrStackEnvImportTooMany:     "De .env-tekst bevat meer dan 2.000 variabelen",
		ErrStackEnvImportVaultDenied: "Waarden in de kluis opslaan vereist de rechten secrets beheren en secrets gebruiken",
		ErrStackEnvImportVaultBad:    "Een kluisrij is ongeldig: controleer de geheimnamen en of elke waarde gevuld is",
		ErrStackEnvImportVaultExists: "Er bestaat al een kluisgeheim met die naam; koppel het of kies een andere naam",
		ErrStackEnvImportSecretRef:   "Een waarde verwijst naar een kluisgeheim dat je niet mag gebruiken of dat niet bestaat; voor elk geheim waarnaar een import verwijst is het recht secrets.use nodig",
		ErrStackEnvVaultDiffers:      "De waarde van de variabele verschilt van het kluisgeheim dat gekoppeld zou worden; koppelen zou haar wijzigen. Accepteer de waarde van het geheim uitdrukkelijk, of kies een andere naam",
		MsgStackEnvImported:          "Omgevingsvariabelen geimporteerd",
	},
	i18n.DE: { //nolint:gosec // translated message text, not a credential
		ErrStackEnvImportInvalid:     "Der .env-Text enthält Zeilen, die nicht gelesen werden können; beheben Sie sie und versuchen Sie es erneut",
		ErrStackEnvImportTooLarge:    "Der .env-Text ist größer als 1 MiB",
		ErrStackEnvImportTooMany:     "Der .env-Text definiert mehr als 2.000 Variablen",
		ErrStackEnvImportVaultDenied: "Werte im Tresor zu speichern erfordert die Rechte Secrets verwalten und Secrets verwenden",
		ErrStackEnvImportVaultBad:    "Eine Tresorzeile ist ungültig: Prüfen Sie die Secret-Namen und dass jeder Wert gefüllt ist",
		ErrStackEnvImportVaultExists: "Ein Tresor-Secret mit diesem Namen existiert bereits; verknüpfen Sie es oder wählen Sie einen anderen Namen",
		ErrStackEnvImportSecretRef:   "Ein Wert verweist auf ein Tresor-Secret, das Sie nicht verwenden dürfen oder das nicht existiert; für jedes Secret, auf das ein Import verweist, ist das Recht secrets.use nötig",
		ErrStackEnvVaultDiffers:      "Der Wert der Variable unterscheidet sich vom Tresor-Secret, das verknüpft würde; das Verknüpfen würde ihn ändern. Akzeptieren Sie den Wert des Secrets ausdrücklich oder wählen Sie einen anderen Namen",
		MsgStackEnvImported:          "Umgebungsvariablen importiert",
	},
	i18n.ES: { //nolint:gosec // translated message text, not a credential
		ErrStackEnvImportInvalid:     "El texto .env tiene líneas que no se pueden leer; corríjalas e inténtelo de nuevo",
		ErrStackEnvImportTooLarge:    "El texto .env supera 1 MiB",
		ErrStackEnvImportTooMany:     "El texto .env define más de 2.000 variables",
		ErrStackEnvImportVaultDenied: "Guardar valores en la bóveda requiere los permisos de gestionar secretos y usar secretos",
		ErrStackEnvImportVaultBad:    "Una fila de la bóveda no es válida: compruebe los nombres de los secretos y que cada valor no esté vacío",
		ErrStackEnvImportVaultExists: "Ya existe un secreto de la bóveda con ese nombre; vincúlelo o elija otro nombre",
		ErrStackEnvImportSecretRef:   "Un valor hace referencia a un secreto de la bóveda que no puede usar o que no existe; hace falta el permiso secrets.use para cada secreto al que se refiere una importación",
		ErrStackEnvVaultDiffers:      "El valor de la variable difiere del secreto de la bóveda que se vincularía; vincularlo lo cambiaría. Acepte expresamente el valor del secreto o elija otro nombre",
		MsgStackEnvImported:          "Variables de entorno importadas",
	},
	i18n.FR: { //nolint:gosec // translated message text, not a credential
		ErrStackEnvImportInvalid:     "Le texte .env contient des lignes illisibles ; corrigez-les et réessayez",
		ErrStackEnvImportTooLarge:    "Le texte .env dépasse 1 Mio",
		ErrStackEnvImportTooMany:     "Le texte .env définit plus de 2 000 variables",
		ErrStackEnvImportVaultDenied: "Stocker des valeurs dans le coffre exige les droits gérer les secrets et utiliser les secrets",
		ErrStackEnvImportVaultBad:    "Une ligne du coffre est invalide : vérifiez les noms des secrets et que chaque valeur n'est pas vide",
		ErrStackEnvImportVaultExists: "Un secret du coffre porte déjà ce nom ; liez-le ou choisissez un autre nom",
		ErrStackEnvImportSecretRef:   "Une valeur renvoie à un secret du coffre que vous ne pouvez pas utiliser ou qui n'existe pas ; le droit secrets.use est nécessaire pour chaque secret auquel un import renvoie",
		ErrStackEnvVaultDiffers:      "La valeur de la variable diffère du secret du coffre qui serait lié ; le lier la modifierait. Acceptez explicitement la valeur du secret ou choisissez un autre nom",
		MsgStackEnvImported:          "Variables d'environnement importées",
	},
	i18n.PT: { //nolint:gosec // translated message text, not a credential
		ErrStackEnvImportInvalid:     "O texto .env tem linhas que não podem ser lidas; corrija-as e tente novamente",
		ErrStackEnvImportTooLarge:    "O texto .env é maior que 1 MiB",
		ErrStackEnvImportTooMany:     "O texto .env define mais de 2.000 variáveis",
		ErrStackEnvImportVaultDenied: "Guardar valores no cofre exige as permissões de gerenciar segredos e usar segredos",
		ErrStackEnvImportVaultBad:    "Uma linha do cofre é inválida: verifique os nomes dos segredos e se cada valor não está vazio",
		ErrStackEnvImportVaultExists: "Já existe um segredo do cofre com esse nome; vincule-o ou escolha outro nome",
		ErrStackEnvImportSecretRef:   "Um valor faz referência a um segredo do cofre que você não pode usar ou que não existe; a permissão secrets.use é necessária para cada segredo a que uma importação se refere",
		ErrStackEnvVaultDiffers:      "O valor da variável difere do segredo do cofre que seria associado; associá-lo alteraria o valor. Aceite expressamente o valor do segredo ou escolha outro nome",
		MsgStackEnvImported:          "Variáveis de ambiente importadas",
	},
}

func init() {
	if err := i18n.ModuleMessages.RegisterModule("stacks-env-import", envImportMessages); err != nil {
		panic(err) // panic-ok: a code two owners claim, or one missing a language, must abort start-up
	}
}
