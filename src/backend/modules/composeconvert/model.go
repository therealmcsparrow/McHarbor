// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package composeconvert

import (
	"errors"

	"github.com/therealmcsparrow/mcharbor/core/composegen"
	stacksc "github.com/therealmcsparrow/mcharbor/core/contracts/stacks"
)

// MaxContainers bounds one project so a preview cannot fan out into thousands of inspects.
const MaxContainers = 50

// Refusals the handler maps to an i18n code.
var (
	ErrNoContainers = errors.New("composeconvert: no containers named")
	ErrTooMany      = errors.New("composeconvert: too many containers")
	ErrSelf         = errors.New("composeconvert: a McHarbor container cannot be converted")
	ErrInProject    = errors.New("composeconvert: container already belongs to a Compose project")
	ErrAdopt        = errors.New("composeconvert: creating the stack failed")
	ErrRecreate     = errors.New("composeconvert: the stack failed to start")
)

// StackDeployer is the stacks contract this module converts through, wired from main.go
// because modules never import one another.
type StackDeployer = stacksc.ComposeDeployer

// StackCreate is what the stack needs to exist.
type StackCreate = stacksc.StackCreate

// PreviewRequest names the containers to convert.
type PreviewRequest struct {
	ContainerIDs []string `json:"containerIds"`
}

// Preview is the generated project with its masked variables.
type Preview struct {
	composegen.Result
	// Variables maps each referenced variable to the mask, never to its value.
	MaskedVariables map[string]string `json:"variables"`
}

// AdoptRequest creates a stack from containers and, unless DryRun, recreates them under it.
type AdoptRequest struct {
	ContainerIDs []string `json:"containerIds"`
	StackName    string   `json:"stackName"`
	// DryRun saves the stack and its file and leaves the containers running as they are.
	DryRun bool `json:"dryRun"`
}

// AdoptResult reports what the adoption did.
type AdoptResult struct {
	StackName string            `json:"stackName"`
	DryRun    bool              `json:"dryRun"`
	Services  []string          `json:"services"`
	Notes     []composegen.Note `json:"notes"`
	// Leftovers names original containers that could not be removed after a successful start.
	Leftovers []string `json:"leftovers"`
}
