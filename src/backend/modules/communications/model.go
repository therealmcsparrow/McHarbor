// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package communications

import "github.com/therealmcsparrow/mcharbor/core/secrets"

// CommunicationChannel represents a notification channel configuration.
// Secret fields (webhook_url, token, password) are never included in JSON responses.
type CommunicationChannel struct {
	ID             string `json:"id"`
	Name           string `json:"name"`
	ChannelType    string `json:"channelType"`
	Method         string `json:"method"`
	IsDefault      bool   `json:"isDefault"`
	Enabled        bool   `json:"enabled"`
	ServerURL      string `json:"serverUrl,omitempty"`
	Topic          string `json:"topic,omitempty"`
	ChatID         string `json:"chatId,omitempty"`
	PhoneNumberID  string `json:"phoneNumberId,omitempty"`
	RecipientPhone string `json:"recipientPhone,omitempty"`
	SenderNumber   string `json:"senderNumber,omitempty"`
	Recipients     string `json:"recipients,omitempty"`
	Username       string `json:"username,omitempty"`
	Priority       string `json:"priority,omitempty"`
	// Config carries plugin-owned fields stored in the row's JSON
	// column. For built-in channel types it's empty; for plugin-owned
	// channel types the plugin's ConfigForm writes its own
	// per-channel fields here and the
	// plugin's Test/Send reads them via cfg["bot_token"] etc.
	Config map[string]string `json:"config,omitempty"`
	// ConfigLinks reports each config field linked to a vault secret: which
	// secret, never its value. A deleted secret shows as {secretId, missing}.
	ConfigLinks map[string]secrets.LinkView `json:"configLinks,omitempty"`
	CreatedAt   string                      `json:"createdAt"`
	UpdatedAt   string                      `json:"updatedAt"`
}

// CreateChannelInput is the request body for creating a communication channel.
type CreateChannelInput struct {
	Name           string            `json:"name"`
	ChannelType    string            `json:"channelType"`
	Method         string            `json:"method"`
	IsDefault      bool              `json:"isDefault"`
	WebhookURL     string            `json:"webhookUrl"`
	ServerURL      string            `json:"serverUrl"`
	Token          string            `json:"token"`
	Topic          string            `json:"topic"`
	ChatID         string            `json:"chatId"`
	PhoneNumberID  string            `json:"phoneNumberId"`
	RecipientPhone string            `json:"recipientPhone"`
	SenderNumber   string            `json:"senderNumber"`
	Recipients     string            `json:"recipients"`
	Username       string            `json:"username"`
	Password       string            `json:"password"`
	Priority       string            `json:"priority"`
	Config         map[string]string `json:"config"`
	// ConfigLinks links config fields to vault secrets by id (field -> secret id);
	// only fields the channel's schema marks secret accept a link.
	ConfigLinks map[string]string `json:"configLinks,omitempty"`
	// ConfigUnlinks names linked config fields to unlink. An omitted field keeps its link.
	ConfigUnlinks []string `json:"configUnlinks,omitempty"`
}

// UpdateChannelInput is the request body for updating a communication channel.
// Pointer fields allow partial updates.
type UpdateChannelInput struct {
	Name           *string           `json:"name"`
	Method         *string           `json:"method"`
	IsDefault      *bool             `json:"isDefault"`
	Enabled        *bool             `json:"enabled"`
	WebhookURL     *string           `json:"webhookUrl"`
	ServerURL      *string           `json:"serverUrl"`
	Token          *string           `json:"token"`
	Topic          *string           `json:"topic"`
	ChatID         *string           `json:"chatId"`
	PhoneNumberID  *string           `json:"phoneNumberId"`
	RecipientPhone *string           `json:"recipientPhone"`
	SenderNumber   *string           `json:"senderNumber"`
	Recipients     *string           `json:"recipients"`
	Username       *string           `json:"username"`
	Password       *string           `json:"password"`
	Priority       *string           `json:"priority"`
	Config         map[string]string `json:"config"`
	// ConfigLinks links config fields to vault secrets by id (field -> secret id).
	// A field given both a value in Config and a link here is refused.
	ConfigLinks map[string]string `json:"configLinks,omitempty"`
	// ConfigUnlinks names linked config fields to unlink. An omitted field keeps its link.
	ConfigUnlinks []string `json:"configUnlinks,omitempty"`
}
