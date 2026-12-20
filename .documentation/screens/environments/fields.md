# Environments: Fields

Every column, filter and form field on Environments, across all five connection types
(socket, TCP, TLS, SSH and agent), and the Kubernetes platform path, which is not an
environment at all.

## Columns

| Column | What it is |
|---|---|
| Name | Your label |
| Platform | Docker or another platform |
| Connection | Socket, TCP, TLS, SSH or Agent. Agent rows and cards carry a shield: green when the agent's control channel is encrypted, orange when it is plaintext or has certificate verification turned off. Hover it for the exact mode. |
| Endpoint | Where it connects |
| Version | Docker version reported |
| Status | Connected or disconnected |
| Type | How the environment is managed |

## Filters and facets

| Filter | What it narrows |
|---|---|
| Search | Environment name |
| View | Table or card |

## Form fields

| Field | Type | What it is |
|---|---|---|
| Name | text | Your label, e.g. "My Docker Host" |
| Connection type | select | Unix Socket, TCP, TLS, SSH or Remote Agent |
| Socket path | text | For a local socket |
| Host, Port | text | For TCP, TLS and SSH |
| CA certificate, Client certificate, Client key | secret | For TLS. McHarbor trusts only this CA for the daemon and presents the client certificate; a TLS environment missing any of the three is refused rather than connected without verification. The three are read through the vault, so a value linked to a vault secret is followed when connecting; an edit that does not rewrite a value keeps its link. **Edit environment** shows them under **TLS certificates** for a TLS environment, each with **From vault**, **New secret** and **Unlink**; a stored own value is never shown, only that one is stored. Global secrets and this environment's own secrets can be linked. |
| SSH user, SSH key or password, Host fingerprint | mixed | For SSH and for SSH agent deployment |
| Deployment method | select | Manual (copy commands) or Automated via SSH |
| Deploy as | select | Docker container or system binary |
| Use existing agent token | toggle + text | Paste `agt_` + 64 hex characters instead of generating one |
| Kubeconfig, Bearer token, Server URL, Default namespace, CA certificate | mixed | The Kubernetes platform path |

### Public host (Edit Environment)

Optional. The address people browse this environment's services on; it replaces `{{host}}` in the
[service links](../../service-links/README.md) of containers on this environment, in the interface and in
`mcharbor links list`. Left empty, `{{host}}` is the host McHarbor is opened on.

| Field | Type | What it is |
|---|---|---|
| Public host | text | A host name or IP address with an optional port, e.g. `nas.lan`, `192.168.1.5:8443`; an IPv6 address is written in brackets |

No scheme, path, credentials, spaces or `{{` are accepted, and a port must be 1 to 65535; the host is stored in lower case.
A bad value is refused with "The public host must be a host name or IP address with an optional port, without a scheme or
path" (`err.env.invalid_public_host`). It is saved with the environment (`PUT /api/environments/{id}`,
`environments.manage`) and is not a connection credential, so everyone with `environments.view` receives it as `publicHost`
and redaction does not apply. A port in the value ends up in the link as written, so write `{{host}}` without its own
port in the label when you set one.

### Site map location (Edit Environment)

Optional, in the **Site map location** group of the edit dialog. It places the environment on the dashboard
[Site map widget](../dashboard/README.md#site-map-widget).

| Field | Type | What it is |
|---|---|---|
| Latitude | number | -90 to 90 |
| Longitude | number | -180 to 180 |
| Place name | text | Optional label, up to 80 characters, e.g. "Amsterdam"; shown in the map point's tooltip |

Both coordinates are given together, or both left empty to remove the location. A value out of range, one coordinate alone,
or a longer name is refused with "Latitude must be between -90 and 90, longitude between -180 and 180, and both must be
given together" (`err.env.invalid_location`). The location is saved by its own request
(`PUT /api/environments/{id}/location`, `environments.manage`) after the environment itself, and only when it changed. A
failure to save it reads "Could not save the environment location" (`err.env.location_save_failed`). It is not a connection
detail, so it is returned to everyone with `environments.view`, redaction does not apply, and deleting the environment
deletes it.

Kubernetes clusters are **not** environments; they are managed by the Kubernetes plugin
and keep their own connections. The kubeconfig and bearer-token fields belong to that
platform path.

## Shared list behaviour

Every list screen inherits the same controls: free-text search, a filter mode of
**Contains**, **Exact** or **Regex** (an invalid expression says so rather than silently
matching nothing), saved filters and searches, selection with a bulk bar, and pagination
showing "X to Y of Z" with a rows-per-page control.

## Related

- [Environments](./README.md): what the screen is and what it shows
- [Actions](./actions.md): what you can do with these fields
