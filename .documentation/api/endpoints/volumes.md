# Volumes

13 endpoints. Volumes are addressed by **name**, not by id, because that is what Docker uses.

| Key | Covers |
|---|---|
| `volumes.view` | List and inspect |
| `volumes.manage` | Create, prune |
| `volumes.delete` | Remove |
| `volumes.browse` | List folders inside a volume, download, open a file for editing |
| `volumes.write` | Upload, save, create a folder, rename and delete inside a volume |

## Things worth knowing first

**`POST /api/volumes/prune` removes every unused volume in the environment**, not a selected
set. An anonymous volume that a stopped container will be restarted onto counts as unused.

**Removing a volume destroys its data.** There is no soft delete and no undo;
`?force=true` only bypasses Docker's in-use check.

## Endpoints

| Method | Path | Permission | What it does | Parameters |
|---|---|---|---|---|
| `GET` | `/api/volumes` | `volumes.view` | Returns all volumes | — |
| `POST` | `/api/volumes` | `volumes.manage` | Creates a new volume | — |
| `POST` | `/api/volumes/prune` | `volumes.manage` | Removes unused volumes | — |
| `DELETE` | `/api/volumes/{name}` | `volumes.delete` | Removes a volume | `{name}`; `?force=` |
| `GET` | `/api/volumes/{name}` | `volumes.view` | Returns detailed volume information | `{name}` |
| `GET` | `/api/volumes/{name}/files` | `volumes.browse` | Lists one folder (at most 1,000 entries, `truncated` past that) and the running containers that mount the volume; 120 per user per minute | `{name}`; `?path=` |
| `GET` | `/api/volumes/{name}/files/download` | `volumes.browse` | Streams one file, or a folder as tar, up to 512 MiB (`413` up front when the size is known; a folder that passes the cap while streaming has its connection aborted); 60 per user per minute | `{name}`; `?path=` |
| `GET` | `/api/volumes/{name}/files/content` | `volumes.browse` | Returns a UTF-8 text file of at most 1 MiB for the editor | `{name}`; `?path=` |
| `PUT` | `/api/volumes/{name}/files/content` | `volumes.write` | Replaces a text file, keeping its owner and mode | `{name}` |
| `POST` | `/api/volumes/{name}/files/upload` | `volumes.write` | Writes the multipart `files` parts into a folder | `{name}`; `?path=`, `?overwrite=` |
| `POST` | `/api/volumes/{name}/files/folders` | `volumes.write` | Creates one folder | `{name}` |
| `POST` | `/api/volumes/{name}/files/rename` | `volumes.write` | Renames an entry within its folder | `{name}` |
| `DELETE` | `/api/volumes/{name}/files` | `volumes.write` | Deletes a file, a link or a folder with its contents | `{name}`; `?path=` |


## Request bodies

**`POST` `/api/volumes`**: `name`, `driver`?, `driverOpts`?, `labels`?

**`PUT` `/api/volumes/{name}/files/content`**: `path`, `content`

**`POST` `/api/volumes/{name}/files/folders`**: `path`

**`POST` `/api/volumes/{name}/files/rename`**: `path`, `newName`

Paths are relative to the volume root; the rules, limits and refusals are on the
[Files](../../screens/volumes/files/README.md) page.

## Related

- [Containers](./containers.md): mounting a volume
- [Backups](./backups.md): backing a volume up
- [Volumes screen](../../screens/volumes/README.md)
