# Leak scan

`/security/leaks` · `/security/leaks/settings`

The leak scan tells you when a vault secret's value shows up where it should not: pasted
literally into a stack variable or compose file, set in a container's environment, printed in a
container or build log, or (opt-in) in the stored logs a log-store plugin keeps. It finds this
without keeping a copy of any value: no plaintext and no surrounding text is ever stored, logged,
audited or returned.

## How a value is found

- **Fingerprints at write.** When a secret is created, rotated or rolled back (or a system
  credential is rewritten), McHarbor stores a fingerprint of each retained version in seven
  encodings: as is, base64 (padded or not), URL-safe base64, URL-encoded, JSON-escaped, and lower-
  and upper-case hex. A fingerprint is the value's length, a 20-bit anchor of its first 8 bytes and
  a keyed digest of the whole value, both keyed with the vault's HMAC key and domain-separated
  (`leak/anchor/v1`, `leak/full/v1`). Without the key a fingerprint is useless.
- **External copies.** A copy-mode external source's value is fingerprinted when it is copied or
  synced, and its prints are dropped when the source changes. A finding on it is named by its
  reference (`ext://...`) and shown to readers with `secrets.view` at the source's environment.
- **Backfill.** Versions written before the upgrade are fingerprinted at the start of the next
  run, on the elected node: each value is opened once. A value that does not open is listed under
  *Not scanned yet* (it is not weak) and tried again on the next run.
- **Matching.** A rolling hash over every 8-byte window of the text is looked up in the anchor
  set; only on an anchor hit is the keyed digest of the candidate span computed. A finding is an
  exact match of the whole value.
- **Not detected:** a partial, truncated or masked value, a value split across lines, a value
  inside a larger base64 blob that does not align (for example `user:pass` in a Basic header),
  and a value under 8 bytes.
- **Weak values** (under 8 bytes, or under 12 and one character class, such as `changeme`) are
  not fingerprinted; they are listed under *Not scanned: weak values* on the settings page.
- **External references of a cache or live source** keep no copy, so they cannot be
  fingerprinted; they are listed under *Not scannable: external references*.

## Findings

| Column | Meaning |
|---|---|
| Secret | The secret's name, the version that matched and the encoding |
| Class | **Leak**: the value is where McHarbor did not put it. **Delivered**: a container's environment holds it because a recorded reference of that container or its stack delivers it, under any variable name (`POSTGRES_PASSWORD: ${DB_PASSWORD}` counts); consider file mode. Delivered findings are shown here only: they never alert or notify. **Old value**: an earlier version, which may still be valid somewhere |
| Where | The source, the stack, container or build, the variable or file, and for a log the line and its time |
| First seen / Last seen | When the scan first and last saw it |
| Status | **Open**, **Acknowledged** (with the reason, shown on hover) or **Resolved** |

- A finding in a stack variable, compose file or container environment resolves on its own when a
  later full run no longer sees it, in an environment that source still reads (switching a source
  off for an environment leaves its findings as they were).
- A finding in a log stays open until it is acknowledged, because a log is history.
- A reader sees a finding only with `leakscan.view` in its environment **and** view on the secret
  it names, folder grants included. Anything else is left out of the list, not masked.

## Actions

| Action | What it does | Needs |
|---|---|---|
| Run now | Queues a scan; the elected node starts it at once (within seconds when you are on another node). It never overlaps a running scan: a second request waits behind it | `leakscan.manage` |
| Rotate | Opens the vault with this secret's rotation dialog open (`/security?tab=secrets&rotate=<id>`), which shows what the new value reaches | `secrets.manage` |
| Open in the log viewer | For a container log finding: the Logs page for that container, on the two minutes around the hit with that line marked | `containers.view` |
| Replace with reference | For a leak in a stack variable (not an old value): rewrites it to `${secret:NAME}` through the stack's own save, which checks you may use the secret. Redeploy the stack to apply it | `stacks.manage` on the stack, and `secrets.use` |
| Acknowledge | Marks the finding acknowledged with a reason of at least 10 characters, audited at warning as `leakscan.finding_acknowledged` | `leakscan.manage` |

The vault's secret detail has a **Leaks** tab with the same findings for that one secret.

## Sources and schedule

| Source | Default | Bound per run |
|---|---|---|
| Stack variable, compose file (and the stack's `.env`) | on | every stack; 16 MiB per file |
| Container environment | on | inspect only, 8 containers at a time, works over an agent |
| Container log | on for local and direct environments; **off over a remote agent until switched on for that environment** | 2 MiB per container since the last read; a log longer than that is read on in the next run from the last line read |
| Build log | on | each finished build once, 16 MiB per log |
| Stored logs | **off** (opt-in); only when a plugin provides a log store | per environment, the window since the last window read in full (a failed or budget-stopped window is read again); 100,000 lines per environment per run, and a window holding more is finished over the next runs; the query carries a time window only, never a value |

- The schedule is a cron expression (default every 6 hours, `0 */6 * * *`) set with the readable
  builder; the next run time is shown beside it. Scans, scheduled or Run now, and the backfill run
  only on the elected node; a database claim keeps two from running at once.
- Each run reads at most 64 MiB in total. A run that reaches it is marked **Partial** and names
  the sources it did not finish; a source that fails is named and the run goes on with the next.

## Alerts and notices

- Alert condition **Secret leak found** (`secret_leak_found`, platform source) fires one subject
  per open leak or old-value finding (never a delivered one). Findings of secrets in folders that
  carry grants are folded into one subject that carries a count and no name.
- After a run that opened leak or old-value findings, an in-app notice *Secret leak found* (item
  `secrets.leak_found`) says how many, never which: at warning for a new leak, at info when only
  old values were found. Delivered findings never notify.

## Permissions

| Key | Scope | What it unlocks |
|---|---|---|
| `leakscan.view` | environment | Findings, runs, settings and the weak-value list. Given to the Operator and Platform admin presets |
| `leakscan.manage` | global | Run now, sources, schedule, acknowledge |

## API

| Route | Key |
|---|---|
| `GET /api/leakscan/findings?env=&status=&secretId=` (paginated) | `leakscan.view` |
| `GET /api/leakscan/runs?limit=` | `leakscan.view` |
| `GET /api/leakscan/settings` | `leakscan.view` |
| `GET /api/leakscan/coverage` | `leakscan.view` |
| `POST /api/leakscan/run` | `leakscan.manage` (audited `leakscan.run_started`) |
| `PUT /api/leakscan/sources` | `leakscan.manage` |
| `PUT /api/leakscan/schedule` | `leakscan.manage` |
| `POST /api/leakscan/findings/{id}/acknowledge` | `leakscan.manage` (audited at warning) |

## From a terminal

`mcharbor leakscan run`, `mcharbor leakscan runs`, `mcharbor leakscan findings [--status open]
[--secret <id>] [--env <id>]`, `mcharbor leakscan ack <finding-id> --reason "..."`.

## Reports

The **Secrets Hygiene** report has a *Leaks* section with the open findings, and the ad-hoc report
studio offers the `leak_findings` source (names only).

## Troubleshooting

| Symptom | Cause | Fix |
|---|---|---|
| A known leak is not found | The value is weak, split across lines, partial, or inside a larger base64 blob | Rotate to a generated value; check the weak list |
| No container log findings for an agent environment | Container logs over an agent are opt-in | Switch the environment on under *Container logs over agents* |
| A run shows *Partial* | It reached the 64 MiB budget | Lower a source's limit or switch off a noisy source; the cursors carry on next run |
| Stored logs are never scanned | Off by default, or no log-store plugin is loaded | Switch the source on; install a log-store plugin |
