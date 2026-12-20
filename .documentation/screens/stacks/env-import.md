# Stacks: Importing a .env file

The **Import .env** button on a managed stack's **Environment** tab reads a `.env` file into the
stack's variables, and can move the credentials in it into the [vault](../security/secrets.md)
on the way. The same import runs from a terminal with
[`mcharbor stack env import`](../../cli/reference/mcharbor_stack_env_import.md).

## Permissions

| Key | What it unlocks |
|---|---|
| `stacks.manage` | Previewing and applying an import. Without it the button is disabled and names the key |
| `secrets.manage` and `secrets.use` | Storing a row in the vault. Without both, the vault checkboxes are disabled and the dialog says which keys are missing; the rest of the import still works |
| `secrets.use` at the secret's scope | Linking a vault secret that already exists |

Both calls decide on the environment the stack belongs to, like every other
`/api/stacks/{name}` route. A stack that runs McHarbor itself also needs `host_self.manage` to
apply.

## The steps

1. **Paste or choose.** Paste `.env` text, or choose a file. The text is read in the browser and
   sent as text; up to 1 MiB and 2,000 variables.
2. **Preview.** Nothing is stored yet. Each variable is listed as **New**, **Changed** or
   **Unchanged** against what the stack holds now. A value that looks like a credential is
   never sent back to the browser: the row says **Hidden**.
3. **Choose what goes to the vault.** Rows that look like credentials (a name with `PASSWORD`,
   `TOKEN`, `SECRET`, `KEY`, `DSN` and the like, or a value the shared classifier recognises)
   start ticked. Untick any of them, tick any other row, and edit the vault name; it starts as
   `<STACK>_<KEY>` in capitals. An empty value or one that already is a `${secret:NAME}`
   reference cannot be vaulted.
4. **Merge or replace.** *Merge* (the default) adds and updates these variables and keeps the
   others. *Replace* makes the file the stack's whole set; it asks first and lists the variables
   it removes.
5. **Import.** The summary says how many variables were added, changed, left alone and removed,
   and which vault secrets were created or linked.

A running stack uses the new values the next time it is deployed.

## What the vault rows do

A ticked row creates a vault secret (kind `env`, scoped to the stack) holding the value, and the
stack stores `${secret:NAME}` instead of the value. The value is resolved when the stack is
deployed, as for any other reference.

If the name is already taken, the row asks you to **link the existing secret** (the stack then
points at it and the file's value is ignored) or to **rename** the new one. An existing secret is
never overwritten.

When you link, a **Keep the secret's value if it differs from the file** box appears. Without it the
import is refused when the file's value is not the secret's, so a link never changes a value by
surprise; with it the stack runs the secret's value (the CLI's `--accept-different`).

The import is all or nothing. The vault secrets are created first; if saving the stack fails
afterwards, they are removed again and the stack is left as it was.

## What the parser accepts

| Input | Result |
|---|---|
| `# comment` and blank lines | Skipped; `KEY=value # note` ends the value at the space before `#` |
| `export KEY=value` | The `export` is dropped |
| `KEY=value`, `KEY='value'`, `KEY="value"` | Single quotes keep the text as written; double quotes understand `\n`, `\r`, `\t`, `\"`, `\\` and `\$` |
| A double- or single-quoted value over several lines | One value with real line breaks |
| `KEY=` | An empty value |
| The same key twice | The last one wins, with a note naming the line |
| `${VAR}` and `$VAR` | Kept literally; nothing is expanded |
| A name that is not letters, digits and underscores, or starts with a digit; a line with no `=`; a quote that never closes; text after a closing quote | Refused with the line number. Nothing is imported until the lines are fixed |

A quoted value is read to its closing quote even when text follows it: the whole span is
refused as one error on the line the value starts on, and no line inside it is read as a
variable of its own. Findings are listed up to 100 of each kind, with the count of the rest.

## The hidden-value placeholder and vault references

- A value equal to the hidden-value placeholder (`••••••••`, what the Environment tab shows for
  a credential) keeps the stored value, as a save from the editor does. With nothing stored for
  that key, or on a row going to the vault, the row is refused with its line number
  (`masked_value`); the bullets are never stored.
- A plain value that contains `${secret:NAME}` needs `secrets.use` at that secret's scope,
  the same check as linking. A reference to a secret you may not use, or that cannot be found,
  refuses the import (`secret_reference_denied`, `secret_reference_unknown`). Editing a variable
  by hand through the Environment tab's own save is not covered by this check.

## The `.env` file McHarbor writes

Values are written as `KEY=value`, in key order. A value Compose would misread (a line break,
a leading or trailing space, a leading `'`, `"` or `#`, or ` #` inside) is written double-quoted
with `\\`, `\"` and line breaks escaped, so a multiline value such as a private key stays on one
line of the file. Any other value is written exactly as before. This applies to every write of
the stack's `.env`, not only imports.

## Audit

An applied import writes `stack.env_import` for the stack with the mode, the counts (added,
changed, unchanged, removed) and the names of the vault secrets created or linked. It never
carries a value.

## Related

- [Stacks](./README.md)
- [Secrets](../security/secrets.md): scopes, linking and rotation
- [API: stacks](../../api/endpoints/stacks.md)
