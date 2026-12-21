// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package stacks

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	stacksc "github.com/therealmcsparrow/mcharbor/core/contracts/stacks"
	"github.com/therealmcsparrow/mcharbor/core/docker"
	"github.com/therealmcsparrow/mcharbor/core/encryption"
	"github.com/therealmcsparrow/mcharbor/core/rbac"
)

// appInstaller answers the App Store's installs and its installed-flag
// reconciliation over Service.
type appInstaller struct {
	svc *Service
}

// AppInstaller is what the App Store takes: install and remove, plus which stacks an
// environment actually has right now.
type AppInstaller interface {
	stacksc.AppInstaller
	PresentStackNames(ctx context.Context, environmentID string) (map[string]bool, bool)
}

// NewAppInstaller returns svc as the App Store's installer.
func NewAppInstaller(svc *Service) AppInstaller { return appInstaller{svc: svc} }

// CreateInstalledStack creates the stack and, when asked, starts it; a failed start is
// cleaned up so a half-installed app leaves nothing behind.
func (a appInstaller) CreateInstalledStack(ctx context.Context, input stacksc.AppInstallInput) (*stacksc.AppInstallOutput, error) {
	stack, err := a.svc.Create(ctx, CreateRequest{
		Name:           input.Name,
		Compose:        input.Compose,
		EnvVars:        input.EnvVars,
		Description:    input.Description,
		EnvironmentID:  input.EnvironmentID,
		AutoStart:      false,
		SecretFileMode: input.SecretFileMode,
		DataDir:        input.DataDir,
	})
	if err != nil {
		return nil, err
	}

	if input.AutoStart {
		result := a.svc.Up(ctx, stack.Name)
		if !result.Success {
			envID := ""
			if input.EnvironmentID != nil {
				envID = *input.EnvironmentID
			}
			cleanupErr := a.svc.RemoveStack(ctx, envID, stack.Name)
			if cleanupErr != nil {
				if deleteErr := a.svc.Delete(ctx, stack.Name, false); deleteErr != nil {
					return nil, fmt.Errorf("starting stack: %s; cleanup failed: %w; metadata cleanup failed: %w", result.Error, cleanupErr, deleteErr)
				}
				return nil, fmt.Errorf("starting stack: %s; resource cleanup failed: %w", result.Error, cleanupErr)
			}
			if result.Refusal != nil {
				return nil, fmt.Errorf("starting stack: %w", result.Refusal)
			}
			return nil, fmt.Errorf("starting stack: %s", result.Error)
		}
		stack, err = a.svc.ByName(ctx, stack.Name)
		if err != nil {
			return nil, err
		}
		if stack == nil {
			return nil, fmt.Errorf("created stack %q was not found after start", input.Name)
		}
	}

	return &stacksc.AppInstallOutput{
		ID:     stack.ID,
		Name:   stack.Name,
		Status: stack.Status,
	}, nil
}

// PresentStackNames answers the App Store's installed-flag reconciliation:
// which stacks does this environment actually have right now. A false second
// return means the environment could not be inspected, and the store leaves
// its records alone rather than reading an offline agent as an uninstall.
func (a appInstaller) PresentStackNames(ctx context.Context, environmentID string) (map[string]bool, bool) {
	return a.svc.PresentStackNames(ctx, environmentID)
}

// RemoveInstalledStack removes the stack and its resources.
func (a appInstaller) RemoveInstalledStack(ctx context.Context, environmentID, stackName string) error {
	return a.svc.RemoveStack(ctx, environmentID, stackName)
}

// RemoveInstalledStackWithProgress removes the stack, reporting each step.
func (a appInstaller) RemoveInstalledStackWithProgress(ctx context.Context, environmentID, stackName string, progress stacksc.AppRemovalProgress) error {
	return a.svc.RemoveStackWithProgress(ctx, environmentID, stackName, progress)
}

// containerLinker answers workflow stack-link and unlink nodes.
type containerLinker struct {
	svc *Service
}

// LinkContainer adopts a container into a stack.
func (l containerLinker) LinkContainer(ctx context.Context, envID string, req stacksc.LinkContainerRequest) (any, error) {
	return l.svc.LinkContainer(ctx, envID, LinkContainerRequest{
		ContainerID: req.ContainerID,
		StackName:   req.StackName,
		ServiceName: req.ServiceName,
	})
}

// UnlinkContainer releases a container from its stack.
func (l containerLinker) UnlinkContainer(envID, containerID string) error {
	return l.svc.UnlinkContainer(context.Background(), envID, containerID) // the ContainerLinker contract carries no ctx
}

// NewContainerLinker builds the workflow nodes' view of stack membership.
func NewContainerLinker(db *sql.DB, dockerPool *docker.ClientPool, dataDir string, enc *encryption.Service) stacksc.ContainerLinker {
	return containerLinker{svc: NewService(db, dockerPool, dataDir, enc)}
}

// buildAuthorizer is the part of the RBAC service a redeploy re-check uses.
type buildAuthorizer interface {
	HasStackPermissionUnattended(ctx context.Context, userID, envID, stackName string, perm rbac.Permission) (bool, error)
	PolicyDecision(ctx context.Context, req rbac.AuthzRequest) (matched, allow bool)
}

// buildRedeployer answers the builds module's StackRedeployer.
type buildRedeployer struct {
	db     *sql.DB
	stacks *Service
	rbac   buildAuthorizer
}

// NewBuildRedeployer hands the builds module the managed stacks and the
// per-stack stacks.manage check, so a build never redeploys a stack its author
// could not redeploy by hand.
func NewBuildRedeployer(db *sql.DB, stackSvc *Service, rbacSvc *rbac.Service) stacksc.BuildRedeployer {
	return buildRedeployer{db: db, stacks: stackSvc, rbac: rbacSvc}
}

// StacksUsingImage lists managed stacks whose compose file names repository.
func (r buildRedeployer) StacksUsingImage(ctx context.Context, repository string) ([]stacksc.Ref, error) {
	users, err := r.stacks.ManagedStacksUsingImage(ctx, repository)
	if err != nil {
		return nil, fmt.Errorf("listing stacks that use %s: %w", repository, err)
	}
	out := make([]stacksc.Ref, 0, len(users))
	for _, u := range users {
		out = append(out, stacksc.Ref{EnvironmentID: u.EnvironmentID, Name: u.Name})
	}
	return out, nil
}

// CanRedeploy reports whether the user who created the definition holds
// stacks.manage on the stack. A deleted or deactivated creator answers
// stacksc.ErrCreatorUnavailable, the same owner rule config-sync applies.
// The ABAC policies are asked first, unattended (no request behind a build): a
// matching deny refuses, one reading request.* fails closed, a per-user deny refuses (no break-glass,
// no session behind a build), and an allow never
// widens the stack-scoped role answer that follows.
func (r buildRedeployer) CanRedeploy(ctx context.Context, userID string, ref stacksc.Ref) (bool, error) {
	var active int
	err := r.db.QueryRowContext(ctx, `SELECT is_active FROM users WHERE id = ?`, userID).Scan(&active)
	if errors.Is(err, sql.ErrNoRows) || (err == nil && active == 0) {
		return false, stacksc.ErrCreatorUnavailable
	}
	if err != nil {
		return false, fmt.Errorf("resolving the definition's creator: %w", err)
	}
	if matched, allow := r.rbac.PolicyDecision(ctx, rbac.AuthzRequest{UserID: userID, Permission: rbac.PermStacksManage,
		EnvironmentID: ref.EnvironmentID, StackName: ref.Name, ResourceType: "stack", ResourceID: ref.Name, Unattended: true}); matched && !allow {
		return false, nil
	}
	return r.rbac.HasStackPermissionUnattended(ctx, userID, ref.EnvironmentID, ref.Name, rbac.PermStacksManage)
}

// Redeploy pulls and recreates the stack.
func (r buildRedeployer) Redeploy(ctx context.Context, ref stacksc.Ref) error {
	return r.stacks.RedeployForBuild(ctx, ref.EnvironmentID, ref.Name)
}
