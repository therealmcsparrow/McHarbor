# SSH-key Git repositories

A Git repository registered under **Git** can authenticate with an SSH deploy key instead of a token. Sync,
pipeline polling, promotions, previews, stack configuration backup and write-back all use it. McHarbor only
connects to an SSH Git server whose host key the operator pinned on that repository; it never trusts a key on
first use and never reads `~/.ssh/known_hosts` or an SSH agent.

## Fields

Git → **Add Repository**, with **Authentication** set to **SSH key**.

| Field | Meaning |
|---|---|
| Repository URL | `ssh://user@host[:port]/path` or the scp form `user@host:path`. The user defaults to `git`. |
| Private key | An OpenSSH or PEM private key. Stored encrypted (AES-256-GCM); every API response shows `••••••••` in its place, and an update that does not send a new key keeps the stored one. |
| Key passphrase | Optional. The passphrase of a passphrase-protected key; it is checked against the key when saved. |
| API token | Optional. A token for the Git host's API, used to open and merge pull requests and post preview comments. The deploy key is never sent as a token. |
| Pinned host keys | One `known_hosts` line (`host keytype base64`) or one `SHA256:` fingerprint per line. Up to 32 lines. |

The passphrase (`sshPassphrase`) and API token (`apiToken`) are write-only: they are stored encrypted (AES-256-GCM),
adopted into the secrets vault at start-up like the key, and never returned. A repository reports only
`sshPassphraseSet` and `apiTokenSet`. On `PUT /api/git/{id}` a field left out keeps the stored value and an empty
string removes it; a new passphrase is checked against the stored key. Both are dropped when the repository is not
an SSH-key repository.

An SSH URL needs SSH key authentication and SSH key authentication needs an SSH URL; any other pairing is refused
with `err.git.ssh_auth_mismatch`.

### What a pinned host key accepts

- A `known_hosts` line matches only when its host is the repository's host (`host` on port 22, `[host]:port`
  otherwise, hashed `|1|…` entries included) and its key is the key the server presents.
- A `SHA256:` fingerprint matches the key with that fingerprint.
- Markers (`@cert-authority`, `@revoked`), wildcards (`*`, `?`) and negations (`!`) are refused with
  `err.git.ssh_invalid_host_keys`. A full `~/.ssh/known_hosts` file is usually refused for that reason: pin the
  lines for this host only.

## Fetch host key

**Fetch host key** next to **Pinned host keys** connects to the server named in the URL and lists every host key it
offers (ed25519, ECDSA and RSA) with its algorithm and SHA256 fingerprint. It authenticates with nothing and stores
nothing. Compare each fingerprint with the one your Git host publishes, then **Trust this key** copies that key's
`known_hosts` line into the field. The repository, and so the pin, is saved only when you add it.

`POST /api/git/fetch-host-key`, body `{ "url": "<ssh url>" }`, gated by `git.manage`. It answers
`{ "url": …, "keys": [ { "algorithm", "fingerprint", "knownHostsLine" } ] }`. Audit action `git_fetch_host_key`.

## Refusals

| Code | When |
|---|---|
| `err.git.ssh_invalid_url` | The URL is not a plain SSH address: an option-like host, user or path segment (starting with `-`), `ext::`, `--upload-pack`, `--receive-pack`, a password in the URL, a query, spaces, `..`, or a port outside 1-65535. |
| `err.git.ssh_host_key_not_pinned` | The repository has no pinned host key. |
| `err.git.ssh_invalid_host_keys` | A pinned line is not a valid `known_hosts` line or fingerprint. |
| `err.git.ssh_host_key_mismatch` | The server presented a key no pin matches. The detail names the offered key's fingerprint. Nothing is sent to the server. |
| `err.git.ssh_key_required`, `err.git.ssh_key_invalid` | No key, or a key that does not parse. |
| `err.git.ssh_key_passphrase` | The key is passphrase-protected and no passphrase is stored, or the passphrase does not open it. |
| `err.git.destination_refused` | The host resolves to an address Git access may not reach (below). |

## Network rules

An SSH Git host is resolved once and checked with the same rules as an HTTP Git host: loopback, link-local and
cloud-metadata addresses are refused, and private ranges are refused unless the repository's own host resolves
private. McHarbor then connects to the address it checked, so a name that changes between the check and the
connection is not followed. `MCHARBOR_GIT_EGRESS_ALLOW` (hosts, IPs or CIDRs, comma separated) allows a refused
address on purpose. SSH through a proxy is not supported.

## Write-back and pull requests

Commits are pushed over SSH. Opening or merging a pull request and posting preview comments use the Git host's API
with the repository's **API token**. Without a token an SSH-key repository works fully in write-back mode **Commit
to the branch**; in **Open a pull request** mode the `mcharbor/<stack>-<time>` branch is pushed but no pull request
is opened (the result says the repository has no token), **Merge pull request** is refused with
`err.gitops.merge.forge_denied`, and preview comments are not posted.

## CLI

```text
mcharbor gitops repo fetch-host-key git@github.com:team/infra.git
mcharbor gitops repo create --name infra --url git@github.com:team/infra.git \
    --ssh-key-file ./deploy_key --host-key SHA256:...
mcharbor gitops repo fetch-host-key git@github.com:team/infra.git --repo <id> --pin SHA256:... --yes
mcharbor gitops repo update <id> --known-hosts-file ./pinned_hosts
mcharbor gitops repo update <id> --api-token-file ./forge_token --ssh-passphrase-file ./key_pass
mcharbor gitops repo update <id> --clear-api-token
```

`fetch-host-key` prints each offered key's algorithm and fingerprint and stores nothing. `--repo <id> --pin
<fingerprint>` adds the offered key with that fingerprint to the repository's pins; a fingerprint the server did
not offer is refused, and the command asks before pinning unless `--yes`. The key file is read by the CLI and sent
in the request body; it is never printed. `--api-token-file` and `--ssh-passphrase-file` read the token and the
passphrase from files (a trailing newline is dropped) so neither appears on a command line; on `update`,
`--clear-api-token` and `--clear-ssh-passphrase` remove them.

## Permission keys

`git.view` to list and read repositories; `git.manage` to create, update, sync and fetch a host key.
