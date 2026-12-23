# Passkeys

A passkey signs a user in with a fingerprint, a face, a PIN or a security key instead of their password. The
password keeps working: a user picks either one on the login page.

## Turn it on

**Security → Authentication → Passkeys**: enter the web address people open McHarbor at, such as
`https://harbor.example.com`. It needs `settings.manage`. Empty turns passkeys off, which is the default.

- The address must be `https` with a host name. Browsers refuse passkeys on an IP address and, except for
  `localhost`, on plain `http`.
- A passkey belongs to the host name. Changing the port keeps it working; changing the host name does not, and the page
  says how many stop working. They work again when the old host name comes back.
- On any other address the login page does not offer passkeys.

## Use it

- **Add one**: Profile → Security → Passkeys → **Add passkey**. Confirm with your password, a code or another passkey,
  then follow the browser. An account holds up to 20.
- **Sign in**: **Sign in with a passkey** on the login page. No username, password or code.
- **Confirm an action**: wherever McHarbor asks for your password again, **Use a passkey instead** works too.
- **Lost device**: remove the passkey in your profile. An administrator with `users.manage` does it on the user's
  **Account** tab, or with `mcharbor user passkeys remove <user-id> <passkey-id>`. Sessions that are already open stay
  open; end them on the **Sessions** tab.

## What McHarbor checks

- The device must verify the user (fingerprint, face or PIN), at registration and every time after. A passkey sign-in is
  therefore two factors in one: it asks for no code, and it meets
  [the two-factor requirement](../mfa-enforcement/README.md) for that session. Signing in with the password still asks
  for the code.
- Disabled and locked accounts, service principals and address lockouts are refused as with a password. Every refused
  passkey answers the same, and the audit log has the reason.
- A forced password change stays pending and is asked at the next password sign-in.
- A security key whose signature counter runs backwards is refused, because it may have been copied. Remove it and add a
  new one.
- McHarbor stores public keys only. Passkey sign-in keeps working while the [vault is sealed](../../../settings/system/vault-seal/README.md).

| Route | Permission |
|---|---|
| `GET /api/auth/passkey/status`, `POST /api/auth/passkey/begin`, `/finish` | None: before sign-in |
| `GET /api/passkeys`, `POST /api/passkeys/register/*`, `/step-up/*`, `PATCH` and `DELETE /api/passkeys/{passkeyId}` | Your own account, from a signed-in browser; adding and removing also need a step-up |
| `GET /api/passkeys/settings` / `PUT` | `settings.view` / `settings.manage` |
| `GET /api/users/{id}/passkeys` / `DELETE .../{passkeyId}` | `users.view` / `users.manage` |

Audited as `passkey.added`, `passkey.removed` and `passkey.settings_changed`; a sign-in is `login` with
`method: passkey`.
