# Backend Action

- Action key: `stack-deploy-trigger`
- Fired by: the `stacks.deploy_started`, `stacks.deployed` and `stacks.deploy_failed` events (`core/contracts/stacks`), through `workflows.SubscribeStackDeploy`, which calls `TriggerService.FirePluginTrigger`
- Filter: `workflows.StackDeployMatches` (`phase`, `stack`, `environment`)
- Hook start: the Runner contract (`core/contracts/workflows`) enters a hook workflow at its first enabled node of this key
- Manual run: `ExecuteNode` returns an empty payload with topic `stack-deploy-trigger`
- Frontend node key: `stack-deploy-trigger`
- Category: `trigger`
- Input ports: none
- Output ports: `output`

Runs start only on the workflow-trigger leader, like every other trigger.
