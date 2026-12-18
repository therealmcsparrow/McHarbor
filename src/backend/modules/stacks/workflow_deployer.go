// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package stacks

import (
	"context"

	stacksc "github.com/therealmcsparrow/mcharbor/core/contracts/stacks"
)

// DeployForWorkflow creates or updates the stack called name in envID from compose and runs it up,
// on behalf of a workflow's stack-deploy node. The stack is recorded as owned by the workflows,
// so a stack an operator or another pipeline manages under that name is refused, not overwritten.
// The deploy goes through runDeploy like any other: events, the stack's hooks and the loop guards
// apply, and a hook workflow that deploys its own stack is refused.
func (s *Service) DeployForWorkflow(ctx context.Context, envID, name, compose string) (string, error) {
	return s.DeployOwnedStack(withDeployAction(ctx, stacksc.ActionWorkflow), envID, name, stacksc.WorkflowOwner, compose)
}

// NewWorkflowDeployer returns svc as the deployer the workflow stack-deploy node uses.
func NewWorkflowDeployer(svc *Service) stacksc.WorkflowDeployer { return svc }
