// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package main

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"strings"
	"time"

	ksm "github.com/keeper-security/secrets-manager-go/core"
	klog "github.com/keeper-security/secrets-manager-go/core/logger"
)

// Keeper Secrets Manager encrypts its transport end to end with keys pinned in its SDK, so this
// plugin uses the SDK rather than re-implementing the protocol. The SDK has no context support;
// sdkTransport bounds every request instead, so a call cannot outlive the host's budget.

var (
	errNotFound  = errors.New("record or field not found")
	errDenied    = errors.New("access denied")
	errBadConfig = errors.New("not a Keeper Secrets Manager configuration")
	errSDK       = errors.New("keeper sdk call failed")
)

// ksmClient is the slice of the SDK the plugin uses, so tests can stand a fake in its place.
type ksmClient interface {
	notation(notation string) (string, error)
	list() error
}

// ksmFactory opens a client over a device configuration; production uses newKSMClient.
type ksmFactory func(config string) (ksmClient, error)

// requiredConfigKeys are the device-configuration keys a usable configuration carries. Checking
// them first keeps a wrong secret away from the SDK, whose loader logs the start of what it read.
var requiredConfigKeys = []string{"clientId", "privateKey", "appKey", "hostname"}

// checkConfig accepts the base64 configuration Keeper's console generates, or its JSON form.
func checkConfig(raw string) (string, error) {
	raw = strings.TrimSpace(raw)
	jsonText := raw
	if !strings.HasPrefix(raw, "{") {
		decoded, err := base64.StdEncoding.DecodeString(raw)
		if err != nil {
			return "", errBadConfig
		}
		jsonText = string(decoded)
	}
	var m map[string]any
	if err := json.Unmarshal([]byte(jsonText), &m); err != nil {
		return "", errBadConfig
	}
	for _, k := range requiredConfigKeys {
		if s, _ := m[k].(string); s == "" {
			return "", errBadConfig
		}
	}
	return jsonText, nil
}

// sdkTransport bounds the SDK's requests: it carries no context, so the transport's own
// timeouts are what stop a hung call. It dials through the destination guard and uses no proxy,
// since a proxy address would be dialed instead of the checked target.
func sdkTransport() *http.Transport {
	return &http.Transport{
		DialContext:           guardedDialer(4 * time.Second).DialContext,
		TLSHandshakeTimeout:   4 * time.Second,
		ResponseHeaderTimeout: 7 * time.Second,
	}
}

type realKSM struct{ sm *ksm.SecretsManager }

func newKSMClient(config string) (ksmClient, error) {
	jsonText, err := checkConfig(config)
	if err != nil {
		return nil, err
	}
	seed := &ksm.Context{Transport: sdkTransport()}
	sm := ksm.NewSecretsManager(&ksm.ClientOptions{
		Config:   ksm.NewMemoryKeyValueStorage(jsonText),
		LogLevel: klog.CriticalLevel,
	}, &seed)
	if sm == nil {
		return nil, errBadConfig
	}
	return realKSM{sm: sm}, nil
}

func (r realKSM) notation(n string) (string, error) {
	values, err := r.sm.GetNotation(n)
	if err != nil {
		return "", classify(err)
	}
	if len(values) == 0 {
		return "", errNotFound
	}
	if s, ok := values[0].(string); ok {
		return s, nil
	}
	raw, err := json.Marshal(values[0])
	if err != nil {
		return "", errSDK
	}
	return string(raw), nil
}

func (r realKSM) list() error {
	_, err := r.sm.GetSecrets([]string{})
	return classify(err)
}

// classify sorts an SDK error into the plugin's fixed reasons by its wording; the wording is
// matched here and never passed on, because it can carry a record title or a server message.
func classify(err error) error {
	if err == nil {
		return nil
	}
	var nerr net.Error
	if errors.As(err, &nerr) && nerr.Timeout() {
		return fmt.Errorf("keeper timed out: %w", errTimeout)
	}
	msg := strings.ToLower(err.Error())
	switch {
	case strings.Contains(msg, "not found"), strings.Contains(msg, "no records"), strings.Contains(msg, "no field"):
		return errNotFound
	case strings.Contains(msg, "access_denied"), strings.Contains(msg, "access denied"),
		strings.Contains(msg, "invalid_client"), strings.Contains(msg, "signature is invalid"),
		strings.Contains(msg, "unauthorized"):
		return errDenied
	case strings.Contains(msg, "timeout"), strings.Contains(msg, "deadline exceeded"):
		return errTimeout
	}
	return errSDK
}

var errTimeout = errors.New("keeper call timed out")
