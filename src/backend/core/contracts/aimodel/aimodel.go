// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

// Package aimodel is the contract the AI consumers reach the operator's AI connections
// through: the ai_providers module resolves connections and answers as the default
// model, and the assistant, the incident narrator and Explain never import it.
//
// Layer: platform.
package aimodel

import (
	"context"
	"errors"

	"github.com/therealmcsparrow/mcharbor/core/module"
)

// ProviderConnection is the resolved routing target for one chat turn.
type ProviderConnection struct {
	ID           string
	Name         string
	ProviderType string
	BaseURL      string
	DefaultModel string
	Enabled      bool
}

// ProviderResolver resolves a connection id to its provider connection and the
// decrypted config map the plugin adapter expects. An empty id resolves to the
// operator's default connection.
type ProviderResolver interface {
	Resolve(ctx context.Context, connectionID string) (*ProviderConnection, map[string]string, error)
	// Default returns the operator's default connection, or nil when none is
	// configured. The AI kill switch reads it to decide whether the assistant
	// is available at all.
	Default(ctx context.Context) (*ProviderConnection, error)
}

// ModelInfo names the model that would receive an environment's evidence, so the
// incident narration opt-in can state exactly where it goes.
type ModelInfo struct {
	Provider   string `json:"provider"`
	Connection string `json:"connection"`
	Model      string `json:"model"`
	BaseURL    string `json:"baseUrl,omitempty"`
	Local      bool   `json:"local"`
}

// Narrator is the incident narrator's only way out of the process. It has no tools:
// it receives text and returns text, so nothing it says can act.
type Narrator interface {
	Info(ctx context.Context) (ModelInfo, error)
	Complete(ctx context.Context, system, prompt string, maxTokens int) (string, error)
}

// ErrNoModel is a narration refused because no AI model is configured and enabled.
var ErrNoModel = errors.New("incidents: no AI model is configured and enabled")

// Key names the provider resolver in a module plan; the ai_providers module provides it.
var Key = module.NewKey[ProviderResolver]("aimodel.resolver")

// NarratorKey names the default model in a module plan; the ai_providers module provides it.
var NarratorKey = module.NewKey[Narrator]("aimodel.narrator")
