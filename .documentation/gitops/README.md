# GitOps

Pipelines that promote a commit from one environment to the next, with approvals, and
ephemeral preview environments per pull request.

| Page | Covers |
|---|---|
| [Promotions and deploys](./promotions/README.md) | What a promotion does: the checkout, the stack it deploys, what it records, how a failure reaches you |
| [Ephemeral preview environments](./previews/README.md) | PR previews: webhook authentication, TTL, quotas, DNS, deploy, cleanup, the forge probe, permission keys |
| [Webhook secrets](./webhook-secret/README.md) | The per-repository secret that authenticates PR webhooks: generate, rotate, remove, show-once, provider setup, CLI |
| [Git write-back](./writeback/README.md) | Committing a stack's saved Compose and env edits back to Git, to the branch or as a pull request: attribution, conflicts, what is never written, CLI |
| [SSH-key repositories](./ssh-keys/README.md) | Deploy-key authentication, pinned host keys, Fetch host key, the network rules, refusals, CLI |
| [Stack configuration backup to Git](./stack-git-backup/README.md) | Scheduled commits of every stack's configuration, restore from a backup commit, CLI |

Permission keys across this section: `gitops.view`, `gitops.manage`, `gitops.approve`,
`gitops.delete`, and `environments.manage` for the preview provisioning path. Stack configuration backup
uses the global `backups.*` and `restore.*` keys instead.

See also [Image builds from Git](../builds/README.md), which builds and pushes the images a pipeline deploys.
