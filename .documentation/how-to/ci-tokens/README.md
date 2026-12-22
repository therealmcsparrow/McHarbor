# Short-lived keys for CI

A CI job needs a credential, and a credential stored in CI settings lives for as long as nobody
remembers to rotate it. This guide keeps one long-lived **parent** key in the CI secret store,
locked to the runners' addresses, and has every job trade it for a **short-lived child** that
expires minutes after the job ends.

Two server features do the work, and a third removes the stored key altogether:

| Feature | Where | What it does |
|---|---|---|
| IP allow-list | Security → API keys → create or edit a key, field "IP allow-list"; `mcharbor api-key create\|update --allow-cidr` | The key is refused (HTTP 403, `err.api_key.ip_denied`) from any address outside its list |
| Key exchange | `POST /api/api-keys/exchange`; `mcharbor token exchange` | Mints a child key that expires in 15 minutes by default, 60 at most |
| OIDC workload identity | Security → API keys → Workload identity; `POST /api/auth/workload/exchange`; `mcharbor token exchange --oidc-from-env github\|gitlab` | Trades the CI job's own OIDC token for a short-lived key; see [the last section](#oidc-workload-identity-no-stored-secret-at-all) |

## 1. Create the parent key

Give it only what the pipeline needs, and fence it to the runners' egress addresses:

```bash
mcharbor api-key create ci-deploy \
  --scope stacks.view --scope stacks.manage \
  --env-scope <environment-id> \
  --allow-cidr 203.0.113.0/24 \
  --allow-cidr 2001:db8:42::/48
```

The key is printed once. Store it as a masked CI secret (`MCHARBOR_PARENT_KEY` below), never
in the repository.

The allow-list takes IPv4 and IPv6 addresses and CIDRs, at most 32 entries. A single address
is stored as a host prefix (`203.0.113.7` becomes `203.0.113.7/32`). An empty list means any
address. A malformed entry is refused on save with `err.api_key.cidr_invalid`.

**Behind a reverse proxy**, McHarbor judges the address its socket saw unless the proxy is
listed in `MCHARBOR_TRUSTED_PROXY_CIDRS`. Only then does it read `X-Forwarded-For`, walking it
from the right past trusted hops. A forwarding header from any other peer is ignored, so a
client cannot talk its way into an allow-list by sending one.

## 2. Exchange it at the start of each job

The samples assume `mcharbor` is on the runner's `PATH`; the [command-line client](../../cli/README.md)
page covers installing it, including downloading it from your own server
(`GET /api/cli/download/{os}/{arch}`).

`mcharbor token exchange` reads the parent key from `MCHARBOR_API_KEY` and prints only the
child key on stdout. Everything you leave out is inherited from the parent; everything you
give can only narrow it:

| Flag | Rule |
|---|---|
| `--ttl` | Whole minutes, `1m` to `60m`; `15m` when omitted. The child never outlives the parent's own expiry. |
| `--scope`, `--role` | Naming either replaces both grant lists. A scope must be one the parent holds (directly or through one of its roles); a role must be one of the parent's. `*` only if the parent has `*`. |
| `--env-scope` | A fenced parent's child must name a subset of the parent's environments. |
| `--allow-cidr` | Every entry must lie inside one of the parent's entries. A restricted parent cannot mint an unrestricted child. |

Any ordinary key can be a parent, including one minted by `mcharbor login --device`: a device
sign-in key is a normal key and may exchange itself. A parent can have at most 50 unexpired
children at a time.

`0.0.0.0/0` and `::/0` are accepted in an allow-list, but they match every address of their
family; the key form and the CLI warn when you use one.

A child is marked **Short-lived** in the key list. It cannot be edited, rotated or exchanged
again. Revoking or rotating the parent revokes every child at once, and a child whose parent
is revoked, expired or deleted is refused even before that. Expired children are deleted 24
hours after they expire, together with their usage history.

A parent that [requires signed requests](../signed-requests/README.md) must sign the exchange
call, and its child is signed too, with a signing secret of its own returned once in the
exchange response. With `MCHARBOR_SIGNING_SECRET` set, `mcharbor token exchange` needs
`--signing-secret-file <path>` and writes the child's secret there.

### GitHub Actions

```yaml
jobs:
  deploy:
    runs-on: self-hosted   # a runner whose egress address is in the parent key's allow-list
    env:
      MCHARBOR_URL: https://mcharbor.example.com
    steps:
      - uses: actions/checkout@v4
      - name: Exchange for a short-lived key
        env:
          MCHARBOR_API_KEY: ${{ secrets.MCHARBOR_PARENT_KEY }}
        run: |
          key="$(mcharbor token exchange --ttl 15m --scope stacks.manage)"
          echo "::add-mask::$key"
          echo "MCHARBOR_API_KEY=$key" >> "$GITHUB_ENV"
      - name: Deploy
        run: mcharbor stack up my-stack
```

`::add-mask::` keeps the child key out of the job log; the next steps see it as
`MCHARBOR_API_KEY`.

### GitLab CI

```yaml
deploy:
  stage: deploy
  tags: [mcharbor-runner]   # a runner whose egress address is in the parent key's allow-list
  variables:
    MCHARBOR_URL: https://mcharbor.example.com
  script:
    - export MCHARBOR_API_KEY="$(MCHARBOR_API_KEY="$MCHARBOR_PARENT_KEY" mcharbor token exchange --ttl 15m --scope stacks.manage)"
    - mcharbor stack up my-stack
```

Define `MCHARBOR_PARENT_KEY` under Settings → CI/CD → Variables with **Masked** and
**Protected** set, so only protected branches can reach it.

### Without the CLI

```bash
curl -fsS -X POST "$MCHARBOR_URL/api/api-keys/exchange" \
  -H "Authorization: Bearer $MCHARBOR_PARENT_KEY" \
  -H "Content-Type: application/json" \
  -d '{"ttlMinutes": 15, "scopes": ["stacks.manage"]}' | jq -r .data.key
```

## What goes wrong

| Symptom | Cause |
|---|---|
| `403 err.api_key.ip_denied` | The address McHarbor resolved is outside the key's list, or outside its parent's list. Behind a proxy, check `MCHARBOR_TRUSTED_PROXY_CIDRS`; the key's usage history (Security → API keys → the key) shows the peer and client addresses and the outcome **IP not allowed**. |
| `403 err.api_key.exchange_not_allowed` | The calling key is itself a child, or is revoked or expired. |
| `400 err.api_key.exchange_exceeds_parent` | A requested scope, role, environment or CIDR is wider than the parent's. |
| `400 err.api_key.exchange_ttl` | `ttlMinutes` is outside 1 to 60. |
| `403 err.api_key.exchange_needs_key` | The call came from a browser session; exchange needs a Bearer API key. |
| `429 err.api_key.exchange_too_many` | The parent already has 50 unexpired children. Wait for one to expire, or revoke and rotate the parent. |
| `429` (rate limit) | More than 30 exchanges per minute from one client address. |

## OIDC workload identity: no stored secret at all

GitHub Actions and GitLab CI can hand each job a signed OIDC ID token that says which
repository, branch and pipeline it runs for. A **trust policy** tells McHarbor which of those
tokens it accepts; a job then trades its token for a short-lived key, and nothing long-lived is
stored in CI. This replaces the parent key of sections 1 and 2.

### 1. Create a trust policy

Security → API keys → section "Workload identity" → "Add trust policy". Creating, editing or
deleting one needs `api_keys.workload.manage` as a global grant, a signed-in browser session (an
API key is refused with `403 err.api_key.workload.session_required`) and a step-up: the section
asks for your password or authenticator code once and then not again for five minutes
(`POST /api/auth/sudo` with scope `api_keys.workload_policy`; without it the routes answer
`403 err.auth.sudo_required`). `api_keys.view` or `api_keys.workload.manage` lists the policies.

| Field | Rule |
|---|---|
| Issuer | Preset "GitHub Actions" (`https://token.actions.githubusercontent.com`, or with a `/<enterprise>` path), "GitLab" (`https://gitlab.com`; enter your own URL for self-managed GitLab) or "Custom OIDC issuer". Must be an `https` URL; the token's `iss` must equal it exactly. The server derives the preset for GitHub's and gitlab.com's issuers and refuses any other preset for them (`400 err.api_key.workload.preset_invalid`), so their stricter claim rules always apply. |
| Audience | Left empty, the address you reached McHarbor at when saving (scheme and host, such as `https://mcharbor.example.com`); the form shows it. The token's `aud` must contain it. Naming the instance means a token a CI job requested for another McHarbor is refused here. |
| Claim rules | 1 to 16 rules of a claim name and a pattern; every rule must match. `*` matches any run of characters (slashes included) and `?` one character. At least one rule must pin the owner: for GitHub a rule on `repository`, `repository_owner`, `repository_id`, `repository_owner_id` or `sub`; for GitLab on `project_path`, `namespace_path`, `project_id`, `namespace_id` or `sub`; for a custom issuer any claim except `iss`, `aud`, `jti`, `iat`, `exp`, `nbf`, `event_name`, `environment` and any claim starting with `ref`. Its pattern must be literal or have a literal part ending in `/` before the first wildcard, so `acme/*` and `acme/app` are accepted, `*/app` and `acme*` are not. A `sub` rule pins only when it starts with the owner: on GitHub `repo:<owner>/`, `repository_owner:<owner>:` or `repository_owner_id:<id>:`, on GitLab `project_path:<group>/`. **Prefer the numeric IDs** (`repository_owner_id` or `repository_id`, `namespace_id` or `project_id`): a deleted and re-created account with the same name cannot take them over. |
| Roles, Environments, Additional permissions | At least one role. You can only grant what you hold yourself, as for any key. Chosen permissions narrow the key to just those, and each must be carried by one of the roles. |
| Key lifetime | 1 to 60 minutes, 15 by default. A job may ask for less. |
| Maximum token age | 1 to 360 minutes, 60 by default: how long after its `iat` a token may still be exchanged. A GitLab ID token is issued when the job starts and stays valid for the job's timeout, so a job that exchanges late in a long run (a build of more than an hour before the deploy step) needs a higher value. Keep it as low as the pipeline allows. |
| Accept exchanges | Switched off, the policy accepts no token and its live keys stop working at once. |

Each policy gets its own service account, `workload-<policy id>`, named `Workload: <policy
name>`, holding the policy's roles. The keys it mints belong to that account and can do no more
than the roles, the chosen permissions and the environment fence allow.

Saving a changed policy revokes every live key it minted, and an exchange that matched the policy
before the save is refused rather than minted under the old rules. Deleting one revokes them,
disables its service account and keeps that account so the audit trail still names it. The
service account is marked as a workload principal: its roles cannot be edited under **Users**
(`409 err.user_role.workload_principal`) and runbook automation neither lists nor accepts it. Its
keys come only from the policy: no service principal can be given a key by hand.

### 2. Exchange the token in the job

`POST /api/auth/workload/exchange` takes `{"token": "<id token>"}`, plus `policy` (an id or
name, needed only when several policies accept the token) and `ttlMinutes` (at most the policy's).
It needs no API key, is limited to 30 calls per minute per client address, and returns the key
once. The server checks the token's signature against the issuer's published keys (RS256, RS384,
RS512, PS256, ES256 and ES384; never `none` or HMAC), `iss`, `aud`, `exp` and `nbf` with 60
seconds of clock skew, that `iat` is no older than the policy's maximum token age (never more than
6 hours), and that the token is valid for at
most 24 hours. Each token is accepted once: its `jti` is remembered until it expires. Until the
signature verifies, a token from an issuer no enabled policy names gets the same
`401 err.api_key.workload.token_invalid` as a forged one, so the route does not reveal which
issuers are trusted.

The issuer's keys are read through its discovery document (`/.well-known/openid-configuration`)
over `https` only, never through a redirect to plain `http`, and cached for 10 minutes; a token
signed by a key the cache does not know triggers one refresh. An issuer is contacted at most once
every 30 seconds, failed attempts included, and one fetch serves every request waiting for it.
If the issuer cannot be reached, keys fetched in the last 60 minutes keep verifying. Only an
issuer some enabled policy names is ever contacted.

The minted key is a short-lived key like an exchanged child: it cannot be edited, rotated or
exchanged again, and it is deleted 24 hours after it expires. The exchange is audited as
`apikey.workload_exchange`, attributed to the policy's service account, with the policy and the
token's identifying claims (`sub`, `repository`, `ref`, the rule claims and a digest of `jti`),
never the token. A token whose signature verified but that no policy accepts is audited as
`apikey.workload_exchange_refused` (warning) with the same claim summary.

### GitHub Actions with OIDC

```yaml
permissions:
  id-token: write   # lets the job request an OIDC token
  contents: read

jobs:
  deploy:
    runs-on: ubuntu-latest
    env:
      MCHARBOR_URL: https://mcharbor.example.com
    steps:
      - uses: actions/checkout@v4
      - name: Exchange the OIDC token for a short-lived key
        run: |
          key="$(mcharbor token exchange --oidc-from-env github)"
          echo "::add-mask::$key"
          echo "MCHARBOR_API_KEY=$key" >> "$GITHUB_ENV"
      - name: Deploy
        run: mcharbor stack up my-stack
```

A matching policy: preset "GitHub Actions", rules `repository` = `acme/app` and `ref` =
`refs/heads/main` (better: `repository_id` = the repository's numeric id). The CLI asks GitHub
for the audience `MCHARBOR_URL` names (scheme and host), the policy's default; `--audience`
overrides it when the job reaches McHarbor at another address.

### GitLab CI with OIDC

```yaml
deploy:
  stage: deploy
  id_tokens:
    MCHARBOR_ID_TOKEN:
      aud: https://mcharbor.example.com   # the policy's audience
  variables:
    MCHARBOR_URL: https://mcharbor.example.com
  script:
    - export MCHARBOR_API_KEY="$(mcharbor token exchange --oidc-from-env gitlab)"
    - mcharbor stack up my-stack
```

`--oidc-from-env gitlab` reads `MCHARBOR_ID_TOKEN`. A matching policy: preset "GitLab", rules
`project_path` = `acme/infra` (better: `project_id`) and `ref_protected` = `true`.

Any other CI system: write the token to a file and run
`mcharbor token exchange --oidc-token-file <file>`, or call the route directly:

```bash
curl -fsS -X POST "$MCHARBOR_URL/api/auth/workload/exchange" \
  -H "Content-Type: application/json" \
  -d "{\"token\": \"$ID_TOKEN\"}" | jq -r .data.key
```

With an OIDC flag, `--ttl` shortens the policy's lifetime and `--policy` names a policy;
`--scope`, `--role`, `--env-scope`, `--allow-cidr` and `--name` are refused, since the policy
sets the grant.

### When an exchange is refused

| Symptom | Cause |
|---|---|
| `401 err.api_key.workload.token_invalid` | Not a signed JWT, an issuer no enabled policy names, an algorithm outside the list, a signature that does not verify against the issuer's keys, or a missing `jti`, `iat` or `exp`. |
| `401 err.api_key.workload.token_expired` | Expired, not valid yet, issued longer ago than the matching policy's maximum token age (60 minutes unless raised, 360 at most), or valid for more than 24 hours. For a long GitLab job, raise the policy's maximum token age. |
| `401 err.api_key.workload.replay` | This token was already exchanged. Request a new one. |
| `403 err.api_key.workload.no_policy` | The signature verified, but no enabled policy's audience and rules all match. Audited as `apikey.workload_exchange_refused`. |
| `409 err.api_key.workload.ambiguous` | Several policies accept the token; pass `--policy`. |
| `400 err.api_key.workload.ttl_exceeds_policy` | `--ttl` is longer than the policy's lifetime. |
| `429 err.api_key.workload.too_many` | The policy already has 100 unexpired keys. |
| `503 err.api_key.workload.keys_unavailable` | McHarbor could not read the issuer's discovery document or keys: not `https`, a redirect to `http`, larger than 256 KiB, slower than 10 seconds, or an address the egress guard refuses (loopback, link-local, cloud metadata). |

## Related

- [API keys endpoints](../../api/endpoints/api-keys.md)
- [`mcharbor token exchange`](../../cli/reference/mcharbor_token_exchange.md)
- [Script the API](../api/README.md)
