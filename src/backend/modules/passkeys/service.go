// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package passkeys

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/go-webauthn/webauthn/protocol"
	"github.com/go-webauthn/webauthn/webauthn"

	"github.com/therealmcsparrow/mcharbor/core/auth"
	"github.com/therealmcsparrow/mcharbor/core/db"
)

const (
	// challengeTTL is how long a browser prompt may stay open.
	challengeTTL = 5 * time.Minute
	// maxPerUser bounds one account's passkeys.
	maxPerUser = 20
	maxNameLen = 64
)

// What a challenge was made for; one made for a sign-in cannot confirm an action or add a passkey.
const (
	kindLogin    = "login"
	kindRegister = "register"
	kindStepUp   = "step_up"
)

var (
	errOff            = errors.New("passkeys: no web address is configured")
	errChallenge      = errors.New("passkeys: the request expired or was already used")
	errUnknown        = errors.New("passkeys: unknown credential")
	errRejected       = errors.New("passkeys: the credential did not verify")
	errCloned         = errors.New("passkeys: the signature counter went backwards; the key may have been copied")
	errTooMany        = errors.New("passkeys: too many passkeys on this account")
	errNone           = errors.New("passkeys: the account has no passkey for this address")
	errNotFound       = errors.New("passkeys: not found")
	errInvalidName    = errors.New("passkeys: invalid name")
	errAlreadyPresent = errors.New("passkeys: this passkey is already registered")
)

// Service stores passkeys and runs the WebAuthn ceremonies. Nothing it stores is secret, so it needs no
// encryption and works while the vault is sealed.
type Service struct {
	db  *sql.DB
	now func() time.Time
}

// NewService returns a Service over database.
func NewService(database *sql.DB) *Service { return &Service{db: database, now: time.Now} }

// Passkey is one credential as the interface shows it. Usable is false when it was made for another address.
type Passkey struct {
	ID         string  `json:"id"`
	Name       string  `json:"name"`
	Usable     bool    `json:"usable"`
	Synced     bool    `json:"synced"`
	LastUsedAt *string `json:"lastUsedAt"`
	CreatedAt  string  `json:"createdAt"`
}

// account implements webauthn.User.
type account struct {
	id, username, display string
	credentials           []webauthn.Credential
}

func (a *account) WebAuthnID() []byte                         { return []byte(a.id) }
func (a *account) WebAuthnName() string                       { return a.username }
func (a *account) WebAuthnDisplayName() string                { return a.display }
func (a *account) WebAuthnCredentials() []webauthn.Credential { return a.credentials }

func digest(b []byte) string {
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}

// party builds the relying party for the configured address. User verification is required everywhere: it is
// what makes a passkey two factors, and so what lets a sign-in skip the one-time code.
func (s *Service) party(ctx context.Context) (*webauthn.WebAuthn, string, error) {
	origin, host, err := s.Origin(ctx)
	if err != nil {
		return nil, "", err
	}
	if origin == "" {
		return nil, "", errOff
	}
	wa, err := webauthn.New(&webauthn.Config{
		RPID: host, RPDisplayName: "McHarbor", RPOrigins: []string{origin}, AttestationPreference: protocol.PreferNoAttestation,
		AuthenticatorSelection: protocol.AuthenticatorSelection{
			ResidentKey: protocol.ResidentKeyRequirementRequired, RequireResidentKey: protocol.ResidentKeyRequired(),
			UserVerification: protocol.VerificationRequired,
		},
	})
	if err != nil {
		return nil, "", fmt.Errorf("preparing passkeys for %s: %w", origin, err)
	}
	return wa, host, nil
}

// loadAccount reads a user with the passkeys that work on host.
func (s *Service) loadAccount(ctx context.Context, userID, host string) (*account, error) {
	a := &account{id: userID}
	var display sql.NullString
	err := s.db.QueryRowContext(ctx, `SELECT username, display_name FROM users WHERE id = ?`, userID).Scan(&a.username, &display)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, errUnknown
	}
	if err != nil {
		return nil, fmt.Errorf("reading the account: %w", err)
	}
	if a.display = display.String; a.display == "" {
		a.display = a.username
	}
	// bounded by maxPerUser
	rows, err := s.db.QueryContext(ctx, `SELECT credential FROM user_passkeys WHERE user_id = ? AND rp_id = ? LIMIT 1000`, userID, host)
	if err != nil {
		return nil, fmt.Errorf("reading passkeys: %w", err)
	}
	defer func() { db.CloseRows(rows) }()
	for rows.Next() {
		var raw string
		if err := rows.Scan(&raw); err != nil {
			return nil, fmt.Errorf("reading a passkey: %w", err)
		}
		var c webauthn.Credential
		if err := json.Unmarshal([]byte(raw), &c); err != nil {
			return nil, fmt.Errorf("decoding a passkey: %w", err)
		}
		a.credentials = append(a.credentials, c)
	}
	return a, rows.Err()
}

// begin stores a ceremony and returns the random ticket the browser gets as a cookie; the database holds
// only its digest.
func (s *Service) begin(ctx context.Context, kind, userID, sessionID string, data *webauthn.SessionData) (string, error) {
	raw := make([]byte, 32)
	if _, err := rand.Read(raw); err != nil {
		return "", fmt.Errorf("generating a passkey ticket: %w", err)
	}
	body, err := json.Marshal(data)
	if err != nil {
		return "", fmt.Errorf("encoding the passkey challenge: %w", err)
	}
	ticket, now := base64.RawURLEncoding.EncodeToString(raw), s.now().UTC()
	if _, err := s.db.ExecContext(ctx, `DELETE FROM passkey_challenges WHERE expires_at < ?`, now.Format(time.RFC3339)); err != nil {
		return "", fmt.Errorf("pruning passkey challenges: %w", err)
	}
	if _, err := s.db.ExecContext(ctx, `
		INSERT INTO passkey_challenges (id, kind, user_id, session_id, data, expires_at, created_at) VALUES (?, ?, ?, ?, ?, ?, ?)`,
		digest([]byte(ticket)), kind, userID, auth.SessionKey(sessionID), string(body), now.Add(challengeTTL).Format(time.RFC3339), now.Format(time.RFC3339)); err != nil {
		return "", fmt.Errorf("storing the passkey challenge: %w", err)
	}
	return ticket, nil
}

// take consumes a ceremony before anything is verified, so a challenge is good for one attempt. It must have
// been begun for the same purpose, user and session.
func (s *Service) take(ctx context.Context, kind, userID, sessionID, ticket string) (webauthn.SessionData, error) {
	var data webauthn.SessionData
	if ticket == "" {
		return data, errChallenge
	}
	id := digest([]byte(ticket))
	var body string
	err := s.db.QueryRowContext(ctx, `
		SELECT data FROM passkey_challenges WHERE id = ? AND kind = ? AND user_id = ? AND session_id = ? AND expires_at > ?`,
		id, kind, userID, auth.SessionKey(sessionID), s.now().UTC().Format(time.RFC3339)).Scan(&body)
	if errors.Is(err, sql.ErrNoRows) {
		return data, errChallenge
	}
	if err != nil {
		return data, fmt.Errorf("reading the passkey challenge: %w", err)
	}
	res, err := s.db.ExecContext(ctx, `DELETE FROM passkey_challenges WHERE id = ?`, id)
	if err != nil {
		return data, fmt.Errorf("taking the passkey challenge: %w", err)
	}
	if db.RowsAffected(res) != 1 {
		return data, errChallenge
	}
	if err := json.Unmarshal([]byte(body), &data); err != nil {
		return data, fmt.Errorf("decoding the passkey challenge: %w", err)
	}
	return data, nil
}

// BeginRegister starts adding a passkey to userID's account.
func (s *Service) BeginRegister(ctx context.Context, userID, sessionID string) (*protocol.CredentialCreation, string, error) {
	wa, host, err := s.party(ctx)
	if err != nil {
		return nil, "", err
	}
	if err := s.roomFor(ctx, userID); err != nil {
		return nil, "", err
	}
	a, err := s.loadAccount(ctx, userID, host)
	if err != nil {
		return nil, "", err
	}
	options, data, err := wa.BeginRegistration(a, webauthn.WithExclusions(webauthn.Credentials(a.credentials).CredentialDescriptors()))
	if err != nil {
		return nil, "", fmt.Errorf("starting a passkey registration: %w", err)
	}
	ticket, err := s.begin(ctx, kindRegister, userID, sessionID, data)
	return options, ticket, err
}

func (s *Service) roomFor(ctx context.Context, userID string) error {
	var n int
	if err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM user_passkeys WHERE user_id = ?`, userID).Scan(&n); err != nil {
		return fmt.Errorf("counting passkeys: %w", err)
	}
	if n >= maxPerUser {
		return errTooMany
	}
	return nil
}

// FinishRegister verifies the browser's answer and stores the passkey under name.
func (s *Service) FinishRegister(ctx context.Context, userID, sessionID, ticket, name string, answer []byte) (*Passkey, error) {
	name, err := cleanName(name)
	if err != nil {
		return nil, err
	}
	wa, host, err := s.party(ctx)
	if err != nil {
		return nil, err
	}
	data, err := s.take(ctx, kindRegister, userID, sessionID, ticket)
	if err != nil {
		return nil, err
	}
	a, err := s.loadAccount(ctx, userID, host)
	if err != nil {
		return nil, err
	}
	parsed, err := protocol.ParseCredentialCreationResponseBytes(answer)
	if err != nil {
		return nil, rejected(err)
	}
	cred, err := wa.CreateCredential(a, data, parsed)
	if err != nil {
		return nil, rejected(err)
	}
	if !cred.Flags.UserVerified {
		return nil, fmt.Errorf("%w: no user verification", errRejected)
	}
	if err := s.roomFor(ctx, userID); err != nil {
		return nil, err
	}
	body, err := json.Marshal(cred)
	if err != nil {
		return nil, fmt.Errorf("encoding the passkey: %w", err)
	}
	id, now := digest(cred.ID), s.now().UTC().Format(time.RFC3339)
	var taken int
	if err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM user_passkeys WHERE id = ?`, id).Scan(&taken); err != nil {
		return nil, fmt.Errorf("checking for the passkey: %w", err)
	}
	if taken > 0 {
		return nil, errAlreadyPresent
	}
	if _, err := s.db.ExecContext(ctx, `
		INSERT INTO user_passkeys (id, user_id, name, rp_id, credential, created_at, updated_at) VALUES (?, ?, ?, ?, ?, ?, ?)`,
		id, userID, name, host, string(body), now, now); err != nil {
		return nil, fmt.Errorf("storing the passkey: %w", err)
	}
	return &Passkey{ID: id, Name: name, Usable: true, Synced: cred.Flags.BackupEligible, CreatedAt: now}, nil
}

// BeginLogin starts a sign-in. The browser offers the passkeys it has for this address, so no account is
// named and nothing about any account can be learned here.
func (s *Service) BeginLogin(ctx context.Context) (*protocol.CredentialAssertion, string, error) {
	wa, _, err := s.party(ctx)
	if err != nil {
		return nil, "", err
	}
	options, data, err := wa.BeginDiscoverableLogin(webauthn.WithUserVerification(protocol.VerificationRequired))
	if err != nil {
		return nil, "", fmt.Errorf("starting a passkey sign-in: %w", err)
	}
	ticket, err := s.begin(ctx, kindLogin, "", "", data)
	return options, ticket, err
}

// FinishLogin verifies a sign-in and returns the account it is for.
func (s *Service) FinishLogin(ctx context.Context, ticket string, answer []byte) (string, error) {
	wa, host, err := s.party(ctx)
	if err != nil {
		return "", err
	}
	data, err := s.take(ctx, kindLogin, "", "", ticket)
	if err != nil {
		return "", err
	}
	parsed, err := protocol.ParseCredentialRequestResponseBytes(answer)
	if err != nil {
		return "", rejected(err)
	}
	var found *account
	_, cred, err := wa.ValidatePasskeyLogin(func(rawID, userHandle []byte) (webauthn.User, error) {
		owner, err := s.ownerOf(ctx, rawID, host)
		if err != nil {
			return nil, err
		}
		if owner != string(userHandle) {
			return nil, errUnknown
		}
		found, err = s.loadAccount(ctx, owner, host)
		if err != nil {
			return nil, err
		}
		return found, nil
	}, data, parsed)
	if err != nil {
		return "", rejected(err)
	}
	if err := s.used(ctx, cred); err != nil {
		return "", err
	}
	return found.id, nil
}

// BeginStepUp starts confirming an action of a signed-in user with one of their own passkeys.
func (s *Service) BeginStepUp(ctx context.Context, userID, sessionID string) (*protocol.CredentialAssertion, string, error) {
	wa, host, err := s.party(ctx)
	if err != nil {
		return nil, "", err
	}
	a, err := s.loadAccount(ctx, userID, host)
	if err != nil {
		return nil, "", err
	}
	if len(a.credentials) == 0 {
		return nil, "", errNone
	}
	options, data, err := wa.BeginLogin(a, webauthn.WithUserVerification(protocol.VerificationRequired))
	if err != nil {
		return nil, "", fmt.Errorf("starting a passkey check: %w", err)
	}
	ticket, err := s.begin(ctx, kindStepUp, userID, sessionID, data)
	return options, ticket, err
}

// FinishStepUp verifies the check. It proves nothing by itself: the caller mints the step-up proof.
func (s *Service) FinishStepUp(ctx context.Context, userID, sessionID, ticket string, answer []byte) error {
	wa, host, err := s.party(ctx)
	if err != nil {
		return err
	}
	data, err := s.take(ctx, kindStepUp, userID, sessionID, ticket)
	if err != nil {
		return err
	}
	a, err := s.loadAccount(ctx, userID, host)
	if err != nil {
		return err
	}
	parsed, err := protocol.ParseCredentialRequestResponseBytes(answer)
	if err != nil {
		return rejected(err)
	}
	cred, err := wa.ValidateLogin(a, data, parsed)
	if err != nil {
		return rejected(err)
	}
	return s.used(ctx, cred)
}

// rejected keeps the reason for the log. The library's own message says too little, its detail the rest.
func rejected(err error) error {
	var perr *protocol.Error
	if errors.As(err, &perr) && perr.DevInfo != "" {
		return fmt.Errorf("%w: %w (%s)", errRejected, err, perr.DevInfo)
	}
	return fmt.Errorf("%w: %w", errRejected, err)
}

func (s *Service) ownerOf(ctx context.Context, rawID []byte, host string) (string, error) {
	var owner string
	err := s.db.QueryRowContext(ctx, `SELECT user_id FROM user_passkeys WHERE id = ? AND rp_id = ?`, digest(rawID), host).Scan(&owner)
	if errors.Is(err, sql.ErrNoRows) {
		return "", errUnknown
	}
	if err != nil {
		return "", fmt.Errorf("looking up the passkey: %w", err)
	}
	return owner, nil
}

// used refuses a key whose signature counter went backwards, the sign of a copy, and otherwise stores the
// new counter with the time of use. Synced passkeys always report zero and are never refused.
func (s *Service) used(ctx context.Context, cred *webauthn.Credential) error {
	if cred.Authenticator.CloneWarning {
		return errCloned
	}
	body, err := json.Marshal(cred)
	if err != nil {
		return fmt.Errorf("encoding the passkey: %w", err)
	}
	now := s.now().UTC().Format(time.RFC3339)
	if _, err := s.db.ExecContext(ctx, `UPDATE user_passkeys SET credential = ?, last_used_at = ?, updated_at = ? WHERE id = ?`,
		string(body), now, now, digest(cred.ID)); err != nil {
		return fmt.Errorf("recording the use of the passkey: %w", err)
	}
	return nil
}

// List returns userID's passkeys, oldest first.
func (s *Service) List(ctx context.Context, userID string) ([]Passkey, error) {
	_, host, err := s.Origin(ctx)
	if err != nil {
		return nil, err
	}
	rows, err := s.db.QueryContext(ctx, `
		SELECT id, name, rp_id, credential, last_used_at, created_at FROM user_passkeys WHERE user_id = ? ORDER BY created_at, id LIMIT 1000`, userID)
	if err != nil {
		return nil, fmt.Errorf("listing passkeys: %w", err)
	}
	defer func() { db.CloseRows(rows) }()
	out := []Passkey{}
	for rows.Next() {
		var p Passkey
		var rpID, raw string
		var last sql.NullString
		if err := rows.Scan(&p.ID, &p.Name, &rpID, &raw, &last, &p.CreatedAt); err != nil {
			return nil, fmt.Errorf("reading a passkey: %w", err)
		}
		var c webauthn.Credential
		if err := json.Unmarshal([]byte(raw), &c); err != nil {
			return nil, fmt.Errorf("decoding a passkey: %w", err)
		}
		p.Usable, p.Synced = host != "" && rpID == host, c.Flags.BackupEligible
		if last.Valid {
			p.LastUsedAt = &last.String
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

// Rename changes the label of userID's passkey.
func (s *Service) Rename(ctx context.Context, userID, id, name string) error {
	name, err := cleanName(name)
	if err != nil {
		return err
	}
	res, err := s.db.ExecContext(ctx, `UPDATE user_passkeys SET name = ?, updated_at = ? WHERE id = ? AND user_id = ?`,
		name, s.now().UTC().Format(time.RFC3339), id, userID)
	if err != nil {
		return fmt.Errorf("renaming the passkey: %w", err)
	}
	if db.RowsAffected(res) == 0 {
		return errNotFound
	}
	return nil
}

// Delete removes userID's passkey; it stops working at once.
func (s *Service) Delete(ctx context.Context, userID, id string) error {
	res, err := s.db.ExecContext(ctx, `DELETE FROM user_passkeys WHERE id = ? AND user_id = ?`, id, userID)
	if err != nil {
		return fmt.Errorf("removing the passkey: %w", err)
	}
	if db.RowsAffected(res) == 0 {
		return errNotFound
	}
	return nil
}

// Settings is what an administrator sees: the address, and how many passkeys are tied to which host, since
// changing the host makes those unusable.
type Settings struct {
	Origin string `json:"origin"`
	// Host is the name passkeys are tied to; empty while passkeys are off.
	Host string `json:"host"`
	// ForHost counts the passkeys that work now, Other those made for an earlier address.
	ForHost int `json:"forHost"`
	Other   int `json:"other"`
}

// Settings reads the address and the counts.
func (s *Service) Settings(ctx context.Context) (Settings, error) {
	origin, host, err := s.Origin(ctx)
	if err != nil {
		return Settings{}, err
	}
	out := Settings{Origin: origin, Host: host}
	var total int
	if err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM user_passkeys`).Scan(&total); err != nil {
		return Settings{}, fmt.Errorf("counting passkeys: %w", err)
	}
	if err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM user_passkeys WHERE rp_id = ?`, host).Scan(&out.ForHost); err != nil {
		return Settings{}, fmt.Errorf("counting passkeys: %w", err)
	}
	out.Other = total - out.ForHost
	return out, nil
}

func cleanName(name string) (string, error) {
	name = strings.TrimSpace(name)
	if name == "" || utf8.RuneCountInString(name) > maxNameLen || strings.ContainsFunc(name, func(r rune) bool { return r < ' ' || r == 0x7f }) {
		return "", errInvalidName
	}
	return name, nil
}
