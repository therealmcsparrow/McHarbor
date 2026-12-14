# Licence

**Settings → System → Licence** · `?tab=license`

Your McHarbor licence, what it covers, and how much of it is in use.

## Permissions

| Key | What it unlocks |
|---|---|
| `license.view` | Read the licence state |
| `license.manage` | Change the key |

A section you lack the key for renders **disabled with a tooltip naming it**, rather than
opening onto an empty panel.

## What it governs

- The licence key, its tier, its state and its expiry.
- Seats in use, and whether this install currently holds one.

## Nothing is ever switched off

The most important property of McHarbor licensing is stated on every state the screen can
show:

| State | What the banner says |
|---|---|
| **Over licence** | "5 of 3 licensed servers in use." and "**Nothing has been limited — every environment keeps running.**" |
| **Expired** | "**Nothing has been disabled — please renew.**" |
| **Not licensed** | "Nothing has been limited — request a license when it suits you." |
| **Suspended** | "This license is suspended. **Nothing has been disabled.**" |
| **Revoked** | "Nothing has been disabled." A new key is needed |
| **Awaiting approval** | "The key is valid; its term starts once approval comes through." |
| **Not started** | "It becomes active on its start date." |
| **Offline** | "McHarbor has not reached the license server for 9 days. **Licensing is unaffected.**" |

There is no kill switch. An expired, over-used or unreachable licence changes what the
banner says and nothing about what runs.

Dismissing a banner is **per user**: it is recorded against the person who dismissed it, is
audited, and does not clear the banner for anyone else. A banner is shown again to a user only
when a notice is due for them. An API key needs `account.self.manage` to dismiss one.

## Seats

A seat is an **active environment**, however McHarbor reaches it: through an agent, or directly
over a socket, TCP, TLS, SSH or Podman. **Seats in use** is the number of active environments;
a deactivated environment costs nothing. The agent behind an environment is not counted again,
and McHarbor itself is not a seat beyond the environments it manages.

Agents do not claim seats. An agent started with `MCHARBOR_LICENSE_KEY` set logs that the key is
ignored and reports nothing to the licence server. No path in the agent binary is gated on a
licence.

## What an install without a licence key sends

An install that has no licence key still tells the licence server that it exists, so we can
count installs. It is on by default and you can turn it off.

**What is sent.** Four fields, nothing else:

| Field | Example |
|---|---|
| `install_id` | A random UUID generated once on this install. It is not derived from the hardware, the hostname or the licence instance id |
| `instance_type` | `server` |
| `version` | The McHarbor version, for example `2026.12.02` |
| `build` | The build stamp of this release, for example `202612101013`. It tells two builds of one version apart. Left out when unknown |

The daily licence check and an activation, which an install with a key sends, also carry the build beside the version.

**When.** About once a day, spread over a few hours so installs do not all arrive together. Only
while no licence key is configured. Once you activate a key, the daily licence check covers it
and the ping stops. An agent never sends it: an agent is always attached to a McHarbor server,
and that server is what is counted.

**What the licence server keeps.** The install id, the type, the version, the build, and the date it was
first and last seen. They are deleted after 12 months.

**What it never keeps.** Your IP address and your hostname. Neither is stored.

A failed ping (server unreachable, rate limited) is retried a few hours later. It is never shown
to an operator and never delays startup.

**Turning it off.** Either of these sends nothing at all:

- Set the environment variable `MCHARBOR_INSTALL_PING=false` on the McHarbor server.
- Set the setting `license.install_ping` to `false`.

It also sends nothing when no licence server is configured.

## In this folder

| Page | What it covers |
|---|---|
| [Reference](./reference.md) | Every setting, its default, and what changing it costs |

## Related

- [About](../about/README.md): version and dependencies
- [Environments](../../../screens/environments/README.md): each active environment is a seat
