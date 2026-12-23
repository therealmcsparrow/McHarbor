# Sign-in history

Every sign-in to an account and every failed attempt, with the address and browser it came
from. A user reads their own under **Profile → Security → Recent sign-ins**; an administrator
reads anyone's under **Security → Users → (user) → Sessions → Recent sign-ins**.

## What a row shows

| Column | Source |
|---|---|
| Time | When the attempt was made, in the viewer's date and time format |
| IP address | The client address after the trusted-proxy rules (`MCHARBOR_TRUSTED_PROXY_CIDRS`), the same address per-address lockout counts. "Unknown IP" when none could be resolved |
| Browser | The browser family read from the User-Agent header: Chrome, Edge, Firefox, Safari, Opera, curl, McHarbor CLI, or Other. Hover it for the full User-Agent. "Unknown client" when the header was empty |
| Result | **Signed in**, or **Failed** with the reason |

Failure reasons: "Wrong username or password", "Account disabled", "Account locked",
"Address locked after too many attempts", "Service accounts cannot sign in", "No linked
account", "Directory unavailable", and "Refused" for anything else. A failed attempt for a
username that does not exist is recorded but belongs to no account, so it appears in no
user's history.

A password sign-in, a directory (LDAP) sign-in, an OIDC or SAML single sign-on and a sign-in
that finishes with a second factor are each recorded once, when the session is issued. A
password that checked out but whose second factor was never entered is not a sign-in and is
not listed. A session an identity plugin mints itself is recorded too, but the host is not
handed that request, so its row shows "Unknown IP" and "Unknown client" and it never raises a
new-location notice.

The list is newest first, 25 rows a page.

## Sessions show where they came from

The session list above it (**Active sessions**) now shows each session's IP address and
browser, taken at sign-in. Sessions created before this release show "Unknown IP" and
"Unknown client".

## New-location notice

When a sign-in succeeds from an IP address **and** browser family that the account has not
signed in from in the last 90 days, the user gets an in-app notification, visible only to
them: "New sign-in from 198.51.100.20, Firefox". Nothing is sent:

- on an account's very first sign-in. Whether an account has signed in before is kept apart
  from the history, so pruning old rows never makes the next sign-in look like the first;
  accounts that signed in before the upgrade count as having signed in;
- when the address matches an earlier successful sign-in in the window and the browser family
  is the same (a browser update does not count as new);
- for failed attempts, which never make an address count as known.

The notice uses the notification item `access.credentials`, so an administrator can turn it
off for everyone under **Settings → General → Notifications → In-app notification items**, and a
user can hide it where the policy allows. It needs `in_app_notifications.view`, which every seeded role holds.

## Retention

**Security → Authentication → Sign-in history → Keep sign-in history (days)** sets
`security.signin_history_days`: between 7 and 365 days, 90 when unset. The elected node deletes
older attempts in batches of 500 within minutes of gaining that role, then once a day. A value outside the bounds is refused with
"Sign-in history must be kept between 7 and 365 days"; a stored value outside them is clamped.

## Permissions

| Who | Route | Key |
|---|---|---|
| Any signed-in user, own history | `GET /api/auth/sign-ins` | none (self-service) |
| Administrator, one user's history | `GET /api/users/{id}/sign-ins` | `sessions.view` (sign-in addresses are session data; `users.view` alone is refused) |
| Change the retention | `PUT /api/settings/security.signin_history_days` | `settings.manage` |

Both lists take `?page=` and `?per_page=` (default 25, maximum 1000).

## CLI

`mcharbor user sign-ins <user-id> [--limit N]` prints the newest N (default 25, at most
1000) with time, IP, browser, whether it succeeded and the reason. Needs `sessions.view`.

## What goes wrong

| Symptom | Why |
|---|---|
| Every row shows the proxy's address | The reverse proxy is not listed in `MCHARBOR_TRUSTED_PROXY_CIDRS`, so its forwarding headers are ignored |
| No new-location notice arrived | It was the account's first sign-in, the address and browser were seen within 90 days, the session was minted by an identity plugin, or the `access.credentials` notification item is turned off |
| "Recent sign-ins" says you lack permission | The administrator view needs `sessions.view`; `users.view` is not enough |
| History is shorter than expected | The retention setting deleted older rows; the daily prune runs on the elected node |
| "Failed to list the sign-in history" | The database read failed; the server log has the cause under the same request ID |
