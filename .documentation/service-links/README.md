# Service links

A container can advertise the address of the web interface it serves with a label. McHarbor then shows an **Open**
button on the container and its stack, adds the link to the **Ctrl+K** palette, and lists it in the **My apps**
dashboard widget. There is no setting to turn on and no server route: the links are read from the container labels the
interface already has, in the browser (and by the CLI).

## Labels

| Label | Value | Result |
|---|---|---|
| `mcharbor.url` | One URL | One link, named after the URL's host |
| `mcharbor.urls` | URLs separated by commas or new lines; each may be `Name=URL` | One link per entry; an entry without a name is named after its host |
| `mcharbor.url.<name>` | One URL | One link named `<name>` |
| `homepage.href` (optional `homepage.name`) | One URL | One link, read-only compatibility with the Homepage dashboard; `homepage.name` is the link name |
| `x-arcane.urls` | Same format as `mcharbor.urls` | Read-only compatibility with Arcane |

```yaml
services:
  grafana:
    image: grafana/grafana
    labels:
      mcharbor.url: "http://{{host}}:3000"
      mcharbor.urls: "Admin=https://grafana.lan/admin, Public=https://grafana.example.com"
      mcharbor.url.metrics: "http://{{host}}:3000/metrics"
```

### What is accepted

- Only **`http` and `https`** links with a host and **no embedded credentials** (`user:pass@`). Anything else is not a link
  and is ignored without an error: `javascript:`, `data:`, a relative path, a URL with spaces or control characters.
- A URL is at most 2048 characters; a name at most 64 (control characters are removed).
- At most **20 links per container**; a URL already listed is not repeated. Order: `mcharbor.url`, then the list labels,
  then the named labels sorted by name, then `homepage.href`.
- `{{host}}` is replaced by the environment's **Public host** (Environments, edit) when one is set, otherwise by the host
  name McHarbor is opened on in the browser (`nas.lan` when you browse `https://nas.lan:8705`). The replacement must be a
  plain host name or an IP address, with an optional port; with no usable host, or with any other `{{...}}` token left, the
  link is **dropped** rather than shown broken. The CLI takes it from `--host`, else from the environment's Public host.
- A `Name=URL` entry is read as named only when the part before the first `=` has no `:`, `/`, `?` or `#`, so a URL with a
  query string such as `https://a.example/?x=1` is not mistaken for a name.
- The label values are public to everyone who can see the container, so never put a token in a URL.

## Where the links show

| Place | What you get |
|---|---|
| Container list and cards | An external-link icon beside the name. One link opens directly (*Open `<name>`*); several open a menu (*Open linked services (`<n>`)*) listing name and URL. Links open in a new tab |
| Stack list and cards | The same button, aggregating the links of every container in the Compose project |
| **Ctrl+K** | An **Apps (`<n>`)** group above the resources, across every environment you can see. It matches the link name, container name, URL and environment name; choosing one opens it |
| **My apps** dashboard widget | See below |

A container with no valid link shows nothing; there is no empty button.

### My apps widget

Category *Operations*, default size 6x3, minimum 3x2, added from the widget catalog (`widgets.manage`). It shows one tile per
link of the selected environment's containers: the container's icon, the link name, the container name, and a status dot.
The dot follows the container's state, and for a running container with a health check, the health (healthy, starting,
unhealthy). The badge reads *`<up>` of `<total>` healthy*, counting containers whose dot is green. **All containers** at
the foot opens `/containers`. With no linked container it shows *No linked apps* and the hint "Add a mcharbor.url label to a
container to see it here." While loading: *Loading apps...*; tiles open in a new tab.

## Permissions

None of its own. The labels come from the container list, so you see links for containers you can see (`containers.view`).
There is no audit entry: nothing is written.

## CLI

| Command | Permission | Purpose |
|---|---|---|
| `mcharbor links list [--host <name>]` | `containers.view` | One row per link: name, container, state, environment, URL, from the selected environment's containers. `--host` fills `{{host}}`, else the environment's Public host does (read with `environments.view`; a refusal is a warning); with neither a templated link is not listed. `-o json` for scripts |

The CLI reads labels with the same rules as the interface, in its own implementation, so the two can differ only if one
is changed without the other.

## What goes wrong

| Symptom | Cause |
|---|---|
| No Open button | No valid link: the scheme is not http or https, the value has a space, the host is missing, or the URL holds credentials |
| A link with `{{host}}` is missing | The token held something other than `host`, or the browser host is not a plain name or IP |
| The link points at the wrong name | `{{host}}` is the name you browse McHarbor on, which may differ from the name the service answers on; write the full URL instead |
| A link is missing from a container with many | More than 20 links, or a duplicate URL |
| *My apps* is empty on another environment | It follows the selected environment; Ctrl+K searches all |
