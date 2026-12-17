// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

// Package signin is the contract every sign-in path uses to report a completed sign-in, so
// password, SSO and plugin sign-ins land in the same history and raise the same notices
// without importing the auth module.
//
// Layer: platform.
package signin

import (
	"context"
	"net/http"

	"github.com/therealmcsparrow/mcharbor/core/module"
)

// SignIn is one completed sign-in: the account and the session it was given.
type SignIn struct {
	UserID    string
	Username  string
	SessionID string
}

// RequestInfo carries the request the sign-in arrived on. Request is nil when the caller has
// none (a plugin minting a session through the host); the sign-in is then recorded without an
// address or browser and raises no new-location notice.
type RequestInfo struct {
	Request *http.Request
}

// Recorder stores a completed sign-in: it stamps the session with the client, adds the
// success to the sign-in history and tells the user about a sign-in from a new location.
// It never fails the sign-in; problems are logged by the provider.
type Recorder interface {
	RecordSignIn(ctx context.Context, req RequestInfo, s SignIn)
}

// Key names the sign-in recorder; the auth module provides it.
var Key = module.NewKey[Recorder]("signin.recorder")

// Record reports s through rec. A nil recorder means the auth module is not linked, and a
// sign-in without a user or a session is not reported.
func Record(ctx context.Context, rec Recorder, req RequestInfo, s SignIn) {
	if rec == nil || s.UserID == "" || s.SessionID == "" {
		return
	}
	rec.RecordSignIn(ctx, req, s)
}
