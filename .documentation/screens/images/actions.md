# Images: Actions

Everything you can do to an image (pull, import, export, tag, scan, remove and prune)
and the permission each one needs. Prune is the one to read first: it is a bulk delete of
the images no container currently references, narrowed by the filters you choose.

| Action | Gated by | What it does |
|---|---|---|
| **Pull image** | `images.manage` | Pull a name and tag, using the credentials from Docker → Registries |
| **Import** | `images.manage` | Pull from a registry, or upload a `.tar` from `docker save` |
| **Export** | `images.manage` | Save an image out as an archive; runs in the background. The archive carries the image's full configuration, environment values included, so the button renders disabled, naming the key, without it |
| **Tag** | `images.manage` | Add a repository and tag to an existing image |
| **Remove** | `images.delete` | "This will remove this image from the Docker host" |
| **Prune unused** | `images.manage` | Removes the images no container references that the dialog's filters allow; **Preview** lists them first |
| **Cleanup schedule** | `images.view` to open, `images.manage` to save or delete | Runs the same prune on a cron schedule for the selected environment |
| **Scan** | `scans.manage` | Runs the configured scanner; needs a scanner plugin |
| **Reveal values** | `images.manage` | Shows the credential-looking environment and build-argument values the Config and History tabs mask; audited as `reveal_env` |

## Prune is a bulk delete with a friendly name

The **unused** badge is computed from current container references, running or stopped. An
image referenced by nothing at all goes, tags included, even one you were about to start a
container from, unless a filter spares it.

The **Prune Unused** dialog has three filters and a preview:

- **Only images older than (days)**: images created more recently are kept. The dialog starts at 0,
  any age, as a prune always did; a schedule starts at 14.
- **Keep images with these labels**: comma-separated. A label name (`keep`) spares every image that
  carries it; `tier=gold` spares only that value.
- **Dangling images only**: removes only images without a tag.
- **Preview** sends the same request as a dry run and lists each image with its size, age and the
  reason it qualifies. Nothing is removed. Changing a filter clears the preview, so it never
  describes other settings than the ones Confirm will use.

Images are removed one at a time and never with force; an image with several tags is untagged one
reference at a time, and the last untag removes it. Intermediate layers are not listed on their own:
they go with their parent image and are not counted in a preview. An image Docker refuses to remove
(another image still builds on it) is reported with the daemon's own message and the rest carry on:
the prune ends with a warning that names how many stayed, with a Details action showing each
message. The prune is audited as `prune`, and a preview as `prune_preview`.

## Cleanup schedule

**Cleanup schedule** on the Images page sets one schedule per environment: a readable schedule (or
an advanced cron expression, in the server's time zone), the same three filters, and an on/off
switch. A schedule needs an age limit; leaving it at 0 saves 14 days. The panel shows the schedule
in words, the next run, and what the last run did: how many images it removed, how much space it
freed, and, behind the error icon, every image it could not remove or why the whole run failed.

A schedule may not run more often than every 15 minutes, and only an environment of this host can
have one. The runner checks for due schedules once a minute on one node of a cluster, does nothing
in demo mode, and runs each schedule once for each due time. An environment in maintenance is
skipped: the run is recorded as "Skipped: the environment was in maintenance", the schedule moves
to its next time, and the missed run is not made up afterwards. Each run is audited as
`images.prune_scheduled` by the system actor, with the counts. Saving and deleting a schedule are
audited as `cleanup_schedule_save` and `cleanup_schedule_delete`. The same schedule is available
as `mcharbor image cleanup-schedule get|set|delete`.

## Confirmation

Destructive actions confirm first and say how many items they will affect. A confirmation
that names a consequence ("this cannot be undone", "all its data") is quoting the
product, not padding.

## Related

- [Images](./README.md): what the screen is and what it shows
- [Fields](./fields.md): the inputs these actions read
- [Troubleshooting](./troubleshooting.md): when an action does not do what you expect
