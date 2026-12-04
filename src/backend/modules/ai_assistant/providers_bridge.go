// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package ai_assistant

import (
	"context"
	"errors"

	aimodelc "github.com/therealmcsparrow/mcharbor/core/contracts/aimodel"
)

// Chat routing needs one thing from the AI-provider connections the operator
// configured: which provider type and model a connection id resolves to, plus
// the decrypted per-connection config the plugin adapter is called with. The
// ai_providers module owns those rows, so rather than importing it (a module
// must not depend on another module) the contract lives in core/contracts/aimodel
// and main.go passes the ai_providers module's resolver in.

// ProviderConnection is the resolved routing target for one chat turn.
type ProviderConnection = aimodelc.ProviderConnection

// ProviderResolver resolves a connection id to its provider connection and
// the decrypted config map the plugin adapter expects. An empty id resolves
// to the operator's default connection.
type ProviderResolver = aimodelc.ProviderResolver

// ErrProviderPluginNotLoaded is returned when a connection resolves to a
// provider type whose plugin adapter is not loaded, so the caller can tell
// "misconfigured" from "provider refused the request".
var ErrProviderPluginNotLoaded = errors.New("ai provider plugin not loaded")

// noProviderResolver is the fallback used when no bridge is injected: every
// resolve fails cleanly instead of nil-pointer panicking mid-chat.
type noProviderResolver struct{}

func (noProviderResolver) Resolve(context.Context, string) (*ProviderConnection, map[string]string, error) {
	return nil, nil, ErrProviderPluginNotLoaded
}

func (noProviderResolver) Default(context.Context) (*ProviderConnection, error) {
	return nil, nil
}
