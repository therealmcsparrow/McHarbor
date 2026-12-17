# Stacks: Troubleshooting

What goes wrong with stacks. Most of it follows from one rule: the Compose file is the
source of truth, so a container edited underneath it reverts, a service deleted from it
leaves its container behind, and a stack McHarbor never held a file for cannot be edited
at all.

| Symptom | Usual cause | Fix |
|---|---|---|
| A stack shows as discovered and will not let you edit | McHarbor never held its Compose file | Redeploy it from a file to make it managed, or keep operating it as it is |
| A removed service keeps running | Its container outlived the Compose file | Run **Prune services** |
| Editing a container inside a stack has no lasting effect | The Compose file is the source of truth | Edit the stack, not the container |
| Deploy fails with a parse error | Invalid Compose YAML | The validator names the line; indentation is the usual culprit |
| Up, Update, Restart or a redeploy answers "The deploy was refused because its before-deploy hook workflow failed or timed out" | The stack's before-deploy workflow failed, ran out of time or could not start | Open the run from the stack page (the error button and the link beside it) to see why; raise the timeout, fix the workflow, or set the hook to warn and continue |
| A deploy is refused with "A deploy hook workflow tried to deploy the stack it belongs to" | The hook workflow deploys its own stack, directly or through another path | Remove that step from the hook, or point it at a different stack |
| A deploy answers 409 "Another deploy of this stack is waiting on its before-deploy hook" | A second deploy arrived while the first was still waiting for its hook | Wait for the first to finish, or raise the hook's timeout only if it is genuinely slow |
| A deploy is refused as a loop though no hook deploys its own stack | Workflows started by hooks or deploy events deployed the stack more than three times in ten minutes, usually two stacks whose workflows deploy each other | Break the cycle in the workflows; the refusal is audited as `stack.deploy_refused_by_hook` |
| Up or Restart answers at once and nothing seems to happen | The stack has a before-deploy hook, so the deploy runs in the background | Watch the banner on the stack page, or the history on the Deploy hooks tab |
| Saving a hook says it needs `workflows.run` | The role holds `stacks.hooks.manage` but cannot run workflows | Grant `workflows.run`, or ask someone who holds it |
| The Deploy hooks tab says hooks are unavailable | This McHarbor has no workflows module | Deploys run without hooks; hooks need the workflows module |
| Webhook test succeeds, real events never arrive | The event list does not include what you expected | Check which of the six events the stack actually fires |

## When a control is disabled

A disabled control with a tooltip naming a permission is RBAC, not a fault: the tooltip
names the exact key to ask for. A disabled control with no tooltip is usually state: the
action does not apply to the current status of the thing you selected.

## Related

- [Stacks](./README.md): what the screen is and what it shows
- [Actions](./actions.md): what each action really does
