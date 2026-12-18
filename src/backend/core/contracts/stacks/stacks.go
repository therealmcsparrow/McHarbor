// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

// Package stacks is the contract other modules reach managed stacks through: GitOps
// promotes, Compose conversion deploys, the App Store installs, workflows link containers
// and builds redeploy, and none imports the stacks module. A stack owned by a pipeline
// is deployed and removed only through OwnedDeployer.
//
// Layer: platform.
package stacks

import (
	"context"
	"errors"

	"github.com/therealmcsparrow/mcharbor/core/module"
)

// OwnedDeployer deploys and removes a stack recorded as owned by owner, so an
// operator's own stack of the same name is never overwritten.
type OwnedDeployer interface {
	DeployOwnedStack(ctx context.Context, envID, name, owner, compose string) (string, error)
	RemoveOwnedStack(ctx context.Context, envID, name, owner string, removeVolumes bool) error
}

// Key names the stacks service in a module plan; the stacks module provides it.
var Key = module.NewKey[OwnedDeployer]("stacks")

// ComposeDeployer is what converting running containers into a Compose stack
// needs from the stacks module: save the stack, start it, or throw it away.
type ComposeDeployer interface {
	// Create saves the stack record, its compose file and its environment without starting it.
	Create(ctx context.Context, req StackCreate) error
	// Up runs `compose up -d` for the named stack.
	Up(ctx context.Context, name string) error
	// Discard brings the stack down, which removes its containers but never its volumes, and
	// deletes the record and files, so the originals can take their names back.
	Discard(ctx context.Context, name string) error
}

// StackCreate is what a converted stack needs to exist.
type StackCreate struct {
	Name           string
	Compose        string
	EnvVars        map[string]string
	EnvironmentID  string
	SecretFileMode bool
	// Description is shown on the stack page; an import records where the stack came from in it.
	Description string
}

// AppRemovalProgress reports stack cleanup progress to the App Store.
type AppRemovalProgress func(step, total int, message, phase string)

// AppInstallInput is the stack payload an App Store installation creates.
type AppInstallInput struct {
	Name          string
	Compose       string
	EnvVars       map[string]string
	Description   *string
	EnvironmentID *string
	AutoStart     bool
	// SecretFileMode is the stack-level flag, set from the install form.
	SecretFileMode bool
	// DataDir is the <root>/<stack> folder the installer already claimed under the data root; the
	// stack pins to it instead of claiming its own. Empty keeps the legacy project directory.
	DataDir string
}

// AppInstallOutput describes the stack an installation created.
type AppInstallOutput struct {
	ID     string
	Name   string
	Status string
}

// AppInstaller creates and removes the managed stacks App Store installs live in.
type AppInstaller interface {
	CreateInstalledStack(context.Context, AppInstallInput) (*AppInstallOutput, error)
	RemoveInstalledStack(context.Context, string, string) error
	RemoveInstalledStackWithProgress(context.Context, string, string, AppRemovalProgress) error
}

// LinkContainerRequest is a workflow node's request to adopt a container into a stack.
type LinkContainerRequest struct {
	ContainerID string
	StackName   string
	ServiceName string
}

// ContainerLinker links or unlinks a container to or from a stack for a workflow node.
type ContainerLinker interface {
	LinkContainer(ctx context.Context, envID string, req LinkContainerRequest) (any, error)
	UnlinkContainer(envID, containerID string) error
}

// Ref names a managed stack by environment and name.
type Ref struct {
	EnvironmentID string
	Name          string
}

// BuildRedeployer finds and redeploys the stacks that use a built image. CanRedeploy is
// asked per stack for the definition's creator, by user id, so a build never redeploys a
// stack its author could not redeploy by hand.
type BuildRedeployer interface {
	StacksUsingImage(ctx context.Context, repository string) ([]Ref, error)
	CanRedeploy(ctx context.Context, userID string, ref Ref) (bool, error)
	Redeploy(ctx context.Context, ref Ref) error
}

// ErrCreatorUnavailable is CanRedeploy's answer when the definition's creator was
// deleted or deactivated: the redeploy has nobody to act as, which the run records.
var ErrCreatorUnavailable = errors.New("the build definition's creator no longer exists or is deactivated")

// ComposeKey names the Compose conversion deployer in a module plan; the stacks module provides it.
var ComposeKey = module.NewKey[ComposeDeployer]("stacks.compose")
