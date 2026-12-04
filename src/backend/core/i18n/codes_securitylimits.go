// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package i18n

// Size and integrity refusals: a custom node script or result over its cap, and an operator-named
// SQLite file that fails its integrity check before McHarbor trusts it.
const (
	ErrCustomNodeScriptTooLarge MsgCode = "err.custom_node.script_too_large"
	ErrCustomNodeResultTooLarge MsgCode = "err.custom_node.result_too_large"
	ErrDatabaseSQLiteIntegrity  MsgCode = "err.database.sqlite_integrity"
)

// securityLimitMessages holds the six translations of the codes above.
var securityLimitMessages = map[Lang]map[MsgCode]string{
	EN: {
		ErrCustomNodeScriptTooLarge: "The custom node script is larger than the 256 KiB limit",
		ErrCustomNodeResultTooLarge: "The custom node script returned a result larger than the 1 MiB limit",
		ErrDatabaseSQLiteIntegrity:  "The SQLite file is not a valid, intact database",
	},
	NL: {
		ErrCustomNodeScriptTooLarge: "Het script van de aangepaste node is groter dan de limiet van 256 KiB",
		ErrCustomNodeResultTooLarge: "Het script van de aangepaste node gaf een resultaat groter dan de limiet van 1 MiB",
		ErrDatabaseSQLiteIntegrity:  "Het SQLite-bestand is geen geldige, intacte database",
	},
	DE: {
		ErrCustomNodeScriptTooLarge: "Das Skript des benutzerdefinierten Knotens überschreitet die Grenze von 256 KiB",
		ErrCustomNodeResultTooLarge: "Das Skript des benutzerdefinierten Knotens lieferte ein Ergebnis über der Grenze von 1 MiB",
		ErrDatabaseSQLiteIntegrity:  "Die SQLite-Datei ist keine gültige, unbeschädigte Datenbank",
	},
	ES: {
		ErrCustomNodeScriptTooLarge: "El script del nodo personalizado supera el límite de 256 KiB",
		ErrCustomNodeResultTooLarge: "El script del nodo personalizado devolvió un resultado mayor que el límite de 1 MiB",
		ErrDatabaseSQLiteIntegrity:  "El archivo SQLite no es una base de datos válida e íntegra",
	},
	FR: {
		ErrCustomNodeScriptTooLarge: "Le script du nœud personnalisé dépasse la limite de 256 Kio",
		ErrCustomNodeResultTooLarge: "Le script du nœud personnalisé a renvoyé un résultat supérieur à la limite de 1 Mio",
		ErrDatabaseSQLiteIntegrity:  "Le fichier SQLite n'est pas une base de données valide et intacte",
	},
	PT: {
		ErrCustomNodeScriptTooLarge: "O script do nó personalizado excede o limite de 256 KiB",
		ErrCustomNodeResultTooLarge: "O script do nó personalizado devolveu um resultado maior que o limite de 1 MiB",
		ErrDatabaseSQLiteIntegrity:  "O ficheiro SQLite não é uma base de dados válida e íntegra",
	},
}

// init folds securityLimitMessages into the per-language maps T() reads, as codes_containerupdates.go does.
func init() {
	for lang, msgs := range securityLimitMessages {
		target, ok := translations[lang]
		if !ok {
			continue
		}
		for code, text := range msgs {
			target[code] = text
		}
	}
}
