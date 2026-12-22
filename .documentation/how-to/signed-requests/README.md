# Signed API requests

An API key is a bearer credential: anyone holding the string can use it. A key that leaks into a
proxy log, a CI log or shell history is the whole credential. A key that **requires signed
requests** adds a second secret that never travels: every request carries an HMAC-SHA256
signature over the key it is made with, its method, path, query, body and a timestamp, made with
a separate **signing secret**. A leaked key on its own is refused, and a captured request cannot
be replayed, edited, or replayed under another key.

| Feature | Where |
|---|---|
| Turn it on for a key | Security → API keys → create or edit a key, switch "Require signed requests"; `mcharbor api-key create --require-signed` (switching it on or off later is done in the web interface) |
| See which keys require it | The "Signed" badge next to the key name; the `SIGNED` column of `mcharbor api-key list`; `requireSignedRequests` in `GET /api/api-keys` |
| Sign from the CLI | `MCHARBOR_SIGNING_SECRET` (environment only) |

Turning the flag on needs `api_keys.manage`, the same as any other edit of a key
(`users.manage` as well for a service account's key). No new permission key exists for it.

## 1. Get the signing secret

Turning the flag on (when creating the key, or later in an edit) mints a signing secret,
`mchs_` followed by 64 hex characters. It is shown **once**, in the same dialog as the key or
on its own after an edit, and in the `signingSecret` field of the create or edit response.
The server stores it encrypted (AES-256-GCM, re-encrypted by key rotation like every other
sealed column) and never returns it again.

- Saving the form again with the switch still on keeps the secret.
- Switching it off forgets the secret; switching it on again mints a new one. Two edits racing
  on the switch cannot both win: the second gets `409 err.api_key.signing_state_changed`.
- Rotating a signed key replaces the key **and** the signing secret, and shows both once.
- A short-lived key exchanged from a signed key (`POST /api/api-keys/exchange`) is signed too,
  with a **signing secret of its own**, returned once as `signingSecret` in the exchange
  response. The exchange call itself must be signed by the parent.

### Who may change it

| Change | Signed-in user | Signed API key | API key that does not sign |
|---|---|---|---|
| Edit a key (name, grants, allow-list) | yes, after confirming the password or an authenticator code | yes | no (`403 err.api_key.signing_needs_signed_caller`) |
| Turn signing on or off | yes, after confirming; switching off is audited as a warning | no (`403 err.api_key.signing_needs_session`) | no (same) |
| Rotate a signed key | yes | yes | no (`403 err.api_key.signing_needs_signed_caller`) |

Every edit from the web interface asks for the password or an authenticator code first: the
edit dialog opens a five-minute step-up window for the scope `api_keys.edit`
(`POST /api/auth/sudo`), and `PATCH /api/api-keys/{id}` from a session without one answers
`403 err.auth.sudo_required`. An API key cannot step up, which is why only a signed key may edit
keys at all, and never the signing switch.

An API key also cannot edit or rotate a key that can do more than it can (more permissions, or
environments outside its own fence): `400 err.api_key.grant_exceeds_caller`.

## 2. Sign each request

Send the key as usual and add four headers:

| Header | Value |
|---|---|
| `Authorization` | `Bearer mch_…`, unchanged |
| `X-McHarbor-Content-SHA256` | The lower-case hex SHA-256 of the body (of the empty string when there is none), or `UNSIGNED-PAYLOAD` for a large upload (below). Always sent |
| `X-McHarbor-Timestamp` | Unix time in seconds; refused when more than 300 seconds from the server's clock either way |
| `X-McHarbor-Nonce` | 16 to 128 characters of `A–Z a–z 0–9 _ -`, new for every request; a second use is refused |
| `X-McHarbor-Signature` | `v1=` followed by the lower-case hex HMAC-SHA256 of the canonical string, keyed with the signing secret's text |

The **canonical string** is eight lines joined with a newline (`\n`), with no newline at the end:

```text
MCHARBOR-HMAC-SHA256
<the first 12 characters of the API key, e.g. mch_0a1b2c3d>
<method, upper case>
<path exactly as sent, percent-encoded, without the query>
<canonical query>
<the X-McHarbor-Timestamp value>
<the X-McHarbor-Nonce value>
<the X-McHarbor-Content-SHA256 value>
```

- **Key line**: the key's first 12 characters, which is the key prefix the list shows without
  its trailing `...`. A signature is therefore only valid with the key it was made for.
- **Canonical query**: percent-encode every key and every value per RFC 3986 (leave
  `A–Z a–z 0–9 - . _ ~` as they are, write every other byte as `%XX` in upper case, so a space
  is `%20`, never `+`), write each pair as `key=value`, sort the pairs **by encoded key only**,
  keeping the values of a repeated key in the order they appear in the URL, and join with `&`.
  A key with no `=` counts as an empty value (`flag=`). No query is an empty line.
- **Path**: what the server receives. Behind a reverse proxy that rewrites or strips a path
  prefix, sign the path McHarbor sees.
- **Body**: the server checks the signature and the timestamp before it reads the body, then
  reads it and refuses the request if its hash is not the signed one.

### Worked example

With the key `mch_0123abcd…` and the signing secret
`mchs_0000000000000000000000000000000000000000000000000000000000000000`, a
`POST /api/stacks/web/deploy?env=prod&b=2&a=hello%20world&a=1` with an empty body, timestamp
`1766361600` and nonce `0123456789abcdef`:

```text
MCHARBOR-HMAC-SHA256
mch_0123abcd
POST
/api/stacks/web/deploy
a=hello%20world&a=1&b=2&env=prod
1766361600
0123456789abcdef
e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855
```

signs to `v1=f714f76083f7b698bb99491863b461b8b42482709c03a23370b69a42df6a3720`. The server's
own test and the CLI's test both check this vector.

### Large uploads

Up to 8 MiB the server reads the body, hashes it and passes the same bytes on. A
`multipart/form-data` or `application/octet-stream` upload that is larger, or streamed without a
`Content-Length`, may send `X-McHarbor-Content-SHA256: UNSIGNED-PAYLOAD` and sign that literal
instead of a hash. The key, method, path, query, timestamp and nonce are still signed, and TLS
protects the bytes. `UNSIGNED-PAYLOAD` is refused for any other content type (a JSON command
is always hashed) and for a body of 8 MiB or less. A body over 8 MiB that is not sent as
`UNSIGNED-PAYLOAD` is refused with `err.api_key.signature_body_too_large`.

## 3. Examples

### curl and openssl

```bash
KEY="mch_..."                        # the API key
SECRET="mchs_..."                    # its signing secret
URL="https://mcharbor.example.com"

METHOD=POST
REQ_PATH="/api/api-keys/exchange"
QUERY=""                             # already canonical: pairs sorted by key, RFC 3986-encoded
BODY='{"ttlMinutes":15}'

TS=$(date +%s)
NONCE=$(openssl rand -hex 16)
BODY_HASH=$(printf '%s' "$BODY" | openssl dgst -sha256 -hex | sed 's/^.* //')
CANONICAL=$(printf 'MCHARBOR-HMAC-SHA256\n%s\n%s\n%s\n%s\n%s\n%s\n%s' \
  "${KEY:0:12}" "$METHOD" "$REQ_PATH" "$QUERY" "$TS" "$NONCE" "$BODY_HASH")
SIG=$(printf '%s' "$CANONICAL" | openssl dgst -sha256 -hmac "$SECRET" -hex | sed 's/^.* //')

curl -fsS -X "$METHOD" "$URL$REQ_PATH${QUERY:+?$QUERY}" \
  -H "Authorization: Bearer $KEY" \
  -H "X-McHarbor-Content-SHA256: $BODY_HASH" \
  -H "X-McHarbor-Timestamp: $TS" \
  -H "X-McHarbor-Nonce: $NONCE" \
  -H "X-McHarbor-Signature: v1=$SIG" \
  -H "Content-Type: application/json" \
  --data-binary "$BODY"
```

`--data-binary` sends the body byte for byte; `-d` would strip newlines and break the hash. For
a `GET`, set `BODY=''` and leave out `--data-binary`.

### Go

```go
package mcharborsign

import (
	"bytes"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"time"
)

// Sign adds the signature headers to req, made with key, whose body is body (nil for none).
func Sign(req *http.Request, body []byte, key, secret string) error {
	nonce := make([]byte, 16)
	if _, err := rand.Read(nonce); err != nil {
		return err
	}
	ts := strconv.FormatInt(time.Now().Unix(), 10)
	n := hex.EncodeToString(nonce)
	sum := sha256.Sum256(body)
	bodyHash := hex.EncodeToString(sum[:])
	query, err := canonicalQuery(req.URL.RawQuery)
	if err != nil {
		return err
	}
	canonical := strings.Join([]string{"MCHARBOR-HMAC-SHA256", key[:12], strings.ToUpper(req.Method),
		req.URL.EscapedPath(), query, ts, n, bodyHash}, "\n")
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(canonical))
	req.Header.Set("Authorization", "Bearer "+key)
	req.Header.Set("X-McHarbor-Content-SHA256", bodyHash)
	req.Header.Set("X-McHarbor-Timestamp", ts)
	req.Header.Set("X-McHarbor-Nonce", n)
	req.Header.Set("X-McHarbor-Signature", "v1="+hex.EncodeToString(mac.Sum(nil)))
	return nil
}

func canonicalQuery(raw string) (string, error) {
	values, err := url.ParseQuery(raw) // keeps each key's values in URL order
	if err != nil {
		return "", err
	}
	keys := make([]string, 0, len(values))
	for k := range values {
		keys = append(keys, k)
	}
	sort.Slice(keys, func(i, j int) bool { return escape(keys[i]) < escape(keys[j]) })
	var pairs []string
	for _, k := range keys {
		for _, v := range values[k] {
			pairs = append(pairs, escape(k)+"="+escape(v))
		}
	}
	return strings.Join(pairs, "&"), nil
}

func escape(s string) string {
	var b bytes.Buffer
	for i := 0; i < len(s); i++ {
		c := s[i]
		if 'A' <= c && c <= 'Z' || 'a' <= c && c <= 'z' || '0' <= c && c <= '9' || strings.IndexByte("-._~", c) >= 0 {
			b.WriteByte(c)
		} else {
			b.WriteString("%" + strings.ToUpper(hex.EncodeToString([]byte{c})))
		}
	}
	return b.String()
}
```

### Python

```python
import hashlib, hmac, secrets, time, urllib.parse, urllib.request

def canonical_query(raw: str) -> str:
    enc = lambda s: urllib.parse.quote(s, safe="-_.~")
    pairs = [(enc(k), enc(v)) for k, v in urllib.parse.parse_qsl(raw, keep_blank_values=True)]
    pairs.sort(key=lambda kv: kv[0])  # stable: a repeated key keeps its values in URL order
    return "&".join(f"{k}={v}" for k, v in pairs)

def signed_request(url: str, method: str, key: str, secret: str, body: bytes = b"") -> urllib.request.Request:
    parts = urllib.parse.urlsplit(url)
    ts, nonce = str(int(time.time())), secrets.token_hex(16)
    body_hash = hashlib.sha256(body).hexdigest()
    canonical = "\n".join([
        "MCHARBOR-HMAC-SHA256", key[:12], method.upper(), parts.path or "/",
        canonical_query(parts.query), ts, nonce, body_hash,
    ])
    sig = hmac.new(secret.encode(), canonical.encode(), hashlib.sha256).hexdigest()
    return urllib.request.Request(url, data=body or None, method=method, headers={
        "Authorization": f"Bearer {key}",
        "X-McHarbor-Content-SHA256": body_hash,
        "X-McHarbor-Timestamp": ts,
        "X-McHarbor-Nonce": nonce,
        "X-McHarbor-Signature": f"v1={sig}",
        "Content-Type": "application/json",
    })

req = signed_request("https://mcharbor.example.com/api/api-keys?rotateAfterDays=90", "GET", KEY, SECRET)
print(urllib.request.urlopen(req).read())
```

### Terraform

```hcl
provider "mcharbor" {
  endpoint       = "https://mcharbor.example.com"
  api_key        = var.mcharbor_api_key
  signing_secret = var.mcharbor_signing_secret # or MCHARBOR_SIGNING_SECRET
}
```

With `signing_secret` set (or `MCHARBOR_SIGNING_SECRET` in the environment), the provider
signs every request it makes. Both attributes are sensitive and never shown in a plan.

### MCP clients

An MCP client such as Claude Code sends fixed headers, so it cannot sign each request itself.
Run the CLI's local signing proxy and point the client at it, with no `Authorization` header:

```bash
export MCHARBOR_API_KEY="mch_..." MCHARBOR_SIGNING_SECRET="mchs_..."
mcharbor mcp proxy                     # listens on 127.0.0.1:8765
claude mcp add --transport http mcharbor http://127.0.0.1:8765/api/mcp
```

The proxy forwards only `/api/mcp`, drops any cookie, adds the key and a fresh signature to
every request, and listens on loopback only: any process that can reach the port acts with the
key. `mcharbor mcp config` prints these lines when `MCHARBOR_SIGNING_SECRET` is set.

### The McHarbor CLI

```bash
export MCHARBOR_API_KEY="mch_..."
export MCHARBOR_SIGNING_SECRET="mchs_..."
mcharbor stack list
```

With `MCHARBOR_SIGNING_SECRET` set, the CLI signs every request it makes, including the
`mcharbor exec` terminal connection. It hashes every body, buffering a streamed one, except a
`multipart/form-data` or `application/octet-stream` upload over 8 MiB or of unknown length,
which it sends as `UNSIGNED-PAYLOAD`. The secret is read from the environment only, never from a
flag, so it stays out of shell history and process lists. `mcharbor doctor` reports that
signing is on.

- `mcharbor api-key create <name> --require-signed …` prints the key on the first line of
  stdout and the signing secret on the second.
- `mcharbor api-key update` (name, allow-list) works only with a key that signs its own
  requests; the signing switch itself is changed in the web interface, after a step-up.
- `mcharbor mcp proxy` is the local signing proxy for MCP clients (above).
- `mcharbor token exchange --signing-secret-file <path>` writes the child's signing secret to a
  new file only you can read; with `MCHARBOR_SIGNING_SECRET` set the flag is required.

## What goes wrong

Every refusal is HTTP 401. The key's usage history records it with the outcome "Signature
refused" (`signature_invalid`), and the audit log gets a `signature_refused` row on the key
with `reason=<code below>`, at most one per key and reason per minute. The row never holds
the signature, the nonce or either secret.

| Code | Cause |
|---|---|
| `err.api_key.signature_required` | The key requires signing and the request has no `X-McHarbor-Signature`. A plain Bearer request, or a tool not given the signing secret |
| `err.api_key.signature_malformed` | Timestamp, nonce or `X-McHarbor-Content-SHA256` missing or malformed, a signature that is not `v1=` and 64 hex characters, or `UNSIGNED-PAYLOAD` on a body of 8 MiB or less or of a type other than `multipart/form-data` / `application/octet-stream` |
| `err.api_key.signature_stale` | The timestamp is more than 300 seconds from the server's clock. Check NTP on both ends |
| `err.api_key.signature_invalid` | The HMAC does not match, or the body does not match its signed hash: wrong signing secret (one from before a rotation or a switch off and on, or a parent's secret used for an exchanged child), a missing or wrong key line, a body changed after hashing, the query not sorted or encoded as above (`+` for a space, values of a repeated key reordered), or a proxy that rewrites the path |
| `err.api_key.signature_replayed` | The nonce was already used in the last five minutes, by this key, its parent or another child of that parent |
| `err.api_key.signature_body_too_large` | The body is over 8 MiB and was not sent as `UNSIGNED-PAYLOAD` |
| `err.api_key.signing_unavailable` (503, on save) | The server has no encryption service, so it cannot store a signing secret |

Signature headers on a key that does not require signing are ignored. An exchanged key whose
parent no longer exists is refused as revoked.

## Limits

- The nonce ledger lives in the database, so a request accepted by one node of a cluster is
  refused as a replay on every other node. Each signed request costs one database write and
  one read.
- Browser sessions are not affected; signing applies to API keys only.
