// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package gitops

import "github.com/therealmcsparrow/mcharbor/core/i18n"

// GitOps writeback refusals that are not a generic failure: the operator can act on each.
const (
	ErrGitopsWritebackUnsafePath i18n.MsgCode = "err.gitops.writeback_unsafe_path"
	ErrGitopsWritebackLeakGuard  i18n.MsgCode = "err.gitops.writeback_would_leak_secret"
)

// gitopsWritebackRefusalMessages holds the six translations of the codes above.
var gitopsWritebackRefusalMessages = i18n.Messages{
	i18n.EN: {
		ErrGitopsWritebackUnsafePath: "Nothing was committed: the target path in the repository is a symbolic link, a .git entry or not a regular file",
		ErrGitopsWritebackLeakGuard:  "Nothing was committed: the Compose file contains a literal secret that would be written to Git unmasked; move it to the env file or a vault secret",
	},
	i18n.NL: {
		ErrGitopsWritebackUnsafePath: "Er is niets vastgelegd: het doelpad in de repository is een symbolische link, een .git-item of geen gewoon bestand",
		ErrGitopsWritebackLeakGuard:  "Er is niets vastgelegd: het Compose-bestand bevat een geheim in platte tekst dat ongemaskeerd in Git zou komen; verplaats het naar het env-bestand of een vault-geheim",
	},
	i18n.DE: {
		ErrGitopsWritebackUnsafePath: "Es wurde nichts committet: Der Zielpfad im Repository ist ein symbolischer Link, ein .git-Eintrag oder keine reguläre Datei",
		ErrGitopsWritebackLeakGuard:  "Es wurde nichts committet: Die Compose-Datei enthält ein Geheimnis im Klartext, das unmaskiert in Git landen würde; verschieben Sie es in die Env-Datei oder ein Vault-Geheimnis",
	},
	i18n.ES: {
		ErrGitopsWritebackUnsafePath: "No se hizo ningún commit: la ruta de destino del repositorio es un enlace simbólico, una entrada .git o no es un archivo normal",
		ErrGitopsWritebackLeakGuard:  "No se hizo ningún commit: el archivo Compose contiene un secreto en texto plano que se escribiría sin enmascarar en Git; muévelo al archivo env o a un secreto del vault",
	},
	i18n.FR: {
		ErrGitopsWritebackUnsafePath: "Aucun commit n'a été fait : le chemin cible du dépôt est un lien symbolique, une entrée .git ou n'est pas un fichier ordinaire",
		ErrGitopsWritebackLeakGuard:  "Aucun commit n'a été fait : le fichier Compose contient un secret en clair qui serait écrit non masqué dans Git ; déplacez-le dans le fichier env ou un secret du coffre",
	},
	i18n.PT: {
		ErrGitopsWritebackUnsafePath: "Nada foi commitado: o caminho de destino no repositório é um link simbólico, uma entrada .git ou não é um arquivo comum",
		ErrGitopsWritebackLeakGuard:  "Nada foi commitado: o arquivo Compose contém um segredo em texto simples que seria gravado sem máscara no Git; mova-o para o arquivo env ou para um segredo do cofre",
	},
}

func init() {
	if err := i18n.ModuleMessages.RegisterModule("gitops", gitopsWritebackRefusalMessages); err != nil {
		panic(err) // panic-ok: a code two owners claim, or one missing a language, must abort start-up
	}
}
