// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package encryptionkeys

import (
	"context"
	"database/sql"
	"encoding/base64"
	"errors"
	"fmt"
	"os"
	"slices"
	"strings"

	"github.com/therealmcsparrow/mcharbor/core/contracts/fingerprints"
	"github.com/therealmcsparrow/mcharbor/core/db"
	"github.com/therealmcsparrow/mcharbor/core/dbconfig"
	"github.com/therealmcsparrow/mcharbor/core/encryption"
	"github.com/therealmcsparrow/mcharbor/core/plugincaps"
)

// EnvPreviousKey names the master key an instance ran with before ENCRYPTION_KEY was changed; it is
// read here rather than in core/config, which plugins link against.
const EnvPreviousKey = "ENCRYPTION_KEY_PREVIOUS"

// EnvPreviousKeyFile is EnvPreviousKey read from a file (a Docker secret), like ENCRYPTION_KEY_FILE.
const EnvPreviousKeyFile = "ENCRYPTION_KEY_PREVIOUS_FILE"

// previousKeyLength is the AES-256 master key size, the same as ENCRYPTION_KEY's.
const previousKeyLength = 32

// ErrMasterKeyMismatch means the stored ring opens with neither the configured master key nor the
// configured previous one; boot refuses, since starting would make every secret unreadable.
var ErrMasterKeyMismatch = errors.New("the encryption key ring opens with neither ENCRYPTION_KEY (or ENCRYPTION_KEY_FILE) " +
	"nor ENCRYPTION_KEY_PREVIOUS (or ENCRYPTION_KEY_PREVIOUS_FILE); set ENCRYPTION_KEY to the current master key " +
	"and, after changing it, ENCRYPTION_KEY_PREVIOUS to the master key the instance ran with before")

// ErrPreviousKeyInvalid means ENCRYPTION_KEY_PREVIOUS or its _FILE was set but unusable; the value is
// never quoted, since it is key material.
var ErrPreviousKeyInvalid = errors.New("ENCRYPTION_KEY_PREVIOUS is not usable")

// PreviousMasterFromEnv returns the previous master key, or nil when none is configured. Like
// core/config for ENCRYPTION_KEY, it refuses the variable set both ways and an empty or missing file.
func PreviousMasterFromEnv() ([]byte, error) {
	value, path := os.Getenv(EnvPreviousKey), strings.TrimSpace(os.Getenv(EnvPreviousKeyFile))
	if path != "" {
		if strings.TrimSpace(value) != "" {
			return nil, fmt.Errorf("%w: %s and %s are both set, keep one", ErrPreviousKeyInvalid, EnvPreviousKey, EnvPreviousKeyFile)
		}
		raw, err := os.ReadFile(path)
		if err != nil {
			return nil, fmt.Errorf("%w: reading %s: %w", ErrPreviousKeyInvalid, EnvPreviousKeyFile, err)
		}
		value = string(raw)
		clear(raw)
		if strings.TrimSpace(value) == "" {
			return nil, fmt.Errorf("%w: %s names an empty file", ErrPreviousKeyInvalid, EnvPreviousKeyFile)
		}
	}
	value = strings.TrimSpace(value)
	if value == "" {
		return nil, nil
	}
	key, err := base64.StdEncoding.DecodeString(value)
	if err != nil {
		return nil, fmt.Errorf("%w: not base64", ErrPreviousKeyInvalid)
	}
	if len(key) != previousKeyLength {
		clear(key)
		return nil, fmt.Errorf("%w: must decode to %d bytes, got %d", ErrPreviousKeyInvalid, previousKeyLength, len(key))
	}
	return key, nil
}

// previousFromEnv reports whether the operator configured a previous master, rather than McHarbor keeping one.
func previousFromEnv() bool {
	return strings.TrimSpace(os.Getenv(EnvPreviousKey)) != "" || strings.TrimSpace(os.Getenv(EnvPreviousKeyFile)) != ""
}

// rewrapFromPrevious re-wraps the rows of keys that only the previous master opens and loads the
// ring; with no previous master, or one that does not open them, it refuses with ErrMasterKeyMismatch.
func (r *Reloader) rewrapFromPrevious(ctx context.Context, keys []encryption.WrappedKey) error {
	if !r.enc.HasPreviousMaster() {
		return fmt.Errorf("%w: %w", ErrKeyRing, ErrMasterKeyMismatch)
	}
	changed, err := r.enc.RewrapFromPrevious(keys)
	if errors.Is(err, encryption.ErrUnwrap) {
		return fmt.Errorf("%w: %w", ErrKeyRing, ErrMasterKeyMismatch)
	}
	if err != nil {
		return fmt.Errorf("%w: %w", ErrKeyRing, err)
	}
	old := make(map[string]string, len(keys))
	for _, k := range keys {
		old[k.Kid] = k.Wrapped
	}
	err = r.store.RewrapKeys(ctx, old, changed)
	if err != nil && !errors.Is(err, ErrRewrapRace) {
		return fmt.Errorf("%w: %w", ErrKeyRing, err)
	}
	// On a race another node re-wrapped first; its rows are what we load.
	stored, kerr := r.store.Keys(ctx)
	if kerr != nil {
		return fmt.Errorf("%w: %w", ErrKeyRing, kerr)
	}
	if lerr := r.enc.LoadRing(stored); lerr != nil {
		return fmt.Errorf("%w: %w", ErrKeyRing, lerr)
	}
	if err == nil {
		r.stateMu.Lock()
		r.rewrapped += len(changed)
		r.pending.Rewrapped += len(changed)
		r.stateMu.Unlock()
		r.logger.Warn("encryption key ring re-wrapped with the new master key; keep ENCRYPTION_KEY_PREVIOUS set until the status page says it can go",
			"keys", len(changed))
	}
	return nil
}

// MasterRewrapped is how many ring keys this boot re-wrapped from the previous master; non-zero
// means a master change just took effect, so the module audits it and starts a sweep.
func (r *Reloader) MasterRewrapped() int {
	r.stateMu.Lock()
	defer r.stateMu.Unlock()
	return r.rewrapped
}

// MasterChange is a master key change this node noticed and has not yet audited and swept: a ring
// re-wrapped from the previous master, or a first ring created while a previous master was set.
type MasterChange struct {
	Rewrapped int
	FirstRing bool
}

// TakeMasterChange returns the pending master change and clears it, so each change is audited and
// swept once; ok is false when there is none.
func (r *Reloader) TakeMasterChange() (MasterChange, bool) {
	r.stateMu.Lock()
	defer r.stateMu.Unlock()
	mc := r.pending
	r.pending = MasterChange{}
	return mc, mc.Rewrapped > 0 || mc.FirstRing
}

// startMasterChangeRun starts the sweep that moves old-master v1 values under the ring; a run
// already in progress covers them too, so ErrRunActive is not a failure.
func startMasterChangeRun(ctx context.Context, w *Rekeyer) error {
	if w == nil {
		return nil
	}
	if _, err := w.StartRun(ctx, ReasonMasterChange); err != nil && !errors.Is(err, ErrRunActive) {
		return err
	}
	return nil
}

// Reasons PreviousMasterNeeded gives; fixed keys the status page translates.
const (
	// ReasonPreviousV1Values means a v1 value somewhere opens only with the previous master.
	ReasonPreviousV1Values = "v1_values"
	// ReasonPreviousFingerprints means a fingerprint is not yet on the ring HMAC key.
	ReasonPreviousFingerprints = "legacy_fingerprints"
	// ReasonPreviousDBConfig means database.json is still sealed under the previous master.
	ReasonPreviousDBConfig = "database_config"
	// ReasonPreviousKeyRing means a stored ring row does not unwrap with the current master.
	ReasonPreviousKeyRing = "key_ring"
)

// FingerprintCounter counts fingerprints not yet on the ring key, by column; the agent and SCIM
// modules register theirs through the fingerprints contract, so no module imports another.
type FingerprintCounter = fingerprints.Counter

// MasterStatus answers whether ENCRYPTION_KEY_PREVIOUS may be removed after a master change.
type MasterStatus struct {
	db           *sql.DB
	enc          *encryption.Service
	dataDir      string
	fingerprints []FingerprintCounter
}

// NewMasterStatus returns a MasterStatus over database, with dataDir holding database.json and
// counters reporting legacy fingerprints (any count keeps the previous master needed).
func NewMasterStatus(database *sql.DB, enc *encryption.Service, dataDir string, counters ...FingerprintCounter) *MasterStatus {
	return &MasterStatus{db: database, enc: enc, dataDir: dataDir, fingerprints: counters}
}

// PreviousMasterNeeded reports whether anything may still need the previous master and why: a ring row
// or v1 value the current master does not open, a legacy fingerprint, or database.json sealed under it.
// With no previous master configured it is false.
func (m *MasterStatus) PreviousMasterNeeded(ctx context.Context) (bool, []string, error) {
	report, err := m.PreviousMasterReport(ctx)
	if err != nil {
		return false, nil, err
	}
	return report.Needed, report.Reasons, nil
}

// PreviousReport is PreviousMasterNeeded's answer plus, for the v1_values reason, the first
// table.column found holding a value only the previous master opens, so the operator knows where.
type PreviousReport struct {
	Needed         bool
	Reasons        []string
	BlockingColumn string
}

// PreviousMasterReport is PreviousMasterNeeded with the first blocking column named.
func (m *MasterStatus) PreviousMasterReport(ctx context.Context) (PreviousReport, error) {
	if m.enc == nil || !m.enc.HasPreviousMaster() {
		return PreviousReport{}, nil
	}
	var report PreviousReport
	keys, err := NewStore(m.db).Keys(ctx)
	if err != nil {
		return PreviousReport{}, err
	}
	if m.enc.KeysNotOnCurrentMaster(keys) > 0 {
		report.Reasons = append(report.Reasons, ReasonPreviousKeyRing)
	}
	column, err := m.firstPreviousV1Column(ctx)
	if err != nil {
		return PreviousReport{}, err
	}
	if column != "" {
		report.Reasons = append(report.Reasons, ReasonPreviousV1Values)
		report.BlockingColumn = column
	}
	for _, count := range m.fingerprints {
		counts, err := count(ctx)
		if err != nil {
			return PreviousReport{}, err
		}
		if sumCounts(counts) > 0 {
			report.Reasons = append(report.Reasons, ReasonPreviousFingerprints)
			break
		}
	}
	sealed, err := dbconfig.SealedWithPrevious(m.dataDir, m.enc)
	if err != nil {
		return PreviousReport{}, err
	}
	if sealed {
		report.Reasons = append(report.Reasons, ReasonPreviousDBConfig)
	}
	report.Needed = len(report.Reasons) > 0
	return report, nil
}

func sumCounts(counts map[string]int) int {
	n := 0
	for _, c := range counts {
		n += c
	}
	return n
}

// v1Marker starts every v1 value, whole or embedded in a larger cell.
const v1Marker = "enc:v1:"

// firstPreviousV1Column names the first registered, discovered or skipped column holding a v1 value,
// whole or embedded, that the current master does not open, or "" when there is none.
func (m *MasterStatus) firstPreviousV1Column(ctx context.Context) (string, error) {
	driver := driverOf()
	rules, err := existingRules(ctx, m.db, driver, Registry())
	if err != nil {
		return "", err
	}
	disc, err := DiscoverPluginRules(ctx, m.db, driver, Registry(), plugincaps.Default.EncryptedColumns())
	if err != nil {
		return "", err
	}
	cols := slices.Concat(rules, disc.Rules)
	for _, s := range disc.Skipped {
		for _, c := range s.Columns {
			cols = append(cols, Rule{Table: s.Table, Value: c})
		}
	}
	// bounded by the registry and the discovered plugin columns
	for _, r := range cols {
		found, err := m.columnNeedsPrevious(ctx, driver, r)
		if err != nil {
			if ctx.Err() != nil {
				return "", ctx.Err()
			}
			// Fail safe: a column that cannot be scanned may hold an old-master value.
			return r.Name(), nil
		}
		if found {
			return r.Name(), nil
		}
	}
	// A table whose columns could not be read cannot be shown free of old-master values.
	for _, u := range disc.Unreadable {
		if !slices.ContainsFunc(disc.Skipped, func(s SkippedTable) bool { return s.Table == u.Table }) {
			return u.Table + "." + unreadableColumn, nil
		}
	}
	return "", nil
}

// columnNeedsPrevious scans one column's v1-bearing cells for a value only the previous master opens.
func (m *MasterStatus) columnNeedsPrevious(ctx context.Context, driver db.Driver, r Rule) (bool, error) {
	col := db.QuoteIdent(driver, r.Value)
	// No LIMIT: the answer must cover every v1 cell; the scan stops at the first old-master value.
	rows, err := m.db.QueryContext(ctx, `SELECT `+col+` FROM `+db.QuoteIdent(driver, r.Table)+` WHERE `+col+` LIKE ?`, "%"+v1Marker+"%")
	if err != nil {
		return false, err
	}
	defer func() { db.CloseRows(rows) }()
	for rows.Next() {
		var cell sql.NullString
		if err := rows.Scan(&cell); err != nil {
			return false, err
		}
		if m.cellNeedsPrevious(cell.String) {
			return true, nil
		}
	}
	return false, rows.Err()
}

// cellNeedsPrevious checks every v1 value in text, whole or embedded (a JSON map, identity config's
// doubled `enc:v1:` wrapper), so a value the sweep cannot move still holds the previous master. It
// fails safe: a v1 value the current master does not open, unreadable ones included, counts.
func (m *MasterStatus) cellNeedsPrevious(text string) bool {
	// JSON may escape "/" as `\/`, which would cut a base64 body short.
	rest := strings.ReplaceAll(text, `\/`, "/")
	for {
		i := strings.Index(rest, v1Marker)
		if i < 0 {
			return false
		}
		body := rest[i+len(v1Marker):]
		rest = body
		if strings.HasPrefix(body, "enc:v") {
			// Identity config's wrapper: the sealed value follows and is checked on the next pass.
			continue
		}
		end := strings.IndexFunc(body, func(c rune) bool { return !isBase64Rune(c) })
		if end < 0 {
			end = len(body)
		}
		if !m.enc.V1OpensWithCurrentMaster(v1Marker + body[:end]) {
			return true
		}
	}
}

func isBase64Rune(c rune) bool {
	return c >= 'A' && c <= 'Z' || c >= 'a' && c <= 'z' || c >= '0' && c <= '9' || c == '+' || c == '/' || c == '='
}
