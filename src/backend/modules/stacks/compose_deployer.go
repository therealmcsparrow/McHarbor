// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package stacks

import (
	"context"
	"errors"

	stacksc "github.com/therealmcsparrow/mcharbor/core/contracts/stacks"
)

// composeDeployer adapts the stacks service to the convert-to-Compose contract.
type composeDeployer struct{ svc *Service }

// NewComposeDeployer wraps svc as the stack deployer composeconvert.Mount takes.
func NewComposeDeployer(svc *Service) stacksc.ComposeDeployer {
	return composeDeployer{svc: svc}
}

// Create saves the converted stack without starting it, so the originals keep
// running until Up replaces them.
func (a composeDeployer) Create(ctx context.Context, req stacksc.StackCreate) error {
	env := req.EnvironmentID
	var desc *string
	if req.Description != "" {
		desc = &req.Description
	}
	_, err := a.svc.Create(ctx, CreateRequest{
		Name: req.Name, Compose: req.Compose, EnvVars: req.EnvVars, EnvironmentID: &env,
		AutoStart: false, SecretFileMode: req.SecretFileMode, Description: desc,
	})
	return err
}

// Up starts the stack and turns a refusal or a failed compose run into an error.
func (a composeDeployer) Up(ctx context.Context, name string) error {
	res := a.svc.Up(ctx, name)
	if res == nil {
		return errors.New("compose up returned no result")
	}
	if res.Refusal != nil {
		return res.Refusal
	}
	if !res.Success {
		msg := res.Error
		if msg == "" {
			msg = res.Output
		}
		return errors.New(msg)
	}
	return nil
}

// Discard removes the stack and its containers, keeping its volumes.
func (a composeDeployer) Discard(ctx context.Context, name string) error {
	return a.svc.Delete(ctx, name, true)
}
