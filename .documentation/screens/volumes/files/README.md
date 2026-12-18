# Volumes: Files

The **Files** tab on a volume's detail page (`/volumes/:name`, tab `files`): one folder of
the volume at a time, with download, upload, a text editor, rename, delete and new folder.
The CLI has the same reach under `mcharbor volume files`.

## Permissions

| Key | Scope | What it unlocks |
|---|---|---|
| `volumes.browse` | environment | List folders, download files and folders, open a file in the editor |
| `volumes.write` | environment | Upload, save an edited file, create a folder, rename, delete |

Both keys belong to the volumes module. An upgrade grants `volumes.browse` to every role
and role preset that holds `volumes.view`, and `volumes.write` to every one that holds
`volumes.manage`; a role created afterwards gets them only when an admin adds them.

Without `volumes.browse` the tab is shown disabled with "Requires the volumes.browse
permission". Without `volumes.write` the Upload, New folder, Edit, Rename and Delete
controls render disabled with the key named.

## How it reads a volume

McHarbor never opens the volume's directory on the host. For every operation it creates a
short-lived **helper container** on the volume's own Docker host:

- image `busybox:1.37.0` pinned by its index digest
  (`busybox@sha256:5b0da975d434fb4475a57a353c505122dffbe8b066b7414a3a4391e20bc41028`),
  pulled the first time it is needed. A host that already has the image under one of its pinned
  image IDs uses that without pulling. This includes an image brought in with `docker load`,
  which keeps the ID but not the digest. Which ID depends on the image store:
  - the classic store uses the config digest: `sha256:6829467b9c16…` (linux/amd64),
    `sha256:a820ce839666…` (linux/arm64), `sha256:5380bb59e74e…` (linux/arm/v7);
  - the containerd store (Docker Desktop's default) uses the loaded platform manifest's digest:
    `sha256:aa0fa572d063…` (linux/amd64), `sha256:049bef498eca…` (linux/arm64),
    `sha256:d61849a69f87…` (linux/arm/v7). If the whole index was loaded, it uses the index
    digest instead.

  A local `busybox:1.37.0` with any other ID is not trusted;
- the volume mounted at `/v`, **read-only** for listing, download and opening a file,
  read-write only for a write;
- no network, a read-only root file system, every capability dropped (a started helper
  gets back only `DAC_OVERRIDE` and `FOWNER`), `no-new-privileges`, 64 MiB of memory;
- labelled `com.mcharbor.helper=volume-files`.

Reads, uploads, edits and new folders use the Docker archive API on a helper that is
**created but never started**. Rename and delete start one helper that runs exactly
`mv -n -T -- <from> <to>` or `rm -rf -- <path>` (no shell), wait for it to exit, and remove it.
No operation keeps a helper longer than 30 minutes.

Every call travels the remote agent's Docker proxy, so the tab works on agent environments
without an agent upgrade.

The helper is removed when the operation ends, including when the request is cancelled or
the handler fails. The first file operation on an environment, and then one every ten
minutes, also removes any `volume-files` helper older than an hour, which is what a crash
leaves behind.

## Paths

Every path is relative to the volume root and is refused, not repaired, when it:

- starts with `/` or holds a `..` element;
- holds a NUL, a C0 or C1 control character, DEL, a backslash, invalid UTF-8, or a
  bidirectional mark or override (U+061C, U+200E, U+200F, U+202A–U+202E, U+2066–U+2069), which
  can make a name such as `invoice` + U+202E + `txt.exe` display with its extension reversed;
- is longer than 512 bytes or deeper than 64 folders.

**Symbolic links are listed, with their target, but never followed.** Opening, downloading,
editing or writing through a link is refused with "Symbolic links are listed but never
followed". Deleting or renaming a link acts on the link itself, never on its target.

A new name (folder, upload, rename target) must be a single element, at most 255 bytes, with
none of the characters above. It cannot contain `/`, and it cannot be `.` or `..`.

## Limits

| Limit | Value | What happens past it |
|---|---|---|
| Entries per folder listing | 1,000 | The list stops and says "Only the first 1,000 entries of this folder are shown" |
| Archive read for one listing | 128 MiB | Docker archives a folder with everything below it, so a folder holding large files is listed only partly, with the same truncated note |
| Download (one file, or one folder's content as tar) | 512 MiB | `413` before the first byte for a file, and for the volume root when the daemon reports the volume's size. Any other folder's size is known only as it streams: past the cap the connection is **aborted**, so the browser reports a failed download and `mcharbor volume files get` exits non-zero and deletes the partial file. The server logs "download aborted mid-stream" with the path and the bytes sent, and marks the request's trace span as an error |
| Text editor | 1 MiB, UTF-8 without NUL bytes | Larger or binary files are download-only |
| Upload request | 512 MiB and 1,000 files (the upload route lifts the 8 MiB cap every other `/api` body has) | Refused with "An upload may hold at most 512 MiB and 1,000 files" |
| Transfer time | Downloads and uploads extend the server's 30 s read and 120 s write deadlines to 30 minutes | The connection is cut at 30 minutes |
| Downloads and editor opens | 60 per user per minute | Answered `429` |
| Folder listings | 120 per user per minute | Answered `429` |

A folder downloads as `<folder>.tar`; the volume root downloads as `<volume>.tar`.

## Writing

- **Upload** puts files into the folder on screen. A name that is already taken is refused
  unless **Replace files that already exist** is ticked; a folder or a link is never
  replaced by a file.
- **Rename** answers "A file or folder with that name already exists" when the new name was
  taken, including when another process created it between McHarbor's check and the move.
- Ownership:
  - an edited file, or one an upload replaces, keeps its owner, group and mode, even mode `0000`;
  - a new file takes the owner and group of the folder it lands in, with mode `0644`;
  - a new folder takes the same owner and group, with mode `0755`.

  Nothing new is owned by `root` unless its folder is.
- **Delete** confirms first ("… is deleted from the volume, with everything in it if it is a
  folder. This cannot be undone.") and removes folders recursively. The volume root cannot be
  renamed or deleted; remove the whole volume from its header instead.
- Every write dialog, and the tab itself, warns when **running containers** mount the volume
  and names them: a running process may hold the files open or overwrite them.

## Volumes it will not open

| Volume | Answer |
|---|---|
| Labelled `com.mcharbor.protected`, a McHarbor secret volume, or mounted by McHarbor itself or its agent | `403` "This McHarbor resource is locked to keep the application running" |
| A local volume with `type=none` or `o=bind` (a bind mount of a host folder) | `409` "This volume is a bind mount of a host folder; the file browser does not open it" |
| A name the daemon does not know | `404`; the helper is never created, so no volume is created by accident |

## Audit

| Action | When | Details column |
|---|---|---|
| `volume.file_download` | A download starts, or a file is opened in the editor | `path=<path>` (`view=editor` for the editor) |
| `volume.file_write` | Upload, save, new folder, rename | `op=upload\|edit\|mkdir\|rename`, the path, and for an upload the first 20 file names |
| `volume.file_delete` | Delete | `path=<path>` |

The entity is the volume (`entity_type` `volume`, the name as id) on its environment. File
contents are never recorded.

## Routes

All under `/api/volumes/{name}/files`, scoped by `?env=`.

| Method | Path | Permission | Body or query |
|---|---|---|---|
| `GET` | `/` | `volumes.browse` | `?path=` |
| `GET` | `/download` | `volumes.browse` | `?path=`; binary |
| `GET` | `/content` | `volumes.browse` | `?path=` |
| `PUT` | `/content` | `volumes.write` | `{ path, content }` |
| `POST` | `/upload` | `volumes.write` | multipart `files` parts; `?path=` folder, `?overwrite=true` |
| `POST` | `/folders` | `volumes.write` | `{ path }` |
| `POST` | `/rename` | `volumes.write` | `{ path, newName }` |
| `DELETE` | `/` | `volumes.write` | `?path=` |

## Command line

```bash
mcharbor volume files ls data:config --env prod
mcharbor volume files get data:config/app.yml --env prod
mcharbor volume files put app.yml data:config --env prod --overwrite
mcharbor volume files rm data:cache --env prod --confirm data:cache
```

`rm` is irreversible: `--yes` is not enough, the target must be named with `--confirm`.
The commands live under `volume files` because `volume ls`, `volume get` and `volume rm`
already list, show and remove whole volumes.

## What goes wrong

| Symptom | Cause | Fix |
|---|---|---|
| "The file browser's helper image is missing and could not be pulled" | The host cannot reach Docker Hub | See "Loading the helper image by hand" below |
| "Symbolic links are listed but never followed" | The path passes through a link | Browse the link's target folder directly |
| A large folder lists only part of its entries | The 128 MiB archive budget ran out before the listing finished | Open a subfolder, or use a container that mounts the volume |
| A folder download fails partway, or `get` says "the folder archive is incomplete" | Its content passed 512 MiB | Download its subfolders one by one |

### Loading the helper image by hand

On a machine of the same CPU architecture that can reach Docker Hub:

```bash
docker pull busybox@sha256:5b0da975d434fb4475a57a353c505122dffbe8b066b7414a3a4391e20bc41028
docker tag busybox@sha256:5b0da975d434fb4475a57a353c505122dffbe8b066b7414a3a4391e20bc41028 busybox:1.37.0
docker save --platform linux/amd64 busybox:1.37.0 -o busybox-1.37.0.tar
```

Use the offline host's platform (`linux/arm64`, `linux/arm/v7`) in `--platform`. On the
containerd image store, saving the whole index without `--platform` can fail, because only one
platform's layers were pulled.

Copy the file to the offline host and run `docker load -i busybox-1.37.0.tar`. `docker load`
prints the loaded image ID, which must be one of the pinned IDs above. McHarbor finds the image
by that ID on its next file operation and does not try to pull. This was verified against
Docker Desktop 29.5 with the containerd image store.
| A file shows no editor | It is over 1 MiB or not UTF-8 text | Download it |

## Related

- [Volumes](../README.md): the screen and its other tabs
- [Volumes API](../../../api/endpoints/volumes.md)
- [Command-line client](../../../cli/README.md)
