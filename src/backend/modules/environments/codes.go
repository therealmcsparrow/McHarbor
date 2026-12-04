// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package environments

import "github.com/therealmcsparrow/mcharbor/core/i18n"

// ErrEnvInvalidRuntime rejects a container runtime other than docker, podman or auto.
const ErrEnvInvalidRuntime i18n.MsgCode = "err.env.invalid_runtime"

// podmanMessages holds the six translations of the codes above.
var podmanMessages = i18n.Messages{
	i18n.EN: {ErrEnvInvalidRuntime: "Invalid container runtime; must be one of: auto, docker, podman"},
	i18n.NL: {ErrEnvInvalidRuntime: "Ongeldige containerruntime; moet een van zijn: auto, docker, podman"},
	i18n.DE: {ErrEnvInvalidRuntime: "Ungültige Container-Laufzeit; muss eine der folgenden sein: auto, docker, podman"},
	i18n.ES: {ErrEnvInvalidRuntime: "Entorno de ejecución de contenedores no válido; debe ser uno de: auto, docker, podman"},
	i18n.FR: {ErrEnvInvalidRuntime: "Runtime de conteneurs invalide ; doit être l'un des suivants : auto, docker, podman"},
	i18n.PT: {ErrEnvInvalidRuntime: "Runtime de contêineres inválido; deve ser um dos seguintes: auto, docker, podman"},
}

func init() {
	if err := i18n.ModuleMessages.RegisterModule("environments", podmanMessages); err != nil {
		panic(err) // panic-ok: a code two owners claim, or one missing a language, must abort start-up
	}
}
