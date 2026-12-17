# Images and registries

15 endpoints: 9 for images on a Docker host, 6 for the registry credentials used to reach
private ones.

| Key | Covers |
|---|---|
| `images.view` | List, inspect, history |
| `images.manage` | Pull, import, export, tag, prune, and `?reveal=true` on inspect and history |
| `images.delete` | Remove |
| `registry.view` | List and read registry rows |
| `registry.manage` | Add, edit, delete, test a registry |

## Things worth knowing first

**Pull is synchronous.** `POST /api/images` blocks for the duration of the pull and answers
once. There is no image-pull stream; the streaming install flows live in the app store.

**Import and export move tar archives.** `POST /api/images/import` takes a multipart `file`;
`GET /api/images/{id}/export` streams a tar back as a download. Neither is bound by the 8 MiB
JSON body limit.

**Inspect and history mask credentials.** `Config.Env` values and the values in `ENV` and
build-argument history lines whose name or value looks like a credential come back as
`••••••••`. `?reveal=true` returns them to a caller holding `images.manage` (otherwise `403`)
and writes a `reveal_env` audit entry at warning severity. Export is not masked, so it needs
`images.manage` too.

**An image id may be a digest, a short id, or a `repo:tag`** wherever the Docker daemon
accepts all three.

**A registry's password is never returned.** `GET /api/registries/{id}` omits it by design.
Sending `password` on an update replaces it; omitting the field leaves it alone.

## Endpoints

| Method | Path | Permission | What it does | Parameters |
|---|---|---|---|---|
| `GET` | `/api/images` | `images.view` | Returns all images | `?all=` |
| `POST` | `/api/images` | `images.manage` | Pulls an image from a registry | — |
| `POST` | `/api/images/import` | `images.manage` | Loads an image from an uploaded tar archive | multipart: `file` |
| `POST` | `/api/images/prune` | `images.manage` | Removes unused images the optional body allows; with `dryRun` lists them and removes nothing | — |
| `GET` | `/api/images/cleanup-schedule` | `images.view` | Returns the environment's cleanup schedule, or `null` | `?env=` |
| `PUT` | `/api/images/cleanup-schedule` | `images.manage` | Creates or replaces the environment's cleanup schedule | `?env=` |
| `DELETE` | `/api/images/cleanup-schedule` | `images.manage` | Deletes the environment's cleanup schedule | `?env=` |
| `DELETE` | `/api/images/{id}` | `images.delete` | Removes an image | `?force=`, `?noprune=` |
| `GET` | `/api/images/{id}` | `images.view` | Returns detailed image information, credential-looking env values masked | `?reveal=` (`images.manage`) |
| `GET` | `/api/images/{id}/export` | `images.manage` | Streams an image as a tar archive download | — |
| `GET` | `/api/images/{id}/history` | `images.view` | Returns the history of an image, credential-looking ENV and build-argument values masked | `?reveal=` (`images.manage`) |
| `POST` | `/api/images/{id}/tag` | `images.manage` | Tags an image with a new repository and tag | — |
| `GET` | `/api/registries` | `registry.view` | Returns a paginated list of registries | — |
| `POST` | `/api/registries` | `registry.manage` | Adds a new registry | — |
| `DELETE` | `/api/registries/{id}` | `registry.manage` | Removes a registry | `{id}` |
| `GET` | `/api/registries/{id}` | `registry.view` | Returns a single registry (password omitted) | `{id}` |
| `PUT` | `/api/registries/{id}` | `registry.manage` | Updates an existing registry | `{id}` |
| `POST` | `/api/registries/{id}/test` | `registry.manage` | Tests the registry connection | `{id}` |


## Request bodies

**`POST` `/api/images`**: `image`, `tag`?

**`POST` `/api/images/{id}/tag`**: `repo`, `tag`

**`POST` `/api/images/prune`**: `olderThanDays`?, `keepLabels`?, `danglingOnly`?, `dryRun`?. An empty body keeps the original behaviour: every image no container uses. `olderThanDays` is 0 to 3650 (0 means any age); `keepLabels` holds `key` or `key=value` rules, at most 50. The answer carries `candidates` (`id`, `name`, `size`, `ageDays`, `reason` of `unused`, `older_than` or `dangling`), `SpaceReclaimed`, `ImagesDeleted` and `errors`, the daemon's message for each image it refused. An invalid option answers `400` with `err.image.prune_options_invalid`.

**`PUT` `/api/images/cleanup-schedule`**: `enabled`, `cron`, `olderThanDays`? (0 saves 14), `keepLabels`?, `danglingOnly`?. The cron is five fields in the server's time zone; an invalid one answers `400` with `err.image.cleanup_cron_invalid`, an unknown environment (including a Kubernetes cluster id) `400` with `err.image.cleanup_env_required`, and a schedule that runs more often than every 15 minutes `400` with `err.image.cleanup_interval_too_short`. A run held back by environment maintenance is stored as `lastResult.skipped = "maintenance"`. The schedule carries `nextRunAt`, `lastRunAt` and `lastResult` (`removed`, `bytesFreed`, `errors`, `error`). Each scheduled run is audited as `images.prune_scheduled` by the system actor.

**`POST` `/api/registries`**: `name`, `url`, `username`, `password`

**`PUT` `/api/registries/{id}`**: `name`?, `url`?, `username`?, `password`?, `isDefault`?

## Related

- [Containers](./containers.md): what runs the images
- [Scans](./security.md): vulnerability scanning of an image
- [Images screen](../../screens/images/README.md)
