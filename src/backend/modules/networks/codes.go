// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package networks

import "github.com/therealmcsparrow/mcharbor/core/i18n"

// Message codes only this package returns. They moved out of core/i18n/codes.go with
// their translations unchanged, so the code strings the frontend reads are the same.
const (
	ErrNetworkNotFound         i18n.MsgCode = "err.network.not_found"
	ErrNetworkListFailed       i18n.MsgCode = "err.network.list_failed"
	ErrNetworkInspectFailed    i18n.MsgCode = "err.network.inspect_failed"
	ErrNetworkCreateFailed     i18n.MsgCode = "err.network.create_failed"
	ErrNetworkRemoveFailed     i18n.MsgCode = "err.network.remove_failed"
	ErrNetworkConnectFailed    i18n.MsgCode = "err.network.connect_failed"
	ErrNetworkDisconnectFailed i18n.MsgCode = "err.network.disconnect_failed"
	ErrNetworkNameRequired     i18n.MsgCode = "err.network.name_required"
	ErrNetworkContainerReq     i18n.MsgCode = "err.network.container_required"
	ErrNetworkBuiltIn          i18n.MsgCode = "err.network.builtin"
	MsgNetworkConnected        i18n.MsgCode = "msg.network.connected"
	MsgNetworkDisconnected     i18n.MsgCode = "msg.network.disconnected"
)

// networksMessages holds the six translations of every code above.
var networksMessages = i18n.Messages{
	i18n.EN: {
		ErrNetworkNotFound:         "Network not found",
		ErrNetworkListFailed:       "Failed to list networks",
		ErrNetworkInspectFailed:    "Failed to inspect network",
		ErrNetworkCreateFailed:     "Failed to create network",
		ErrNetworkRemoveFailed:     "Failed to remove network",
		ErrNetworkConnectFailed:    "Failed to connect container to network",
		ErrNetworkDisconnectFailed: "Failed to disconnect container from network",
		ErrNetworkNameRequired:     "Network name is required",
		ErrNetworkContainerReq:     "Container ID is required",
		ErrNetworkBuiltIn:          "Built-in network cannot be modified or removed",
		MsgNetworkConnected:        "Container connected to network",
		MsgNetworkDisconnected:     "Container disconnected from network",
	},
	i18n.NL: {
		ErrNetworkNotFound:         "Netwerk niet gevonden",
		ErrNetworkListFailed:       "Kan netwerken niet ophalen",
		ErrNetworkInspectFailed:    "Kan netwerk niet inspecteren",
		ErrNetworkCreateFailed:     "Kan netwerk niet aanmaken",
		ErrNetworkRemoveFailed:     "Kan netwerk niet verwijderen",
		ErrNetworkConnectFailed:    "Kan container niet verbinden met netwerk",
		ErrNetworkDisconnectFailed: "Kan container niet loskoppelen van netwerk",
		ErrNetworkNameRequired:     "Netwerknaam is vereist",
		ErrNetworkContainerReq:     "Container-ID is vereist",
		ErrNetworkBuiltIn:          "Ingebouwd netwerk kan niet worden gewijzigd of verwijderd",
		MsgNetworkConnected:        "Container verbonden met netwerk",
		MsgNetworkDisconnected:     "Container losgekoppeld van netwerk",
	},
	i18n.DE: {
		ErrNetworkNotFound:         "Netzwerk nicht gefunden",
		ErrNetworkListFailed:       "Netzwerke konnten nicht aufgelistet werden",
		ErrNetworkInspectFailed:    "Netzwerk konnte nicht inspiziert werden",
		ErrNetworkCreateFailed:     "Netzwerk konnte nicht erstellt werden",
		ErrNetworkRemoveFailed:     "Netzwerk konnte nicht entfernt werden",
		ErrNetworkConnectFailed:    "Container konnte nicht mit Netzwerk verbunden werden",
		ErrNetworkDisconnectFailed: "Container konnte nicht vom Netzwerk getrennt werden",
		ErrNetworkNameRequired:     "Netzwerkname ist erforderlich",
		ErrNetworkContainerReq:     "Container-ID ist erforderlich",
		ErrNetworkBuiltIn:          "Integriertes Netzwerk kann nicht geändert oder entfernt werden",
		MsgNetworkConnected:        "Container mit Netzwerk verbunden",
		MsgNetworkDisconnected:     "Container vom Netzwerk getrennt",
	},
	i18n.ES: {
		ErrNetworkNotFound:         "Red no encontrada",
		ErrNetworkListFailed:       "No se pudieron enumerar las redes",
		ErrNetworkInspectFailed:    "No se pudo inspeccionar la red",
		ErrNetworkCreateFailed:     "No se pudo crear la red",
		ErrNetworkRemoveFailed:     "No se pudo eliminar la red",
		ErrNetworkConnectFailed:    "No se pudo conectar el contenedor a la red",
		ErrNetworkDisconnectFailed: "No se pudo desconectar el contenedor de la red",
		ErrNetworkNameRequired:     "El nombre de la red es obligatorio.",
		ErrNetworkContainerReq:     "Se requiere identificación del contenedor",
		ErrNetworkBuiltIn:          "La red integrada no se puede modificar ni eliminar",
		MsgNetworkConnected:        "Contenedor conectado a la red",
		MsgNetworkDisconnected:     "Contenedor desconectado de la red",
	},
	i18n.FR: {
		ErrNetworkNotFound:         "Réseau introuvable",
		ErrNetworkListFailed:       "Échec de la liste des réseaux",
		ErrNetworkInspectFailed:    "Échec de l'inspection du réseau",
		ErrNetworkCreateFailed:     "Échec de la création du réseau",
		ErrNetworkRemoveFailed:     "Échec de la suppression du réseau",
		ErrNetworkConnectFailed:    "Échec de la connexion du conteneur au réseau",
		ErrNetworkDisconnectFailed: "Échec de la déconnexion du conteneur du réseau",
		ErrNetworkNameRequired:     "Le nom du réseau est requis",
		ErrNetworkContainerReq:     "L'ID du conteneur est requis",
		ErrNetworkBuiltIn:          "Le réseau intégré ne peut pas être modifié ou supprimé",
		MsgNetworkConnected:        "Conteneur connecté au réseau",
		MsgNetworkDisconnected:     "Conteneur déconnecté du réseau",
	},
	i18n.PT: {
		ErrNetworkNotFound:         "Rede não encontrada",
		ErrNetworkListFailed:       "Falha ao listar redes",
		ErrNetworkInspectFailed:    "Falha ao inspecionar a rede",
		ErrNetworkCreateFailed:     "Falha ao criar rede",
		ErrNetworkRemoveFailed:     "Falha ao remover rede",
		ErrNetworkConnectFailed:    "Falha ao conectar o contêiner à rede",
		ErrNetworkDisconnectFailed: "Falha ao desconectar o contêiner da rede",
		ErrNetworkNameRequired:     "O nome da rede é obrigatório",
		ErrNetworkContainerReq:     "O ID do contêiner é obrigatório",
		ErrNetworkBuiltIn:          "A rede integrada não pode ser modificada ou removida",
		MsgNetworkConnected:        "Contêiner conectado à rede",
		MsgNetworkDisconnected:     "Contêiner desconectado da rede",
	},
}

func init() {
	if err := i18n.ModuleMessages.RegisterModule("networks", networksMessages); err != nil {
		panic(err) // panic-ok: a code two owners claim, or one missing a language, must abort start-up
	}
}
