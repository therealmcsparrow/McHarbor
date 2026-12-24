// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"strings"
	"sync"

	onepassword "github.com/1password/onepassword-sdk-go"
)

// A service-account token only works through 1Password's SDK: there is no public REST API behind
// it. sdkClient is the slice of the SDK this plugin uses, so tests can stand a fake in its place.
type sdkClient interface {
	resolve(ctx context.Context, secretRef string) (string, error)
	listVaults(ctx context.Context) error
}

// sdkFactory signs a service account in; production uses newSDKClient.
type sdkFactory func(ctx context.Context, token string) (sdkClient, error)

type realSDK struct{ c *onepassword.Client }

func (r realSDK) resolve(ctx context.Context, ref string) (string, error) {
	return r.c.Secrets().Resolve(ctx, ref)
}

func (r realSDK) listVaults(ctx context.Context) error {
	_, err := r.c.Vaults().List(ctx)
	return err
}

func newSDKClient(ctx context.Context, token string) (sdkClient, error) {
	c, err := onepassword.NewClient(ctx,
		onepassword.WithServiceAccountToken(token),
		onepassword.WithIntegrationInfo("McHarbor secrets-1password", "2026.12.01"),
	)
	if err != nil {
		return nil, classifySDK(err)
	}
	return realSDK{c: c}, nil
}

// maxSDKClients bounds the signed-in clients kept between calls; a host has a handful of sources.
const maxSDKClients = 8

// serviceAccountResolver resolves op:// references with a service-account token. Starting an SDK
// client boots 1Password's WebAssembly core and signs in, which takes seconds, so one client per
// token is kept and reused; a client whose token is refused is dropped. Clients are keyed by a
// digest of the token, never the token itself.
type serviceAccountResolver struct {
	newClient sdkFactory

	mu      sync.Mutex
	clients map[string]sdkClient
}

func tokenKey(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}

func (s *serviceAccountResolver) client(ctx context.Context, token string) (sdkClient, error) {
	key := tokenKey(token)
	s.mu.Lock()
	c, ok := s.clients[key]
	s.mu.Unlock()
	if ok {
		return c, nil
	}
	c, err := s.newClient(ctx, token)
	if err != nil {
		return nil, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.clients == nil || len(s.clients) >= maxSDKClients {
		s.clients = map[string]sdkClient{}
	}
	s.clients[key] = c
	return c, nil
}

func (s *serviceAccountResolver) forget(token string, err error) {
	if !errors.Is(err, errDenied) {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.clients, tokenKey(token))
}

func (s *serviceAccountResolver) resolve(ctx context.Context, token string, ref opRef) (string, error) {
	c, err := s.client(ctx, token)
	if err != nil {
		return "", err
	}
	v, err := c.resolve(ctx, ref.secretReference())
	if err != nil {
		err = classifySDK(err)
		s.forget(token, err)
		return "", err
	}
	return v, nil
}

func (s *serviceAccountResolver) test(ctx context.Context, token string) error {
	c, err := s.client(ctx, token)
	if err != nil {
		return err
	}
	err = classifySDK(c.listVaults(ctx))
	s.forget(token, err)
	return err
}

// classifySDK sorts an SDK error into the plugin's fixed reasons. The SDK has typed errors only
// for expiry and rate limits, so a missing vault, item or field is recognised by its wording;
// the wording is matched here and never passed on.
func classifySDK(err error) error {
	if err == nil {
		return nil
	}
	if errors.Is(err, context.DeadlineExceeded) {
		return err
	}
	var expired *onepassword.AuthExpiredError
	if errors.As(err, &expired) {
		return errDenied
	}
	msg := strings.ToLower(err.Error())
	switch {
	case strings.Contains(msg, "no vault matched"), strings.Contains(msg, "no item matched"),
		strings.Contains(msg, "no field matched"), strings.Contains(msg, "not found"):
		return errNotFound
	case strings.Contains(msg, "invalid") && strings.Contains(msg, "token"),
		strings.Contains(msg, "unauthorized"), strings.Contains(msg, "forbidden"):
		return errDenied
	}
	return errSDK
}

var errSDK = errors.New("1password sdk call failed")
