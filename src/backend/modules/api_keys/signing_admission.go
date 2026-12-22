// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package apikeys

import (
	"bytes"
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/rs/xid"

	"github.com/therealmcsparrow/mcharbor/core/apikeyusage"
	"github.com/therealmcsparrow/mcharbor/core/audit"
	"github.com/therealmcsparrow/mcharbor/core/db"
	"github.com/therealmcsparrow/mcharbor/core/encryption"
	"github.com/therealmcsparrow/mcharbor/core/rbac"
)

// signingAdmissionName is the registry name of the signed-request check; it runs after the
// allow-list check, so an address the key may not be used from never costs a body read.
const signingAdmissionName = "api_keys.signed_requests"

// refusalAuditEvery throttles the audit row per key and reason, so a leaked key hammering the
// server cannot flood the audit log; the usage history still counts every attempt.
const refusalAuditEvery = time.Minute

// maxThrottleEntries bounds the throttle map; past it the map starts over.
const maxThrottleEntries = 10000

// requestSigner verifies the signature of a request made with a key that requires one.
type requestSigner struct {
	db       *sql.DB
	enc      *encryption.Service
	audit    *audit.Logger
	now      func() time.Time
	throttle refusalThrottle
}

// newRequestSigner returns the verifier; enc and auditLog may be nil (a key that requires
// signing then fails closed, and refusals go unaudited).
func newRequestSigner(database *sql.DB, enc *encryption.Service, auditLog *audit.Logger) *requestSigner {
	return &requestSigner{db: database, enc: enc, audit: auditLog, now: time.Now, throttle: refusalThrottle{seen: map[string]time.Time{}}}
}

// signingState is what the admission reads about a key and its parent.
type signingState struct {
	userID, name string
	required     bool
	sealedSecret string
	// parentID is the key this one was exchanged from; empty for an ordinary key.
	parentID       string
	parentMissing  bool
	parentRequired bool
}

// Admission returns the check the Bearer middleware runs for every key: a key (or the parent
// of an exchanged key) that requires signing is refused unless the request carries a valid,
// fresh, unreplayed signature. Every other key is admitted untouched.
func (s *requestSigner) Admission() rbac.APIKeyAdmission {
	return func(r *http.Request, keyID string) (*rbac.APIKeyDenial, error) {
		state, err := s.load(r.Context(), keyID)
		if err != nil {
			return nil, err
		}
		if state == nil {
			return nil, nil
		}
		// An exchanged key whose parent row is gone cannot prove the parent's requirement,
		// so it is refused rather than treated as unsigned.
		if state.parentMissing {
			return revokedDenial(), nil
		}
		if !state.required && !state.parentRequired {
			return nil, nil
		}
		// Every signed key, an exchanged child included, signs with its own secret; a child
		// of a signed parent without one (never minted) fails closed in open.
		secret, err := s.open(state.sealedSecret) //nolint:contextcheck // encryption.Service.Decrypt has no context parameter; unsealing is CPU-bound
		if err != nil {
			return nil, fmt.Errorf("api key %s: %w", keyID, err)
		}
		// The ledger is keyed by the parent for an exchanged key, so one nonce is spent once
		// across a parent and all its children.
		ledgerKey := keyID
		if state.parentID != "" {
			ledgerKey = state.parentID
		}
		if verr := s.verify(r, ledgerKey, secret); verr != nil {
			if !isRefusal(verr) {
				return nil, verr
			}
			s.refuse(r, keyID, state, verr)
			return signatureDenial(verr), nil
		}
		return nil, nil
	}
}

// load reads the flag and sealed secret of keyID and its parent's flag; nil when the row is gone.
func (s *requestSigner) load(parent context.Context, keyID string) (*signingState, error) {
	ctx, cancel := context.WithTimeout(parent, admissionQueryTimeout)
	defer cancel()
	var (
		st                  signingState
		parentID, foundID   sql.NullString
		parentReq           sql.NullBool
		required            bool
		sealedSecret, owner string
	)
	err := s.db.QueryRowContext(ctx,
		`SELECT ak.user_id, ak.name, ak.require_signed, ak.signing_secret, ak.parent_id, p.id, p.require_signed
		   FROM api_keys ak LEFT JOIN api_keys p ON p.id = ak.parent_id
		  WHERE ak.id = ?`, keyID).Scan(&owner, &st.name, &required, &sealedSecret, &parentID, &foundID, &parentReq)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("reading api key signing state: %w", err)
	}
	st.userID, st.required, st.sealedSecret = owner, required, sealedSecret
	if parentID.Valid && parentID.String != "" {
		st.parentID = parentID.String
		st.parentMissing = !foundID.Valid
	}
	st.parentRequired = parentReq.Valid && parentReq.Bool
	return &st, nil
}

// open decrypts a stored signing secret; an empty or undecryptable one fails closed.
func (s *requestSigner) open(sealed string) (string, error) {
	if s.enc == nil {
		return "", ErrSigningUnavailable
	}
	if sealed == "" {
		return "", errSigningSecretCorrupt
	}
	secret, err := s.enc.Decrypt(sealed)
	if err != nil {
		return "", fmt.Errorf("%w: %w", errSigningSecretCorrupt, err)
	}
	if secret == "" {
		return "", errSigningSecretCorrupt
	}
	return secret, nil
}

// verify checks the headers, the timestamp and the HMAC before reading a byte of the body,
// then compares the body against the hash the signature covers, and only then spends the
// nonce, so a request that fails any check never consumes one and an unsigned caller never
// makes the server buffer a body.
func (s *requestSigner) verify(r *http.Request, ledgerKey, secret string) error {
	sig := r.Header.Get(HeaderSignature)
	if sig == "" {
		return ErrSignatureRequired
	}
	nonce := r.Header.Get(HeaderNonce)
	if !validNonce(nonce) {
		return fmt.Errorf("%w: nonce must be 16 to 128 characters of A-Z, a-z, 0-9, _ or -", ErrSignatureMalformed)
	}
	rawTS := r.Header.Get(HeaderTimestamp)
	ts, err := checkTimestamp(rawTS, s.now().UTC())
	if err != nil {
		return err
	}
	bodyHash := r.Header.Get(HeaderContentSHA256)
	if bodyHash != UnsignedPayload && !validBodyHash(bodyHash) {
		return fmt.Errorf("%w: %s must be the body's hex SHA-256 or %s", ErrSignatureMalformed, HeaderContentSHA256, UnsignedPayload)
	}
	canonical, err := CanonicalString(SignedParts{
		KeyPrefix: bearerPrefix(r), Method: r.Method, Path: r.URL.EscapedPath(), RawQuery: r.URL.RawQuery,
		Timestamp: rawTS, Nonce: nonce, BodyHash: bodyHash,
	})
	if err != nil {
		return err
	}
	if err := verifySignature(secret, canonical, sig); err != nil {
		return err
	}
	if err := checkBody(r, bodyHash); err != nil {
		return err
	}
	return s.spendNonce(r.Context(), ledgerKey, nonce, ts)
}

// bearerPrefix is the key's public prefix, its first 12 characters (key_prefix without the
// trailing "..."). The middleware has already matched the whole key, so it is trustworthy.
func bearerPrefix(r *http.Request) string {
	token := strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
	if len(token) < keyPrefixLen {
		return token
	}
	return token[:keyPrefixLen]
}

// checkBody reads the body, up to the cap and pre-sized from Content-Length, compares its hash
// with the signed one and restores the bytes for the handler. UnsignedPayload is accepted
// only for a large or unsized upload of a type that cannot be a JSON command.
func checkBody(r *http.Request, signedHash string) error {
	if signedHash == UnsignedPayload {
		if !unsignedPayloadAllowed(r.Header.Get("Content-Type"), r.ContentLength) {
			return fmt.Errorf("%w: %s is only accepted for a multipart/form-data or application/octet-stream body over 8 MiB or of unknown length", ErrSignatureMalformed, UnsignedPayload)
		}
		return nil
	}
	if r.ContentLength > MaxSignedBody {
		return ErrSignatureBodyTooBig
	}
	var buf []byte
	if r.Body != nil && r.Body != http.NoBody {
		b := bytes.NewBuffer(make([]byte, 0, max(r.ContentLength, 0)+1))
		_, err := b.ReadFrom(io.LimitReader(r.Body, MaxSignedBody+1))
		if cerr := r.Body.Close(); cerr != nil {
			slog.Debug("api key signing: closing the original body failed", "error", cerr)
		}
		if err != nil {
			return fmt.Errorf("%w: reading the body failed", ErrSignatureMalformed)
		}
		if int64(b.Len()) > MaxSignedBody {
			return ErrSignatureBodyTooBig
		}
		buf = b.Bytes()
	}
	sum := sha256.Sum256(buf)
	if subtle.ConstantTimeCompare([]byte(hex.EncodeToString(sum[:])), []byte(strings.ToLower(signedHash))) != 1 {
		return fmt.Errorf("%w: the body does not match its signed hash", ErrSignatureInvalid)
	}
	r.Body = io.NopCloser(bytes.NewReader(buf))
	r.GetBody = func() (io.ReadCloser, error) { return io.NopCloser(bytes.NewReader(buf)), nil }
	r.ContentLength = int64(len(buf))
	return nil
}

// spendNonce records the nonce in the shared ledger until its timestamp leaves the window; a
// second use on any node of the cluster finds the row and is a replay. Whether this request
// inserted the row is read back by id, not from RowsAffected, which an ignored duplicate does
// not report the same way on every database (SQL Server's wrapper swallows the error).
func (s *requestSigner) spendNonce(parent context.Context, ledgerKey, nonce string, ts time.Time) error {
	ctx, cancel := context.WithTimeout(parent, admissionQueryTimeout)
	defer cancel()
	sum := sha256.Sum256([]byte(nonce))
	nonceHash := hex.EncodeToString(sum[:])
	now := s.now().UTC().Format(time.RFC3339)
	expires := ts.Add(SignatureWindow).UTC().Format(time.RFC3339)
	id := xid.New().String()
	if _, err := s.db.ExecContext(ctx,
		`INSERT OR IGNORE INTO api_key_signature_nonces (id, api_key_id, nonce_hash, expires_at, created_at, updated_at)
		 VALUES (?, ?, ?, ?, ?, ?)`,
		id, ledgerKey, nonceHash, expires, now, now); err != nil {
		return fmt.Errorf("recording signature nonce: %w", err)
	}
	var owner string
	if err := s.db.QueryRowContext(ctx,
		`SELECT id FROM api_key_signature_nonces WHERE api_key_id = ? AND nonce_hash = ?`, ledgerKey, nonceHash).Scan(&owner); err != nil {
		return fmt.Errorf("reading back signature nonce: %w", err)
	}
	if owner != id {
		return ErrSignatureReplayed
	}
	return nil
}

// refuse logs and audits a refusal by reason only: never the signature, nonce or secret.
func (s *requestSigner) refuse(r *http.Request, keyID string, st *signingState, err error) {
	reason := refusalReason(err)
	slog.Warn("api key refused: signed request check failed", "keyID", keyID, "reason", reason)
	if s.audit == nil || !s.throttle.allow(keyID+"|"+reason, s.now()) {
		return
	}
	s.audit.LogWithUser(r, st.userID, "", audit.Entry{
		Action:     "signature_refused",
		Severity:   "warning",
		EntityType: "api_key",
		EntityID:   keyID,
		EntityName: st.name,
		Details:    "reason=" + reason,
	})
}

// refusalReason names err for the audit row and the log.
func refusalReason(err error) string {
	switch {
	case errors.Is(err, ErrSignatureRequired):
		return "signature_required"
	case errors.Is(err, ErrSignatureStale):
		return "signature_stale"
	case errors.Is(err, ErrSignatureInvalid):
		return "signature_invalid"
	case errors.Is(err, ErrSignatureReplayed):
		return "signature_replayed"
	case errors.Is(err, ErrSignatureBodyTooBig):
		return "signature_body_too_large"
	default:
		return "signature_malformed"
	}
}

// signatureDenial maps a refusal to the 401 and i18n code the client receives. A ledger write
// that failed is not a refusal; Admission returns it as an error instead.
func signatureDenial(err error) *rbac.APIKeyDenial {
	code := ErrAPIKeySignatureMalformed
	switch {
	case errors.Is(err, ErrSignatureRequired):
		code = ErrAPIKeySignatureRequired
	case errors.Is(err, ErrSignatureStale):
		code = ErrAPIKeySignatureStale
	case errors.Is(err, ErrSignatureInvalid):
		code = ErrAPIKeySignatureInvalid
	case errors.Is(err, ErrSignatureReplayed):
		code = ErrAPIKeySignatureReplayed
	case errors.Is(err, ErrSignatureBodyTooBig):
		code = ErrAPIKeySignatureBodyTooLarge
	}
	return &rbac.APIKeyDenial{Status: http.StatusUnauthorized, Code: code, Outcome: apikeyusage.OutcomeSignatureInvalid}
}

// isRefusal reports whether err is a client-side signature failure rather than a server fault.
func isRefusal(err error) bool {
	for _, e := range []error{ErrSignatureRequired, ErrSignatureMalformed, ErrSignatureStale, ErrSignatureInvalid, ErrSignatureReplayed, ErrSignatureBodyTooBig} {
		if errors.Is(err, e) {
			return true
		}
	}
	return false
}

// refusalThrottle remembers when each key and reason was last audited.
type refusalThrottle struct {
	mu   sync.Mutex
	seen map[string]time.Time
}

// allow reports whether key may be audited at now, and if so records it.
func (t *refusalThrottle) allow(key string, now time.Time) bool {
	t.mu.Lock()
	defer t.mu.Unlock()
	if last, ok := t.seen[key]; ok && now.Sub(last) < refusalAuditEvery {
		return false
	}
	if len(t.seen) >= maxThrottleEntries {
		t.seen = map[string]time.Time{}
	}
	t.seen[key] = now
	return true
}

// PurgeSignatureNonces deletes ledger rows whose timestamp has left the window; a replay of
// one of them would be refused as stale anyway.
func (s *Service) PurgeSignatureNonces(ctx context.Context, now time.Time) (int64, error) {
	res, err := s.db.ExecContext(ctx, `DELETE FROM api_key_signature_nonces WHERE expires_at < ?`, now.UTC().Format(time.RFC3339))
	if err != nil {
		return 0, fmt.Errorf("purging signature nonces: %w", err)
	}
	return db.RowsAffected(res), nil
}
