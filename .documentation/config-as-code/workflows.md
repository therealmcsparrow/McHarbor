# Workflows

Kind `Workflow`, zip folder `workflows`. Keys: `workflows.view` to export and plan,
`workflows.manage` to create or change, `workflows.delete` to delete (prune).

```yaml
apiVersion: mcharbor.io/v1
kind: Workflow
metadata:
  name: Nightly prune
spec:
  description: Prunes unused images every night.
  status: active
  canvas:
    nodes:
      - id: n1
        action: ssh-exec
        config:
          host: db.internal
          password: ${secret:WF_3FA2C1D0_PASSWORD}
    edges: []
  variables:
    region: eu
```

`canvas` is the editor's own document (nodes, edges, groups, viewport), so everything the
canvas stores round-trips. `status` is `draft` (default) or `active`; an active workflow's
triggers are armed as soon as it is applied. Saving goes through the workflow service, so the
`host_self.manage` decision is made for the applying user exactly as when saving in the editor.

## Credentials in node parameters

The backend has no per-node list of secret fields (the `secret: true` markers live in the
frontend node definitions and plugin bundles), so the export decides by **field name** and
**value shape**, and errs toward withholding:

- a string under a key containing `password`, `passwd`, `passphrase`, `secret`, `token`,
  `api_key` / `apikey`, `private_key`, `access_key`, `credential`, `authorization`, `bearer`,
  `cookie`, `signing_key` or `webhook_key` (any case), and
- a URL with a user and password in it (`https://user:pass@host`),

is exported as a reference, `${secret:WF_<hash>_<KEY>}`, never in clear. A value that already is
a `${secret:NAME}` reference is exported as it is. The same applies to workflow variables. A
field that only *looks* like a credential (`max_tokens` holding text, for example) is withheld
too.

## On import

- A literal value in one of those fields is **invalid** (*A secret field holds a literal value;
  use a ${secret:NAME} reference*).
- Every `${secret:NAME}` reference must exist in the vault (at any scope), or the document is
  **invalid** (*References a secret the vault does not hold; create it first*), naming the
  field and the secret. This is stricter than stacks, where a missing reference is a warning:
  a workflow node has no masked-value fallback.
- The one exception: the exact reference the export wrote for a field of the **same workflow**
  that currently stores a plain value at that place. It keeps the stored value, so exporting,
  editing the description and importing back never discards or rewrites a credential.

So a workflow exported from one instance and imported into another needs each `WF_…` secret
created in the vault there first, or the references replaced with names that exist.

## Not translated between instances

Channel ids, storage-location ids, registry ids and environment ids inside node parameters are
exported as they are. They are only meaningful on the instance that exported them.
