# Images: Troubleshooting

What goes wrong with images. Two of these are reference-counting rather than faults
(prune takes what nothing points at, and an image will not go while a container still uses
it), and two are configuration, in Docker → Registries and Security → Scanners.

| Symptom | Usual cause | Fix |
|---|---|---|
| Prune removed an image you wanted | Nothing referenced it at that moment | Pull it again; prune only removes unreferenced images, including dangling ones. Give such images a label and list it under Keep images with these labels |
| The cleanup schedule did not run | It is turned off, the cron has no match, or another node is the leader | Open Cleanup schedule: Next run is empty for a disabled schedule; a cluster runs it on one node only |
| The last cleanup run shows an error icon | Docker refused to remove some images, or the daemon was unreachable | Open the icon: each line is the daemon's message for one image |
| A pull fails with unauthorized | No registry credential, or the wrong default registry | Add or fix the registry under Docker → Registries |
| An image will not remove | A container still references it | Remove the container first, or remove the image with the container |
| Scan does nothing | No scanner plugin installed or configured | Install one and configure it under Security → Scanners |

## When a control is disabled

A disabled control with a tooltip naming a permission is RBAC, not a fault: the tooltip
names the exact key to ask for. A disabled control with no tooltip is usually state: the
action does not apply to the current status of the thing you selected.

## Related

- [Images](./README.md): what the screen is and what it shows
- [Actions](./actions.md): what each action really does
