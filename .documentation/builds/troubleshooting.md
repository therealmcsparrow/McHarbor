# Image builds: troubleshooting

Messages are the server's own; the status error icon in **Build history** shows a failed
run's message in full. See the [builds page](./README.md) for the fields.

## Refused when saving

| Message | Cause and fix |
|---|---|
| *The repository must be an https:// or http:// Git URL without credentials in it* | `ssh`, `file` or a URL with `user:pass@`. Use https and a `${secret:NAME}` token. |
| *The Git ref must be a branch, tag or full commit SHA without spaces* | Fix the ref; `..` is refused. |
| *The context and Dockerfile paths must be relative paths inside the repository* | Remove the leading `/` or `..`. |
| *A tag template is invalid: use letters, digits, '.', '_', '-' and {{commit}}, {{short_commit}}, {{date}} or {{ref}}* | Also raised for no tags, more than 10, or a template that renders to an invalid tag. |
| *The destination repository is not a valid image repository name* | Lower case `host/path`, no tag, digest or spaces. |
| *Give at most 8 target platforms, each in the form os/arch or os/arch/variant* | Fix the list. Two or more also need *Push to the registry* on (`err.build.multi_platform_needs_push`) and a builder that runs buildx (`err.build.multi_platform_unsupported`, `err.build.multi_platform_connection`); see [Multi-platform builds](./README.md#multi-platform-builds). |
| *A build argument name must be letters, digits and underscores* | Also raised for a credential-named argument with a literal value; use `${secret:NAME}`. |
| *The Git token must be a ${secret:NAME} reference to the secrets vault* | Paste a reference, not the token. |
| *The schedule is not a valid five-field cron expression* | Also raised when **Run on a schedule** is on with no schedule. |
| *The builder must be dockerfile, railpack or nixpacks, and a buildpack takes no build target* | Pick one of the three, and clear **Build stage** when building with Railpack or Nixpacks. |
| *A Railpack build must push to the registry* | Turn on **Push to the registry**: Railpack builds with docker buildx, which cannot keep the image on the builder. |
| *Railpack downloads its tooling while planning, so it needs outbound network access* | Turn on **Allow network during planning**; use a dedicated builder environment. |
| *Railpack builds on an agent builder need a newer agent* | The builder is an agent older than the release that accepts the Railpack frontend in the `BUILDKIT_SYNTAX` build argument (agent 2026.12.03 build 202612200130). Update the agent, or use a local-socket builder. |
| *Railpack builds with docker buildx, which this builder does not have* | The builder is an agent without the buildx plugin or older than the buildx release: update it and install the plugin, or use a local-socket builder. |
| *… is reserved, because a buildx build passes argument values through the docker process environment* | Rename the build argument; Railpack and multi-platform builds refuse names such as `PATH`, `DOCKER_HOST` or `LD_PRELOAD`. |
| *Railpack builds one platform at a time* | Keep at most one target platform, or build with Nixpacks or a Dockerfile for several. |
| *That environment is not flagged as a builder* | Flag it under **Builders** first. |
| *A build definition with that name already exists* | Names are unique (409). |
| 403 naming `secrets.reveal` | The definition references a secret and you lack that key on the builder. |

## Starting a run

| Message | Cause and fix |
|---|---|
| *A build of this definition is already running* (409) | One run per definition at a time; wait or cancel. |
| *That build is not running* (409) | You cancelled a run that already finished. |
| *Builds do not run in demo mode* (409) | Demo mode never reaches a real registry. |

## Failed runs

| Message | Cause and fix |
|---|---|
| `a build reads only secrets scoped to its builder environment` | The secret exists only globally or in another environment. Create it in the builder environment. |
| *the repository host resolves to an address Git fetches may not reach* | Loopback or link-local host. Add it to `MCHARBOR_GIT_EGRESS_ALLOW` on the McHarbor server if intended. |
| `ref X was not found in the repository` | Wrong ref, or a token without access. |
| *the repository exceeded the 512 MiB fetch limit* / *did not finish within 5m0s* | Fetch bounds; use a smaller repository. |
| context over the file or size limit | The context holds more than 50,000 files or 512 MiB; narrow the context path. |
| *the build did not finish within 1h0m0s* | The run limit. |
| *the build was interrupted: the server running it stopped* | The server restarted or lost the run; run it again. |
| *the buildpack could not plan the build: railpack exited with code 1: …* (or `nixpacks`) | The tool's own message follows: for Railpack its error log (no provider detected, no start command, an invalid `railpack.json`), for Nixpacks its output. Fix the repository or add a `railpack.json` / `nixpacks.toml`. |
| *railpack exited with code 75: … temporary failure fetching …* | Railpack could not download Mise from GitHub even after one retry: check the builder's outbound access (and that **Allow network during planning** is on). |
| *creating the mcharbor-builder builder: exit status 1* | The shared buildx builder would not start and could not be created. A stopped builder is started by the run itself; if this still appears, run `docker buildx inspect --bootstrap mcharbor-builder` on the builder host and read its error. |
| *helper image is not present and could not be pulled* | The builder cannot reach `ghcr.io` (Railpack) or `docker.io` (Nixpacks base image); load the image by hand with `docker load`. |
| An error line from the daemon | The Dockerfile build or the push failed; read the log. |

## Webhook

| Symptom | Cause and fix |
|---|---|
| Forge shows 401 *The webhook delivery was refused* | No secret set, wrong secret, wrong header, or unknown id. Generate a secret and paste it into the forge. |
| 200 with `started: false`, reason `ref ... is not ...` | The push was for another branch or tag. |
| 200 with `started: false`, reason `already running` | A build of this definition is active. |
