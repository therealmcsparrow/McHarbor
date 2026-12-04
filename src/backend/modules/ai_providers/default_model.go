// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package ai_providers

import (
	"context"
	"database/sql"
	"fmt"
	"net/url"

	aimodelc "github.com/therealmcsparrow/mcharbor/core/contracts/aimodel"
	"github.com/therealmcsparrow/mcharbor/core/encryption"
	"github.com/therealmcsparrow/mcharbor/core/plugin"
)

// connectionResolver narrows Service.Resolve to the aimodel contract's ProviderResolver.
type connectionResolver struct {
	svc *Service
}

// NewResolver builds the provider-connection resolver the AI assistant reads its chat
// routing from, and the default model resolves its connection through.
func NewResolver(db *sql.DB, enc *encryption.Service, pluginAdapters any) aimodelc.ProviderResolver {
	return connectionResolver{svc: NewService(db, enc, pluginAdapters)}
}

// Resolve returns the connection connectionID names, or the default one for an empty id.
func (r connectionResolver) Resolve(ctx context.Context, connectionID string) (*aimodelc.ProviderConnection, map[string]string, error) {
	row, config, err := r.svc.Resolve(ctx, connectionID)
	if err != nil {
		return nil, nil, err
	}

	return toModelConnection(row), config, nil
}

// Default returns the operator's default connection, or nil when none is configured.
func (r connectionResolver) Default(ctx context.Context) (*aimodelc.ProviderConnection, error) {
	row, err := r.svc.Default(ctx)
	if err != nil {
		return nil, err
	}
	return toModelConnection(row), nil
}

// toModelConnection narrows a provider row to the fields chat routing
// and the kill switch read.
func toModelConnection(row *AIProviderConnection) *aimodelc.ProviderConnection {
	if row == nil {
		return nil
	}
	return &aimodelc.ProviderConnection{
		ID:           row.ID,
		Name:         row.Name,
		ProviderType: row.ProviderType,
		BaseURL:      row.BaseURL,
		DefaultModel: row.DefaultModel,
		Enabled:      row.Enabled,
	}
}

// selfHostedProviders run inference on hardware the operator runs; the opt-in
// says so, because "sent to your own Ollama" and "sent to a vendor" differ.
var selfHostedProviders = map[string]bool{"ollama": true, "lmstudio": true, "llamacpp": true, "localai": true, "vllm": true}

// DefaultModel answers through the operator's default AI connection. It sends one
// user message and reads back text: no tools, no history. The incident narrator and
// Explain both take it, through their own Model interfaces.
type DefaultModel struct {
	resolver aimodelc.ProviderResolver
	adapters any
}

// NewDefaultModel returns the default AI provider connection as a model, available
// exactly when the assistant's kill switch says AI is on.
func NewDefaultModel(db *sql.DB, enc *encryption.Service, pluginAdapters any) *DefaultModel {
	return &DefaultModel{resolver: NewResolver(db, enc, pluginAdapters), adapters: pluginAdapters}
}

func (m *DefaultModel) adapter(ctx context.Context) (*aimodelc.ProviderConnection, map[string]string, plugin.AIAdapterClient, plugin.AIAdapterSpec, error) {
	conn, config, err := m.resolver.Resolve(ctx, "")
	if err != nil || conn == nil || !conn.Enabled {
		return nil, nil, nil, plugin.AIAdapterSpec{}, aimodelc.ErrNoModel
	}
	src, ok := m.adapters.(aiAdapterSource)
	if !ok || src == nil {
		return nil, nil, nil, plugin.AIAdapterSpec{}, aimodelc.ErrNoModel
	}
	client, spec, loaded := src.AIAdapter(conn.ProviderType)
	if !loaded || client == nil {
		return nil, nil, nil, plugin.AIAdapterSpec{}, aimodelc.ErrNoModel
	}
	return conn, config, client, spec, nil
}

func hostOnly(raw string) string {
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" {
		return ""
	}
	return u.Scheme + "://" + u.Host
}

// Info names where evidence would go, without contacting the provider.
func (m *DefaultModel) Info(ctx context.Context) (aimodelc.ModelInfo, error) {
	conn, _, _, spec, err := m.adapter(ctx)
	if err != nil {
		return aimodelc.ModelInfo{}, err
	}
	model := conn.DefaultModel
	if model == "" {
		model = spec.DefaultModel
	}
	return aimodelc.ModelInfo{
		Provider: conn.ProviderType, Connection: conn.Name, Model: model,
		BaseURL: hostOnly(conn.BaseURL), Local: selfHostedProviders[conn.ProviderType],
	}, nil
}

// Complete sends the prompt and returns the model's text.
func (m *DefaultModel) Complete(ctx context.Context, system, prompt string, maxTokens int) (string, error) {
	conn, config, client, spec, err := m.adapter(ctx)
	if err != nil {
		return "", err
	}
	model := conn.DefaultModel
	if model == "" {
		model = spec.DefaultModel
	}
	resp, err := client.Complete(ctx, config, plugin.LLMRequest{
		Model: model, System: system, MaxTokens: maxTokens, Temperature: 0.1,
		Messages: []plugin.LLMMessage{{Role: "user", Content: prompt}},
	})
	if err != nil {
		return "", fmt.Errorf("%s: %w", conn.ProviderType, err)
	}
	if resp == nil {
		return "", fmt.Errorf("%s: empty response", conn.ProviderType)
	}
	return resp.Content, nil
}

// Available reports whether an enabled default connection with a loaded adapter exists.
func (m *DefaultModel) Available(ctx context.Context) bool {
	_, _, _, _, err := m.adapter(ctx)
	return err == nil
}
