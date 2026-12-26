# Plugin Catalog

Every plugin that ships with McHarbor, by family. Each one has a folder carrying four
pages: what it is, its configuration, its troubleshooting table, and its developer notes.

83 plugins across 10 families.

## Add-ons

Own a capability end to end: routes, pages, tables, widgets, nodes. Each has a section of its own; [Add-ons](./addons.md) is the plugin section's view of them.

| Plugin | Slug | Version | What it is |
|---|---|---|---|
| [Compute Foundation](../compute-foundation/README.md) | `addon-compute` | 2026.12.05 | The shared foundation for running virtual machines and system containers on your own hosts: node capability probing, storage pools, guest networks and the image catalog. |
| [Docker Swarm](../docker-swarm/README.md) | `addon-swarm` | 2026.12.04 | Manage Docker Swarm from McHarbor: services, tasks, nodes, secrets, configs, swarm stacks and overlay networks, with cluster init, join, leave, join-token and unlock-key lifecycle, service scaling, rolling restarts and rollback. |
| [Ingress and TLS](../ingress/README.md) | `addon-ingress` | 2026.12.05 | Publish containers under their own hostname with a managed Caddy proxy, automatic HTTPS certificates, basic-auth, IP allow-lists and certificate expiry; also the hostname provider status pages use for a custom domain. |
| [Kubernetes](../kubernetes/README.md) | `addon-kubernetes` | 2026.12.03 | Manage Kubernetes clusters from McHarbor: pods, deployments and other workloads, services and networking, storage, config, namespaces, nodes and events, with pod logs, deployment scaling and rolling restarts. |
| [Podman](../podman/README.md) | `addon-podman` | 2026.12.06 | Manage Podman hosts: pods and Quadlets beside the containers. |
| [Reporting](../reporting/README.md) | `addon-reporting` | 2026.12.05 | Generate board-presentable reports on environments, workloads, incidents, security, capacity, delivery and recovery. |
| [System Containers](../system-containers/README.md) | `addon-lxc` | 2026.12.01 | Run full-system LXC containers on your own hosts: a whole distribution with its own init, users and services, in a fraction of a VM's memory and starting in about a second. |
| [Tunnels](../tunnels/README.md) | `addon-tunnel` | 2026.12.01 | Publish services through Cloudflare Tunnel or Tailscale without opening a port. |
| [Virtual Machines](../virtual-machines/README.md) | `addon-kvm` | 2026.12.01 | Run KVM virtual machines on your own hosts. Create from a cloud image and reach a login prompt in the browser in under two minutes, or install from an ISO. |

## AI providers

Answer a chat completion ([family overview](./ai-providers/README.md))

| Plugin | Slug | Version | What it is |
|---|---|---|---|
| [Anthropic Claude](./ai-providers/anthropic/README.md) | `ai-provider-anthropic` | 2026.12.01 | Routes McHarbor AI chat completions through Anthropic /v1/messages. |
| [Cohere](./ai-providers/cohere/README.md) | `ai-provider-cohere` | 2026.12.01 | Routes McHarbor AI chat completions through Cohere's OpenAI compatibility API. |
| [DeepSeek](./ai-providers/deepseek/README.md) | `ai-provider-deepseek` | 2026.12.01 | Routes McHarbor AI chat completions through DeepSeek's OpenAI-compatible /v1/chat/completions endpoint. |
| [Fireworks AI](./ai-providers/fireworks/README.md) | `ai-provider-fireworks` | 2026.12.01 | Routes McHarbor AI chat completions through Fireworks AI's OpenAI-compatible inference API for hosted open-weights models. |
| [Google Gemini](./ai-providers/gemini/README.md) | `ai-provider-gemini` | 2026.12.01 | Routes McHarbor AI chat completions through Google Gemini's OpenAI-compatible endpoint. |
| [Groq](./ai-providers/groq/README.md) | `ai-provider-groq` | 2026.12.01 | Routes McHarbor AI chat completions through Groq's OpenAI-compatible LPU inference API. |
| [llama.cpp](./ai-providers/llamacpp/README.md) | `ai-provider-llamacpp` | 2026.12.01 | Routes McHarbor AI chat completions through a self-hosted llama.cpp server (llama-server) over its OpenAI-compatible /v1 endpoint. |
| [LM Studio](./ai-providers/lm-studio/README.md) | `ai-provider-lmstudio` | 2026.12.01 | Routes McHarbor AI chat completions through a local LM Studio server over its OpenAI-compatible /v1 endpoint. |
| [LocalAI](./ai-providers/localai/README.md) | `ai-provider-localai` | 2026.12.01 | Routes McHarbor AI chat completions through a self-hosted LocalAI instance over its OpenAI-compatible /v1 endpoint. |
| [MiniMax](./ai-providers/minimax/README.md) | `ai-provider-minimax` | 2026.12.01 | Routes McHarbor AI chat completions through MiniMax's OpenAI-compatible /v1/chat/completions endpoint. |
| [Mistral](./ai-providers/mistral/README.md) | `ai-provider-mistral` | 2026.12.01 | Routes McHarbor AI chat completions through Mistral's OpenAI-compatible /v1/chat/completions endpoint. |
| [Ollama](./ai-providers/ollama/README.md) | `ai-provider-ollama` | 2026.12.01 | Routes McHarbor AI chat completions through a self-hosted Ollama instance using the native /api/tags and /api/chat endpoints. |
| [OpenAI](./ai-providers/openai/README.md) | `ai-provider-openai` | 2026.12.01 | Routes McHarbor AI chat completions through OpenAI /v1/chat/completions. |
| [OpenRouter](./ai-providers/openrouter/README.md) | `ai-provider-openrouter` | 2026.12.01 | Routes McHarbor AI chat completions through OpenRouter, a single OpenAI-compatible gateway in front of hundreds of hosted models from many vendors. |
| [Perplexity](./ai-providers/perplexity/README.md) | `ai-provider-perplexity` | 2026.12.01 | Routes McHarbor AI chat completions through Perplexity's OpenAI-compatible Sonar API, which answers with live web search grounding. |
| [Together AI](./ai-providers/together/README.md) | `ai-provider-together` | 2026.12.01 | Routes McHarbor AI chat completions through Together AI's OpenAI-compatible endpoint, which serves a large catalog of hosted open-weights models. |
| [vLLM](./ai-providers/vllm/README.md) | `ai-provider-vllm` | 2026.12.01 | Routes McHarbor AI chat completions through a self-hosted vLLM OpenAI-compatible server. |
| [xAI Grok](./ai-providers/xai/README.md) | `ai-provider-xai` | 2026.12.01 | Routes McHarbor AI chat completions through xAI's OpenAI-compatible /v1/chat/completions endpoint. |

## Communication channels

Deliver a notification ([family overview](./communication/README.md))

| Plugin | Slug | Version | What it is |
|---|---|---|---|
| [Discord](./communication/discord/README.md) | `comm-discord` | 2026.12.01 | Discord communication channel. |
| [Exchange](./communication/exchange/README.md) | `comm-exchange` | 2026.12.01 | Exchange Online communication channel. |
| [Gmail](./communication/gmail/README.md) | `comm-gmail` | 2026.12.01 | Gmail communication channel. |
| [Gotify](./communication/gotify/README.md) | `comm-gotify` | 2026.12.01 | Gotify communication channel. |
| [Microsoft Teams](./communication/microsoft-teams/README.md) | `comm-teams` | 2026.12.01 | Microsoft Teams Incoming Webhook connector channel. |
| [ntfy](./communication/ntfy/README.md) | `comm-ntfy` | 2026.12.01 | ntfy.sh or self-hosted ntfy notification channel. |
| [Signal](./communication/signal/README.md) | `comm-signal` | 2026.12.01 | Signal notification channel. |
| [Slack](./communication/slack/README.md) | `comm-slack` | 2026.12.01 | Slack communication channel. |
| [SMTP](./communication/smtp/README.md) | `comm-smtp` | 2026.12.01 | SMTP communication channel. |
| [Telegram](./communication/telegram/README.md) | `comm-telegram` | 2026.12.01 | Telegram Bot API notification channel. |
| [WhatsApp](./communication/whatsapp/README.md) | `comm-whatsapp` | 2026.12.01 | WhatsApp notification channel. |
| [Alertmanager webhook](./communication/alertmanager-webhook/README.md) | `comm-alertmanager-webhook` | 2026.12.01 | Any receiver that ingests Alertmanager webhook v4: Grafana IRM, Squadcast, Zenduty, Keep. |
| [Freshservice](./communication/freshservice/README.md) | `comm-freshservice` | 2026.12.02 | Freshservice incident tickets through API v2. |
| [GLPI](./communication/glpi/README.md) | `comm-glpi` | 2026.12.01 | GLPI 9.5, 10 and 11 tickets through the legacy or the high-level API. |
| [iTop](./communication/itop/README.md) | `comm-itop` | 2026.12.01 | Combodo iTop incidents or user requests, following the iTop lifecycle. |
| [OpenText Service Management](./communication/opentext-service-management/README.md) | `comm-opentext-sm` | 2026.12.02 | OpenText Service Management (SMAX) incidents through the Case Exchange API. |
| [OTRS / Znuny / OTOBO](./communication/otrs/README.md) | `comm-otrs` | 2026.12.01 | Tickets through a GenericInterface REST web service the plugin ships. |
| [PagerDuty](./communication/pagerduty/README.md) | `comm-pagerduty` | 2026.12.01 | Incidents through Events API v2. |
| [Request Tracker](./communication/request-tracker/README.md) | `comm-request-tracker` | 2026.12.01 | RT 5 and 6 tickets through REST2. |
| [Zammad](./communication/zammad/README.md) | `comm-zammad` | 2026.12.01 | Zammad tickets through the REST API. |
| [Jira Service Management](./communication/jira-service-management/README.md) | `comm-jira-service-management` | 2026.12.02 | Raises requests or JSM Operations alerts, resolves them on recovery and syncs their status back. Cloud and Data Center. |
| [ServiceNow](./communication/servicenow/README.md) | `comm-servicenow` | 2026.12.02 | Opens, updates and resolves incidents (Table API) or sends Event Management events, and syncs their state back. |
| [TOPdesk](./communication/topdesk/README.md) | `comm-topdesk` | 2026.12.02 | Opens, updates and closes TOPdesk incidents and reads their status back through an action sequence or polling. |

## Storage destinations

Store backup archives ([family overview](./storage/README.md))

| Plugin | Slug | Version | What it is |
|---|---|---|---|
| [Azure Blob Storage](./storage/azure-blob/README.md) | `storage-azure-blob` | 2026.12.02 | Azure Blob Storage backup destination. Account key, SAS token, Entra ID service principal, managed identity or AKS workload identity. |
| [Box](./storage/box/README.md) | `storage-box` | 2026.12.01 | Backup destination backed by Box (box.com). |
| [Dropbox](./storage/dropbox/README.md) | `storage-dropbox` | 2026.12.01 | Backup destination backed by Dropbox (Dropbox API v2). |
| [FTP/FTPS](./storage/ftp/README.md) | `storage-ftp` | 2026.12.01 | Backup destination backed by an FTP (RFC 959) or FTPS (RFC 4217) server. |
| [Google Drive](./storage/google-drive/README.md) | `storage-google-drive` | 2026.12.01 | Google Drive backup destination. |
| [Nextcloud](./storage/nextcloud/README.md) | `storage-nextcloud` | 2026.12.01 | Back up containers to a Nextcloud instance via WebDAV (RFC 4918). |
| [NFS](./storage/nfs/README.md) | `storage-nfs` | 2026.12.01 | Backup destination backed by an NFS (RFC 7530) export. |
| [OneDrive (Personal)](./storage/onedrive-personal/README.md) | `storage-onedrive-personal` | 2026.12.01 | OneDrive Personal (consumer endpoint) backup destination. |
| [OneDrive for Business](./storage/onedrive-business/README.md) | `storage-onedrive-business` | 2026.12.01 | OneDrive for Business backup destination. |
| [OpenCloud](./storage/opencloud/README.md) | `storage-opencloud` | 2026.12.01 | Back up containers to an OpenCloud instance via WebDAV (RFC 4918). |
| [ownCloud](./storage/owncloud/README.md) | `storage-owncloud` | 2026.12.01 | Back up containers to an ownCloud (Classic) instance via WebDAV (RFC 4918). |
| [Samba](./storage/samba/README.md) | `storage-samba` | 2026.12.01 | Backup destination backed by an SMB/CIFS share (samba.org). |
| [SFTP](./storage/sftp/README.md) | `storage-sftp` | 2026.12.01 | SFTP (SSH File Transfer Protocol) backup destination. |
| [SharePoint Online](./storage/sharepoint-online/README.md) | `storage-sharepoint-online` | 2026.12.01 | SharePoint document library backup destination. |
| [TrueNAS](./storage/truenas/README.md) | `storage-truenas` | 2026.12.01 | Back up containers to a TrueNAS instance via WebDAV (RFC 4918). |

## Identity providers

Sign a user in ([family overview](./identity/README.md))

| Plugin | Slug | Version | What it is |
|---|---|---|---|
| [Generic OpenID Connect](./identity/generic-oidc/README.md) | `identity-generic-oidc` | 2026.12.01 | Generic OpenID Connect identity provider. |
| [Google](./identity/google/README.md) | `identity-google` | 2026.12.01 | Google identity provider. |
| [LDAP / Active Directory](./identity/ldap/README.md) | `identity-ldap` | 2026.12.01 | LDAP / Active Directory identity provider. |
| [Microsoft Entra ID](./identity/entra-id/README.md) | `identity-entra-id` | 2026.12.01 | Microsoft Entra ID identity provider. |
| [SAML 2.0](./identity/saml/README.md) | `identity-saml` | 2026.12.01 | SAML 2.0 identity provider. |

## Image scanners

Report what is known to be wrong with an image ([family overview](./scanners/README.md))

| Plugin | Slug | Version | What it is |
|---|---|---|---|
| [Clair](./scanners/clair/README.md) | `scanner-clair` | 2026.12.01 | Scan container images against a Clair v4 server. |
| [Grype](./scanners/grype/README.md) | `scanner-grype` | 2026.12.02 | Scan container images for vulnerabilities with Anchore's Grype. |
| [Trivy](./scanners/trivy/README.md) | `scanner-trivy` | 2026.12.02 | Scan container images for vulnerabilities with Aqua Security's Trivy. |

## Audit log forwarders

Ship the audit trail to a collector ([family overview](./logging/README.md))

| Plugin | Slug | Version | What it is |
|---|---|---|---|
| [SIEM](./logging/siem/README.md) | `logging-siem` | 2026.12.01 | Forward McHarbor audit events to an HTTP SIEM collector (Splunk HEC, Microsoft Sentinel, Elastic, Datadog). |
| [Syslog](./logging/syslog/README.md) | `logging-syslog` | 2026.12.01 | Forward McHarbor audit events to a syslog collector (rsyslog, syslog-ng, QRadar, ArcSight) as RFC5424 messages over UDP, TCP, or TCP+TLS. |

## Log stores

Keep container and pod logs and search them from the Logs page

| Plugin | Slug | Version | What it is |
|---|---|---|---|
| [Loki log store](./logging/loki/README.md) | `logging-loki` | 2026.12.05 | Deploy Grafana Loki behind a token-checking gateway, or connect an existing one, and ship each environment's container and pod logs to it with Grafana Alloy. |

## Snapshot drivers

Take a consistent point in time to back up from ([family overview](./snapshots/README.md))

| Plugin | Slug | Version | What it is |
|---|---|---|---|
| [Synology DSM](./snapshots/synology/README.md) | `snapshot-synology` | 2026.12.01 | Synology DSM snapshot repository via the DSM 7.x REST API. |
| [TrueNAS](./snapshots/truenas/README.md) | `snapshot-truenas` | 2026.12.01 | TrueNAS SCALE / CORE snapshot repository via the middleware API. |

## Secret managers

Serve `${secret:ext://...}` references from another secret manager ([family overview](./secret-managers/README.md))

| Plugin | Slug | Version | What it is |
|---|---|---|---|
| [HashiCorp Vault and OpenBao](./secret-managers/README.md) | `secrets-vault` | 2026.12.01 | KV version 2, token or AppRole. |
| [Infisical](./secret-managers/README.md) | `secrets-infisical` | 2026.12.01 | Projects in Infisical Cloud or self-hosted, machine identity universal auth. |
| [Bitwarden Secrets Manager](./secret-managers/README.md) | `secrets-bitwarden` | 2026.12.01 | Machine account access token; values decrypted in the plugin. |
| [1Password](./secret-managers/README.md) | `secrets-1password` | 2026.12.01 | Service account through the 1Password SDK, or a Connect server. |
| [Keeper Secrets Manager](./secret-managers/README.md) | `secrets-keeper` | 2026.12.01 | Application device configuration through Keeper's SDK. |

## Host compatibility

Every manifest declares the host range it supports, and the installer refuses a plugin
whose range does not match the running McHarbor.

| Host range | Plugins |
|---|---|
| `>=2026.12.03` | all 83 |

## Not in this list

- **Theme packs** are catalog entries rather than plugins; they ship under
  `src/plugins/ThemePacks` and carry no Go code.
- **Apps** in the App Store are Compose definitions, not plugins.
- **The new-plugin template** is not in the tree at all. It is embedded in the CLI binary
  and written by `mcharbor plugin dev new <slug>`. See
  [Developing a plugin](../development/plugins/developing.md).

## Related

- [Overview](./overview.md): what a plugin is, the types, and the lifecycle
- [Architecture](../development/plugins/architecture.md): the runtime internals
- [Developing a plugin](../development/plugins/developing.md): the SDK, the manifest, and the developer loop
