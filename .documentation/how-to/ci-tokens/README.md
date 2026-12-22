# Short-lived keys for CI

A CI job needs a credential, and a credential stored in CI settings lives for as long as nobody
remembers to rotate it. This guide keeps one long-lived **parent** key in the CI secret store,
locked to the runners' addresses, and has every job trade it for a **short-lived child** that
expires minutes after the job ends.

Two server features do the work:

| Feature | Where | What it does |
|---|---|---|
| IP allow-list | Security → API keys → create or edit a key, field "IP allow-list"; `mcharbor api-key create\|update --allow-cidr` | The key is refused (HTTP 403, `err.api_key.ip_denied`) from any address outside its list |
| Key exchange | `POST /api/api-keys/exchange`; `mcharbor token exchange` | Mints a child key that expires in 15 minutes by default, 60 at most |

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

## Planned: OIDC workload identity

A later release will let a job exchange its CI provider's OIDC token (GitHub Actions
`id-token`, GitLab `id_tokens`) for a short-lived key, with no stored secret at all. Until then,
the parent key above is the one stored secret, and its IP allow-list limits where it can be used.

## Related

- [API keys endpoints](../../api/endpoints/api-keys.md)
- [`mcharbor token exchange`](../../cli/reference/mcharbor_token_exchange.md)
- [Script the API](../api/README.md)
