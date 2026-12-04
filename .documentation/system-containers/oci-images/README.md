# System containers: OCI images

A system container can start from an image in a container registry (Docker Hub, GHCR, a private
registry) instead of a downloaded distribution image or a template. The host pulls the image's
layers, unpacks them into the container's root filesystem, and maps the image's entrypoint onto
an init the container can boot.

This is the third source of a create, beside **A downloaded image** and **One of your templates**.
A request names exactly one of the three; naming two is refused with a 400.

## Creating one

In the create dialog, **Source → An OCI image from a registry** shows two fields.

| Field | Key | Notes |
|---|---|---|
| **Image reference** | `oci.image` | `name[:tag][@sha256:digest]`, optionally with a registry host in front. "Any registry image, such as ghcr.io/owner/app:1.2 or alpine:3.20." |
| **Registry credential** | `oci.registrySecret` | A vault secret **name**. **None (public image)** by default. "The browser never sees its value." |

The dialog notes that "the image's entrypoint decides how this container starts, so the init
system chosen on the next step is replaced."

From the command line:

```text
mcharbor lxc container create --name app --environment-id ENV --pool-id POOL \
    --from-oci ghcr.io/owner/app:1.2 --registry-secret my-registry
```

`--from-oci` sets `oci.image` and `--registry-secret` sets `oci.registrySecret`. The create route is
`POST /api/system-containers`, gated by `ct.manage`, and a pool is required as for any create.

### The image reference

- A reference with no registry host pulls from Docker Hub (`docker.io`, served from
  `registry-1.docker.io`); a one-component name lives under `library/`, so `alpine:3.20` is
  `docker.io/library/alpine:3.20`. The first path component is a registry host when it holds a dot or
  a port, or is `localhost`.
- With no tag and no digest the tag is `latest`. A digest wins over a tag when both are written.
  A digest must be `sha256:` and 64 hex digits.
- Refused: an empty or over-512-character reference, whitespace or control characters, a scheme
  (`://`), `..`, a second `@`, an invalid tag (over 128 characters or characters outside
  `A-Za-z0-9_.-`), and repository components that are not lower case alphanumerics with `.`, `_`, `__`
  or `-` separators. The plugin screens the shape first and the agent parses it properly.
- A multi-architecture image is resolved to the build for the host's own architecture and `linux`.
  Without one the pull fails and names what the image does offer ("no linux/arm64 build; the image
  offers linux/amd64").

### Registry credentials

A private registry's credential is a vault secret. Its value is `username:password`; the password
may itself contain colons, and a trailing newline is ignored. A value with no colon, an empty user or
an empty password is refused with `err.ct.oci_secret_format` rather than guessed at.

The secret is read **on the server, as the creating user**, and passed to the agent for that one
create. It is never returned to the browser, never logged, and not stored with the container. The
vault records the container as a use of the secret until the container is deleted.

Using a secret needs both host keys in the environment the container is created in:

| Key | Why |
|---|---|
| `secrets.view` | The dialog lists the secret names, and the vault's own read check |
| `secrets.reveal` | The value is sent to a registry the requester names, which is a reveal in every way that matters |

The plugin declares `secrets.read` (the vault view) and consumes both keys. A check that cannot run is
a refusal. Without `secrets.view` the create is refused with 403 `err.ct.vault_denied`; with `secrets.view`
but not `secrets.reveal`, 403 `err.ct.vault_reveal_required`. A public image needs neither.

### Stored registry logins

Instead of a vault secret, the create dialog's **Stored registry login** picks a registry from Settings → Registries
(`oci.registryId` in the API, `--registry-id` in the plugin CLI). It is exclusive with the vault secret
(`err.ct.oci_source_conflict`).

- The host resolves the login for that one pull, as the requesting user. The password never reaches the browser.
- It needs `registry.view` only, not `secrets.reveal`, because the login is never shown to a person. Without it the
  create is refused with `err.ct.oci_registry_denied`.
- The registry must serve the image's host, or the create is refused with `err.ct.oci_registry_host_mismatch`. A
  registry that was deleted gives `err.ct.oci_registry_not_found`; a McHarbor that cannot hand the plugin a login
  gives `err.ct.oci_registry_unavailable`.
- Each use is audited by the host as `registry.credentials.use`, naming the registry and the container. If that audit
  row cannot be written, the login is withheld.

An OCI-created container's detail page has **New container from this image**. It opens the create dialog filled in
from that container (image, registry login and settings) and builds a separate container; the original is left as
it is. There is no re-pull of an existing container.

## Where the work happens

The pull and the unpack run **in the agent on the host**, as root, over the existing `ct_create`
message: the request carries an `oci` slot, and the agent answers with an `ociResult` (the image, the
manifest digest, the init it chose, the resolved command and any warnings). There is no new message type.

- Native agents are **not** updated by McHarbor. An agent from before OCI support ignores the `oci` slot,
  builds an empty container and reports success; the plugin notices the missing `ociResult`, removes
  the empty container and refuses with 409 `err.ct.oci_agent_too_old`. Install the agent build that
  ships with this release by hand (see [Remote agent](../../agents/README.md)), then try again.
- The agent stores the init it chose on the container record, because it builds the container afresh
  from that record on every start.
- The whole pull-and-unpack is bounded at two hours.
- The registry's reply and the layers pass through the host only; McHarbor does not proxy them.

## How the image becomes an init

The agent maps the image config (`Entrypoint`, `Cmd`, `Env`, `WorkingDir`, `User`) like this. The
command is the entrypoint followed by the cmd.

| The image | The container |
|---|---|
| Ships systemd and its command is empty or just a shell (`sh`, `bash`, `ash`, `dash`, `zsh`) | Boots systemd, like a distribution system container. `/sbin/init` is used when present, otherwise the systemd binary |
| Ships systemd and has a real service command | Boots systemd and a generated unit, `mcharbor-oci.service`, enabled in `multi-user.target`, runs the command with `Restart=on-failure` |
| Has no systemd | Runs the command as PID 1 through a small launcher, `/.mcharbor/oci-run`, with init system `none` |
| Has no command and no systemd | Runs `/bin/sh`; with no shell either, the create fails (`the image declares no entrypoint or command and has no init to boot`) |

The launcher is a `/bin/sh` script written fresh through the rootfs guard (an image cannot pre-place
a symlink at that path). It exports each `Env` entry, changes to `WorkingDir`, then runs the
command with `exec`. An environment entry that is not a valid variable name is skipped with a warning.

- **User.** `User` is resolved against the image's own `/etc/passwd` and `/etc/group`: a name or a numeric id,
  with an optional `:group`. A numeric id with no passwd entry gets group 0. An unknown user or group fails the
  create. A non-root user is applied with `setpriv --reuid --regid --clear-groups`; if the image has no `setpriv`
  but has `su`, the launcher looks the user up in the image's `/etc/passwd` by uid and primary gid at start and
  runs the command through `su -s /bin/sh <name> -c`. With neither, or when no passwd entry carries both the uid
  and the gid, the launcher exits 126 with a message, and the container stays down.
- **No `/bin/sh`.** The command must be an absolute path, and runs as root in `/` with no environment; the agent
  warns when the image asked for an environment, a working directory or a user that therefore cannot be applied.
- A warning is logged on the host and returned with the create. The create dialog stays open on a **Created with
  approximations** panel listing each one (a skipped environment variable, or "the image has no shell") before
  **Open container**; the warnings are not stored, so they are not on the detail page afterwards.

## What the container remembers about its image

The detail page's overview shows **Source image** (the registry reference as written) and **Image digest** (the
manifest digest the agent resolved it to) for an OCI-created container. Both are recorded at create and are empty
for any other source. There is no re-pull: replacing the rootfs would discard the container's data.

## What an image may not do

The layers are applied by the same extractor an uploaded root filesystem goes through, plus the limits
below. Anything refused removes the partial tree and the container directory the create made, and the
container record shows the error.

| Guard | Behaviour |
|---|---|
| Names | An absolute path or a `..` component in a member name is refused |
| Symlinks | A symlink that climbs above the rootfs is refused; nothing is ever written through a symlink, and an absolute symlink in the image resolves against the rootfs, never the host |
| Hard links | Only to a member already inside the tree |
| Whiteouts | `.wh.<name>` removes that path from the lower layers and `.wh..wh..opq` clears a directory's lower contents, both confined to the rootfs and never written as files. A whiteout naming nothing removable is refused |
| Extended attributes | Only `user.*` is kept, and `security.capability` once rewritten to name the container's own root. `trusted.*`, SELinux, IMA/EVM values and ACLs are dropped |
| Sparse files | A GNU sparse member is refused, because its holes would expand outside the unpack budget |
| Owners | A uid or gid outside the container's 65,536-id range is refused |
| Device nodes | Skipped; the runtime provides `/dev` |
| Members | At most 1,000,000 tar members per layer |
| Unpacked size | At most 64 GiB across all layers; a member that declares more than what is left is refused before it is copied |

Limits on the pull itself:

| Limit | Value |
|---|---|
| Layers | At most 128 |
| One layer | At most 16 GiB |
| All layers together | At most 32 GiB |
| Manifest | At most 4 MiB |
| Layer types | Plain tar, tar+gzip, tar+zstd; any other media type is refused |
| Integrity | The manifest, the config and every layer are verified against their digests; a size or digest mismatch fails the pull |

The per-container directory is created `0700`, owned by host root, so no other host user can reach the
setuid binaries and files an image owns.

## What the agent will connect to

The agent runs on your network as root, so a pull is confined:

- The registry is reached over **https**. Plain http is only for a registry on `localhost` or `127.0.0.1`.
- Every redirect must stay on https (a loopback http registry may redirect within loopback http), and
  at most 10 redirects are followed.
- A registry on the public internet cannot send the agent to loopback, link-local, multicast, unspecified
  or cloud-metadata addresses, or to private ranges (`10/8`, `172.16/12`, `192.168/16`, `fc00::/7`, `100.64/10`).
  A registry that is itself on a private range, or is an IP literal, may be reached there. When an
  egress proxy is configured, the proxy is the policy point.
- A registry's token service must be https and on the registry's own host. The only pairs accepted on another
  host are `registry-1.docker.io` with `auth.docker.io` and `registry.gitlab.com` with `gitlab.com`.
- **The credential goes only to the registry named in the reference** (or its one paired token service). A
  challenge from any other host gets nothing, and a token request to an unrecognised realm is made anonymously,
  which still serves a public image. A redirect to another host, such as a blob on a CDN, does not carry the
  credential or the token.

## What goes wrong

| What you see | Cause |
|---|---|
| 400 `err.ct.oci_image_invalid` "That is not a usable image reference. Use a name such as ghcr.io/owner/app:1.2." | The reference failed the screen above |
| 400 `err.ct.oci_secret_format` "The registry secret must hold username:password." | The secret's value has no colon, user or password |
| 404 `err.ct.vault_secret_not_found` "No secret by that name is visible in this environment." (400 with the same code when the name is not a valid vault name) | The name is unknown, or not visible in the host's environment |
| 403 `err.ct.vault_denied` "You are not allowed to read secrets in this environment." | The creating user lacks `secrets.view` |
| 403 `err.ct.vault_reveal_required` "Using a registry secret sends its value to the registry, so it needs the secrets.reveal permission in this environment. Ask an administrator for it, or pull a public image without a secret." | The user lacks `secrets.reveal` |
| 409 `err.ct.vault_unavailable` | This McHarbor gives the plugin no vault view, or no way to check `secrets.reveal` |
| 409 `err.ct.oci_agent_too_old`, with the build to reach | The host's agent predates OCI creates. Update it by hand |
| 502 `err.ct.command_failed` "The host could not carry that out.", with the cause as `detail` | The agent refused or the registry failed: `the registry refused access (HTTP 401); check the image name and the registry credential`, `the registry has no such image or blob (HTTP 404)`, `its token service is on another host, so the credential was not sent there`, `no linux/<arch> build`, `layer type ... is not a plain tar layer`, `the layers total ... over the limit`, or an unsafe-archive refusal naming the member |

A refusal before the agent is involved (reference, secret, permissions, old agent) leaves no container record
behind. A failure on the host leaves the container in a failed state with its last error attached, so you can read it
and delete it. The credential never appears in the detail or in a log line.

## Permissions and audit

Creating is gated by `ct.manage`, as every create is. `ct.privileged` is needed only if the create also asks for
a privileged container, nesting or a host mount. `secrets.view` and `secrets.reveal` are needed for a registry secret.

The create is audited as `plugin.lxc.ct.created`. For an OCI create the row also carries `ociImage` and
`registrySecret` (the secret's name, never its value), because a pulled image is the code the container will run.

## Related

- [System containers](../README.md)
- [Backups](../backups/README.md)
- [Remote agent](../../agents/README.md)
