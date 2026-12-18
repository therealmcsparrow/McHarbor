# secrets-keeper

A `secret-source` plugin for Keeper Secrets Manager (KSM). KSM's transport is encrypted end to end
with server keys pinned in Keeper's SDK, so this plugin uses
`github.com/keeper-security/secrets-manager-go/core` (no further dependencies) in its own `go.mod`.

Reference a record field:

```text
${secret:ext://<source-name>/<record-uid>[#field]}            standard field, default password
${secret:ext://<source-name>/<record-uid>/custom_field#<label>}  custom field by label
```

## Credentials

In the Keeper Admin Console, open the Secrets Manager application, add a device and generate a
**base64 configuration**. Store it as the source's credentials secret in the McHarbor vault. It holds
the server region and the device keys; the source needs no other setting.

The plugin checks the configuration's shape (`clientId`, `privateKey`, `appKey`, `hostname`) before
handing it to the SDK, whose loader would otherwise log the first characters of whatever it was
given, and runs the SDK at critical log level only.

## Timeouts

The SDK takes no `context.Context`. Each call runs under the plugin's 9 s budget, and the SDK's
HTTP transport has its own dial, TLS and response-header timeouts, so a call cannot outlive it.

## Routes

`POST /api/secrets-keeper/get` and `POST /api/secrets-keeper/test`, gated on `secrets.use`, called by
the host in-process. Failures answer a fixed `secrets_keeper.*` code; the SDK's wording is used only
to classify a failure.

## Build

```bash
cd src/plugins/Plugins/secrets-keeper/frontend && npm install && npm run build
```
