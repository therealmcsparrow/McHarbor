// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package stacks

import "github.com/therealmcsparrow/mcharbor/core/i18n"

// ErrStackComposeCLIMissing refuses a stack operation on a Podman environment when the docker CLI
// with the compose plugin is not available on the McHarbor host.
const ErrStackComposeCLIMissing i18n.MsgCode = "err.stack.compose_cli_missing"

// ErrStackAgentComposeCLIMissing refuses a stack operation when the environment's agent reported at
// handshake that docker compose does not run on its host.
const ErrStackAgentComposeCLIMissing i18n.MsgCode = "err.stack.agent_compose_cli_missing"

// composePreflightMessages holds the six translations of the codes above.
var composePreflightMessages = i18n.Messages{
	i18n.EN: {ErrStackComposeCLIMissing: "This environment runs Podman, and stacks are deployed with the docker CLI and its compose plugin, which McHarbor could not run on this host. Install docker-cli and docker-compose-plugin (docker compose version must work), or connect the Podman host through an agent.", ErrStackAgentComposeCLIMissing: "The agent on this environment reports that docker compose does not work on its host, so stacks cannot be deployed here. Install the Docker Compose plugin on the agent host (docker compose version must succeed); the agent reports it again on its next reconnect."},
	i18n.NL: {ErrStackComposeCLIMissing: "Deze omgeving draait Podman en stacks worden uitgerold met de docker-CLI en de compose-plug-in, die McHarbor op deze host niet kon starten. Installeer docker-cli en docker-compose-plugin (docker compose version moet werken), of koppel de Podman-host via een agent.", ErrStackAgentComposeCLIMissing: "De agent van deze omgeving meldt dat docker compose op zijn host niet werkt, dus stacks kunnen hier niet worden uitgerold. Installeer de Docker Compose-plug-in op de agent-host (docker compose version moet slagen); de agent meldt het opnieuw bij de volgende verbinding."},
	i18n.DE: {ErrStackComposeCLIMissing: "Diese Umgebung läuft mit Podman, und Stacks werden mit der docker-CLI und ihrem Compose-Plugin bereitgestellt, das McHarbor auf diesem Host nicht ausführen konnte. Installieren Sie docker-cli und docker-compose-plugin (docker compose version muss funktionieren) oder binden Sie den Podman-Host über einen Agenten an.", ErrStackAgentComposeCLIMissing: "Der Agent dieser Umgebung meldet, dass docker compose auf seinem Host nicht funktioniert, daher können hier keine Stacks bereitgestellt werden. Installieren Sie das Docker-Compose-Plugin auf dem Agent-Host (docker compose version muss erfolgreich sein); der Agent meldet es beim nächsten Verbindungsaufbau erneut."},
	i18n.ES: {ErrStackComposeCLIMissing: "Este entorno ejecuta Podman y los stacks se despliegan con la CLI de docker y su complemento compose, que McHarbor no pudo ejecutar en este host. Instale docker-cli y docker-compose-plugin (docker compose version debe funcionar) o conecte el host de Podman mediante un agente.", ErrStackAgentComposeCLIMissing: "El agente de este entorno informa de que docker compose no funciona en su host, por lo que aquí no se pueden desplegar stacks. Instale el complemento Docker Compose en el host del agente (docker compose version debe funcionar); el agente lo informará de nuevo en la próxima reconexión."},
	i18n.FR: {ErrStackComposeCLIMissing: "Cet environnement utilise Podman et les stacks sont déployées avec la CLI docker et son plugin compose, que McHarbor n'a pas pu exécuter sur cet hôte. Installez docker-cli et docker-compose-plugin (docker compose version doit fonctionner) ou connectez l'hôte Podman via un agent.", ErrStackAgentComposeCLIMissing: "L'agent de cet environnement signale que docker compose ne fonctionne pas sur son hôte, les stacks ne peuvent donc pas être déployées ici. Installez le plugin Docker Compose sur l'hôte de l'agent (docker compose version doit réussir) ; l'agent le signale à nouveau à la prochaine reconnexion."},
	i18n.PT: {ErrStackComposeCLIMissing: "Este ambiente executa Podman e as stacks são implantadas com a CLI do docker e seu plugin compose, que o McHarbor não conseguiu executar neste host. Instale docker-cli e docker-compose-plugin (docker compose version deve funcionar) ou conecte o host Podman por meio de um agente.", ErrStackAgentComposeCLIMissing: "O agente deste ambiente informa que o docker compose não funciona no seu host, portanto as stacks não podem ser implantadas aqui. Instale o plugin Docker Compose no host do agente (docker compose version deve funcionar); o agente informa novamente na próxima reconexão."},
}

func init() {
	if err := i18n.ModuleMessages.RegisterModule("stacks", composePreflightMessages); err != nil {
		panic(err) // panic-ok: a code two owners claim, or one missing a language, must abort start-up
	}
}
