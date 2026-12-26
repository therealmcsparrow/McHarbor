# Status pages

A status page shows chosen stacks, containers and plugin services (virtual machines, LXC containers, pods and
the like), and their uptime over the last 30 days, to anyone who has the link. Visitors need no account. Find it under Incidents and runbooks in the sidebar,
**Status pages**.

## What a visitor sees

The page lives at `/status/<address>`. It shows the page title and description, one headline state, one
row per service with a 30-day uptime strip, and, when **Show incidents** is on, the recent disruptions
of those services.

Everything shown comes from what you typed: the title, the description and the **Name shown publicly**
of each service. Hosts, environments, container ids, container names, stack names, image names and
addresses are never in the response. A disruption is listed as "Disruption affecting <your name>"
with its start and, when resolved, its end. Incident text, logs and evidence are never included.

Selecting a service opens its 30 days: each day can be selected, and the days with a disruption are listed
with how long the service was down or degraded.

With **Show SLA targets** on, a service that has an [SLA target](../observability/availability/README.md)
shows a bar instead of the strip: how much of the disruption the target allows in 30 days is left, or how far
the service is over its limit. A switch chooses between uptime and availability when both are used. The switch
is off for a new page, because a target is an internal promise until you publish it. A stack has no target.

A page that has no data yet reports **No data**, never operational.

## The public route

`GET /api/public/status/{address}` returns the same body as JSON. It needs no session, allows 60
requests a minute per client (429 beyond that). The response carries `Cache-Control: no-store` and
`X-Robots-Tag: noindex`, so neither a browser nor a search engine keeps it. McHarbor itself reuses a
rendered page for up to 30 seconds, and renders it once however many visitors arrive together; creating,
editing, publishing or deleting a page empties that cache at once, so a withdrawal never waits for it.
An address that does not exist, one that is malformed and a page that is not published all return
the same 404 (also `no-store`), so a draft cannot be discovered by guessing. A server failure is a bare
500 with no cause.

The limiter keys on the client address McHarbor resolves for the request (the same resolver the
sign-in throttle uses, so trusted-proxy settings apply), or on the socket peer when none is resolved.
An IPv6 client is counted by its /64 prefix, because one subscriber usually controls the whole prefix and
could otherwise open a new bucket on every request. An IPv4 client is counted by its address.

## Managing pages

| Field | Meaning |
|---|---|
| Address | 1 to 63 lowercase letters, digits or hyphens, not starting with a hyphen. Unique. |
| Page title | At most 120 characters. |
| Description | At most 500 characters. |
| Show incidents | Lists recent disruptions of the page's services, by your service name and time only. |
| Show SLA targets | Shows each service's target and what is left of it. Off by default. |
| Publish immediately | A page is reachable only while published. Unpublishing takes effect at once. |
| Services | Up to 50. Each has an environment, a kind (stack, container, or a plugin's kind), the service itself, and the name shown publicly. |

Each service row reads left to right in the order the choices depend on each other. Pick the **Environment**, then the
**Kind**, then the **Service** from a dropdown of what that environment has for that kind; the **Name shown
publicly** is filled in from the service's name while it is empty. Changing the environment or the kind clears the
service, because a name only means something in the one it was picked for. **Enter manually** at the end of the
service dropdown lets you type a name or id that is not listed yet, and **Choose from list** returns to the dropdown.
Nothing sits under the fields, so a row lines up whatever the choices are.

A stack matches the containers of that compose project. Uptime comes from the container health
history McHarbor already records (daily rollups plus the recent samples) and needs the environment's
container metrics collection to be on. Where the samples of a container are missing, its availability history
fills the gap. A name that matches nothing shows **No data**; the
**Public preview** of a page, `GET /api/status-pages/{id}/preview`, shows what visitors would see.

## Plugin services

An installed plugin can put its own workloads on a page by declaring an `availability-source` capability (see
[capabilities](../development/contracts/capabilities.md)): each declared subject type becomes a **Kind** in the
editor, labelled in the plugin's own language files, and the **Service** dropdown lists the subjects that plugin
reports in the chosen environment. Nothing in McHarbor names a plugin or a kind; whichever plugins are loaded decide
what is offered.

The Kubernetes plugin offers three kinds: **Kubernetes pods**, **Kubernetes deployments** and **Kubernetes statefulsets**
(permission `kubernetes.view`). A deployment or statefulset is up when every desired replica is ready, degraded when
some are, and down when none are; one scaled to zero is not listed. Only the elected node reads the cluster, a page at
a time, and a kind the cluster refuses to list reads unknown without affecting the others.

The state and the 30-day strip of a plugin service come from the availability history the plugin reports
([Availability](../observability/availability/README.md) holds the same spans), so a plugin service has exactly
the history that plugin recorded: a day with no recorded time reads **No data**, and a degraded stretch shows as
degraded. The public page shows only the name you typed and the state. No service id, environment or plugin name
reaches it.

- Listing a kind's services and saving an item of that kind need `status_pages.manage` and the read permission the
  plugin declared for that kind, held on that environment. A kind whose permission you lack is not offered.
- Without the availability module's history reader, plugin kinds are not offered and a plugin item reads **No data**.
- When a plugin is uninstalled its items stay on the page, read **No data**, and the editor shows the kind as
  `<kind> (provider not installed)`. They survive an edit unchanged; a new item of that kind is refused. An editor
  needs `availability.view` on the environment to see such an item.
- Incidents are matched by what the item is. A stack or container matches the host incidents that name it. A plugin service matches the incidents its plugin raised against that service (same kind, environment and service), and no other: a virtual machine and a container that share a name never answer for each other.

## Who can see and change which services

A service lives in an environment, and an editor only handles services in environments they may view:
`containers.view` on that environment for a container, `stacks.view` for a stack.

- The page list, a page's detail and the **Public preview** show an editor only the services they may view. The
  preview is therefore the page as that editor would see it, which can differ from what visitors get: the public
  page always shows every service.
- When some services are in environments the editor cannot view, the page says `<n> more on this page are in
  environments you cannot view. They stay as they are when you save.` (`hiddenItems` in the API). An update keeps
  those services exactly as stored, after the visible ones, so saving never deletes what the editor cannot see.
  The 50-service limit counts the hidden ones too.
- Adding or editing a service in an environment the editor cannot view is refused with 403
  `err.status_page.environment_forbidden` (`You do not have access to view one of the environments used by these
  services`). The check runs before existence, so an unknown environment and a foreign one cannot be told apart by
  probing; a truly unknown environment is a 400 `err.status_page.unknown_environment`.

## Publishing and the audit log

Publishing and unpublishing are audited at warning severity (`status_page.publish`, `status_page.unpublish`). So is
every change of the published flag made any other way: a page created already published, or an edit that flips
**Publish immediately**, writes a publish or unpublish entry beside `status_page.create` or `status_page.update`.
Deleting a page is `status_page.delete` at warning severity.

## Custom domain

**Domain** on a page's row serves it on your own hostname, for example `status.example.com`. The
hostname is published by whichever installed plugin declares the `hostname-provider` capability
(the Ingress and TLS plugin does, on the environment McHarbor itself runs on); with no such plugin
the field is disabled and says so. Point the hostname at this server in DNS first. The dialog shows
the provisioning state (**Provisioning**, **Active**, **Failed**, with the provider's message
behind the error icon), refreshed from the provider while it is open.

**Check DNS** resolves the typed hostname on the server (a DNS lookup only, five-second limit; nothing connects
to the hostname) and shows what it points at. A hostname that does not resolve, or resolves only to private
addresses, gets a warning; a public answer lists the addresses and says when one is an address of this server.
The check never blocks **Save**: it cannot know the public address of the host running your ingress, so it
warns and the decision stays with you.

On that hostname McHarbor answers only for the page: `/` redirects to `/status/<address>`, and the
page, its data route (`/api/public/status/<address>`) and static files are served. Every other path,
including the rest of the API, answers the same 404 an unknown page gives. A page that is not
published answers 404 on all paths, so unpublishing takes effect on the hostname at once. The
match uses the `Host` header only; `X-Forwarded-Host` is ignored.

A hostname is a full lower-case domain name (no IP address, port or wildcard) and belongs to one
page. Changing it releases the old one first; removing it, or deleting the page, releases it with
the provider. Setting and removing are routes `PUT` and `DELETE /api/status-pages/{id}/hostname`
(`status_pages.manage`, audited as `status_page.hostname_set` and `status_page.hostname_clear` at
warning severity); `GET /api/status-pages/{id}/hostname` re-reads the state and
`GET /api/status-pages/hostname-support` says whether a provider is installed (`status_pages.view`).
The provider's own permission (for ingress, `ingress.manage`) must also be held on that environment.
`GET /api/status-pages/hostname-check?hostname=` is the DNS check (`status_pages.manage`); it answers
`status` (`resolved`, `unresolved`, `private` or `unknown`), `addresses` and `pointsHere`, and a malformed
name is 400 `err.status_page.invalid_hostname`.

McHarbor keeps the hostname-to-page table for up to 15 seconds between requests, and a rendered page for
up to 30. The node that handles a change (a hostname set or cleared, a page published, withdrawn, edited or
deleted) drops both at once and tells every other node of an active/active cluster over the signed
node-to-node link (`POST /api/internal/node/cluster-event`), so they drop theirs too, typically within a
second. A node that cannot be reached at that moment misses the message and picks the change up when its
own 15 seconds run out; the sending node logs the failed delivery.

## Permissions

| Key | Allows |
|---|---|
| `status_pages.view` | List pages and preview them |
| `status_pages.manage` | Create, edit, publish, unpublish and delete pages, and set or remove a custom domain |

Both are global. On top of them, an editor needs `containers.view` or `stacks.view` on an environment to put one of
its services on a page, and that environment's view of the service decides what they see (see above).

## Routes

| Route | Key |
|---|---|
| `GET /api/status-pages` | `status_pages.view` |
| `POST /api/status-pages` | `status_pages.manage` |
| `GET`, `PUT`, `DELETE /api/status-pages/{id}` | `status_pages.view`, `.manage`, `.manage` |
| `GET /api/status-pages/{id}/preview` | `status_pages.view` |
| `POST /api/status-pages/{id}/publish` | `status_pages.manage` (body `published`) |
| `GET /api/status-pages/sources?env=` | `status_pages.manage`; lists the plugin kinds the caller may read in that environment |
| `GET /api/status-pages/sources/{kind}/subjects?env=` | `status_pages.manage` and the kind's own read key in that environment |
| `GET /api/status-pages/hostname-support` | `status_pages.view` |
| `GET /api/status-pages/hostname-check` | `status_pages.manage` |
| `GET`, `PUT`, `DELETE /api/status-pages/{id}/hostname` | `status_pages.view`, `.manage`, `.manage` |
| `GET /api/public/status/{slug}` | none; rate limited |

## Errors

| Status | Code | Message |
|---|---|---|
| 404 | `err.status_page.not_found` | That status page was not found |
| 409 | `err.status_page.slug_taken` | A status page with that address already exists |
| 400 | `err.status_page.invalid_slug` | The address must be 1 to 63 lowercase letters, digits or hyphens, and cannot start with a hyphen |
| 400 | `err.status_page.invalid_title`, `.invalid_description` | The page needs a title of at most 120 characters; the description is at most 500 characters |
| 400 | `err.status_page.too_many_items` | A status page can show between 0 and 50 services |
| 400 | `err.status_page.invalid_item` | Every service needs a display name of at most 80 characters, a kind of stack, container or a loaded plugin's kind, an environment and a name |
| 403 | `err.status_page.environment_forbidden` | See above |
| 400 | `err.status_page.invalid_hostname` | Enter a full domain name such as status.example.com |
| 409 | `err.status_page.hostname_taken` | Another status page already uses that hostname |
| 409 | `err.status_page.hostname_unavailable` | No installed plugin can publish a hostname |
| 400 | `err.status_page.hostname_failed` | The hostname could not be set up; the provider's reason is in `detail` |
| 500 | `err.status_page.save_failed`, `.load_failed`, `.delete_failed` | The cause is in `detail` |

## CLI

`mcharbor status-page list`, `publish <address-or-id>`, `unpublish <address-or-id>`, `domain set <address-or-id> <hostname>` and `domain clear <address-or-id>`. See the
[CLI reference](../cli/README.md).

## Reports

The Availability & Service Levels report carries a **Status page uptime** section: each component's state and uptime over
its page's own window. See [Reporting: integration sources](../reporting/integrations/README.md). A report of uptime per
page of its own is not built.
