// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package auth

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"time"
	"unicode/utf8"

	"github.com/rs/xid"

	"github.com/therealmcsparrow/mcharbor/core/audit"
	"github.com/therealmcsparrow/mcharbor/core/auth"
	"github.com/therealmcsparrow/mcharbor/core/contracts/signin"
	"github.com/therealmcsparrow/mcharbor/core/contracts/usernotice"
	"github.com/therealmcsparrow/mcharbor/core/db"
	"github.com/therealmcsparrow/mcharbor/core/notifyprefs"
	"github.com/therealmcsparrow/mcharbor/core/router"
	"github.com/therealmcsparrow/mcharbor/core/useragent"
	"github.com/therealmcsparrow/mcharbor/internal/closeutil"
)

// errNoSession reports a stamp that matched no session row.
var errNoSession = errors.New("no session row matched")

// errMarkerWrite reports that the sign-in row was written but the account marker was not, which
// leaves the account's next sign-in from a new place unannounced.
var errMarkerWrite = errors.New("sign-in marker not written")

// knownLocationWindow is how far back a successful sign-in from the same address and browser
// family vouches for a new one; older than that, the next sign-in from it is news again.
const knownLocationWindow = 90 * 24 * time.Hour

// maxStoredUserAgent matches the cap core/auth puts on the failure rows, so both kinds of
// row in login_attempts hold the same shape.
const maxStoredUserAgent = 256

// signInQueryTimeout bounds the bookkeeping after a sign-in, so a slow database delays the
// response by seconds at most and never holds the cookie back indefinitely.
const signInQueryTimeout = 5 * time.Second

// SignIn is what the module records about one completed sign-in.
type SignIn struct {
	UserID    string
	Username  string
	SessionID string
	Client    auth.LoginClient
}

// StampSession writes the signing-in client's address and agent onto the session row, so the
// session list can say where each session came from.
func (s *Service) StampSession(ctx context.Context, sessionID string, client auth.LoginClient) error {
	res, err := s.db.ExecContext(ctx, `UPDATE sessions SET ip_address = ?, user_agent = ? WHERE id = ?`,
		client.IP, truncateAgent(client.UserAgent), auth.SessionKey(sessionID))
	if err != nil {
		return fmt.Errorf("stamping session: %w", err)
	}
	if db.RowsAffected(res) == 0 {
		return fmt.Errorf("stamping session: %w", errNoSession)
	}
	return nil
}

// RecordSuccess inserts the succeeded row core/auth does not write, so the sign-in history
// shows successes next to the failures already recorded there, and marks the account as one
// that has signed in.
func (s *Service) RecordSuccess(ctx context.Context, in SignIn) error {
	now := time.Now().UTC().Format(time.RFC3339)
	if _, err := s.db.ExecContext(ctx, `
		INSERT INTO login_attempts (id, username, ip_address, ip_source, succeeded, user_id, user_agent, reason, created_at)
		VALUES (?, ?, ?, ?, 1, ?, ?, '', ?)`,
		xid.New().String(), in.Username, addressOrUnknown(in.Client.IP), in.Client.Source, in.UserID,
		truncateAgent(in.Client.UserAgent), now,
	); err != nil {
		return fmt.Errorf("recording successful sign-in: %w", err)
	}
	if _, err := s.db.ExecContext(ctx, `
		INSERT INTO auth_sign_in_markers (id, user_id, created_at, updated_at) VALUES (?, ?, ?, ?)
		ON CONFLICT(user_id) DO UPDATE SET updated_at = excluded.updated_at`,
		xid.New().String(), in.UserID, now, now,
	); err != nil {
		return fmt.Errorf("marking account as signed in: %w: %w", errMarkerWrite, err)
	}
	return nil
}

// IsNewLocation reports whether a sign-in from client is worth telling the user about: the
// account has signed in before (a marker the history retention never prunes), and no
// successful sign-in inside the window came from the same address with the same browser
// family. Failed attempts never vouch for an address.
func (s *Service) IsNewLocation(ctx context.Context, userID string, client auth.LoginClient, now time.Time) (bool, error) {
	var before int
	if err := s.db.QueryRowContext(ctx,
		`SELECT COUNT(*) FROM auth_sign_in_markers WHERE user_id = ?`, userID,
	).Scan(&before); err != nil {
		return false, fmt.Errorf("checking earlier sign-ins: %w", err)
	}
	if before == 0 {
		return false, nil
	}
	rows, err := s.db.QueryContext(ctx, `
		SELECT COALESCE(user_agent, '') FROM login_attempts
		 WHERE user_id = ? AND succeeded = 1 AND ip_address = ? AND created_at >= ?
		 ORDER BY created_at DESC
		 LIMIT 1000`,
		userID, addressOrUnknown(client.IP), now.Add(-knownLocationWindow).UTC().Format(time.RFC3339))
	if err != nil {
		return false, fmt.Errorf("reading earlier sign-ins from this address: %w", err)
	}
	defer func() { closeutil.Report(rows.Close(), "rows") }()
	for rows.Next() {
		var ua string
		if err := rows.Scan(&ua); err != nil {
			return false, fmt.Errorf("scanning earlier sign-in: %w", err)
		}
		if useragent.SameFamily(ua, client.UserAgent) {
			return false, nil
		}
	}
	if err := rows.Err(); err != nil {
		return false, fmt.Errorf("iterating earlier sign-ins: %w", err)
	}
	return true, nil
}

// SignInRecorder is the signin.Recorder this module provides: every sign-in path, password or
// SSO or plugin, ends here so the history and the new-location notice treat them alike.
type SignInRecorder struct {
	app     *router.AppDeps
	service *Service
	notices usernotice.Notifier
}

// NewSignInRecorder builds the recorder; notices may be nil, which records without notifying.
func NewSignInRecorder(app *router.AppDeps, notices usernotice.Notifier) *SignInRecorder {
	return &SignInRecorder{app: app, service: NewService(app.DB, app.Logger), notices: notices}
}

// RecordSignIn stamps the session, decides on the new-location notice before this sign-in is
// recorded (or it would vouch for itself), records it, and notifies. With no request there is no
// client to stamp or compare, so the sign-in is recorded and nobody is notified. A failure here
// is logged and never fails the sign-in itself.
func (rec *SignInRecorder) RecordSignIn(ctx context.Context, req signin.RequestInfo, s signin.SignIn) {
	if rec == nil || rec.service == nil || rec.service.db == nil {
		return
	}
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), signInQueryTimeout)
	defer cancel()
	in := SignIn{UserID: s.UserID, Username: s.Username, SessionID: s.SessionID}
	known := req.Request != nil
	if known {
		in.Client = resolveLoginClient(rec.app, req.Request)
		if err := rec.service.StampSession(ctx, in.SessionID, in.Client); err != nil {
			rec.logError("sign-in: stamping session failed", in.UserID, err)
		}
	}
	newLocation := false
	if known {
		var err error
		if newLocation, err = rec.service.IsNewLocation(ctx, in.UserID, in.Client, time.Now()); err != nil {
			rec.logError("sign-in: new-location check failed", in.UserID, err)
		}
	}
	if err := rec.service.RecordSuccess(ctx, in); err != nil {
		rec.logError("sign-in: recording success failed", in.UserID, err)
		if errors.Is(err, errMarkerWrite) {
			rec.auditMarkerFailure(req.Request, in)
		}
	}
	if !newLocation {
		return
	}
	if err := usernotice.Send(ctx, rec.notices, in.UserID, newLocationNotice(in)); err != nil {
		rec.logError("sign-in: new-location notice failed", in.UserID, err)
	}
}

// auditMarkerFailure leaves a trace an administrator can find when the marker write failed, so
// the gap in new-location detection is visible; the user sees nothing.
func (rec *SignInRecorder) auditMarkerFailure(r *http.Request, in SignIn) {
	if rec.app == nil || rec.app.AuditLog == nil {
		return
	}
	rec.app.AuditLog.LogWithUser(r, in.UserID, in.Username, audit.Entry{
		Action:     "login.marker_failed",
		Severity:   "warning",
		EntityType: "user",
		EntityID:   in.UserID,
		EntityName: in.Username,
		Details:    "the sign-in was recorded but the account's sign-in marker could not be written",
	})
}

func (rec *SignInRecorder) logError(msg, userID string, err error) {
	if rec.app != nil && rec.app.Logger != nil {
		rec.app.Logger.Error(msg, "userId", userID, "error", err)
	}
}

// newLocationNotice is the in-app notice for a sign-in from somewhere new.
func newLocationNotice(in SignIn) usernotice.Notice {
	browser := useragent.Browser(in.Client.UserAgent)
	if browser == "" {
		browser = "unknown browser"
	}
	return usernotice.Notice{
		Level:      "warning",
		Title:      "New sign-in",
		Message:    fmt.Sprintf("New sign-in from %s, %s", addressOrUnknown(in.Client.IP), browser),
		Action:     "login.new_location",
		EntityType: "user",
		EntityID:   in.UserID,
		ItemKey:    notifyprefs.Key(notifyprefs.AreaAccess, notifyprefs.ActionCredentials),
	}
}

// afterSignIn hands a password, directory or second-factor sign-in to the module's recorder.
func (h *Handler) afterSignIn(r *http.Request, in SignIn) {
	if h.service == nil || h.service.db == nil {
		return
	}
	rec := &SignInRecorder{app: h.app, service: h.service, notices: h.notices}
	rec.RecordSignIn(r.Context(), signin.RequestInfo{Request: r},
		signin.SignIn{UserID: in.UserID, Username: in.Username, SessionID: in.SessionID})
}

// addressOrUnknown mirrors core/auth's placeholder for a client with no resolvable address.
func addressOrUnknown(ip string) string {
	if ip == "" {
		return "unknown"
	}
	return ip
}

// truncateAgent caps ua at maxStoredUserAgent bytes without splitting a multi-byte rune, so
// the stored agent is always valid UTF-8.
func truncateAgent(ua string) string {
	if len(ua) <= maxStoredUserAgent {
		return ua
	}
	cut := maxStoredUserAgent
	for cut > 0 && !utf8.RuneStart(ua[cut]) {
		cut--
	}
	return ua[:cut]
}
