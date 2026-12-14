// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package license

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"math/big"
	"strings"
	"time"

	"github.com/rs/xid"

	"github.com/therealmcsparrow/mcharbor/core/db"

	"github.com/therealmcsparrow/mcharbor/modules/license/licenseclient"
)

// Settings the install ping keeps. All live in the settings table under the license category.
const (
	// settingInstallPing is the operator's opt-out: "false", "0", "off" or "no" sends nothing.
	// Absent means on. The MCHARBOR_INSTALL_PING environment variable is the other switch;
	// either one turns the ping off.
	settingInstallPing = "license.install_ping"
	// settingInstallPingID is the random id the licence server counts this install by. It is a
	// UUID v4 minted once, unrelated to the licence instance id, the hostname and the machine
	// id, so it cannot be joined to any of them.
	settingInstallPingID = "license.install_ping_id"
	// settingInstallPingNext is when the next ping is due, so a restart does not ping again.
	settingInstallPingNext = "license.install_ping_next"
)

const (
	pingInterval = 24 * time.Hour
	// pingJitter spreads installs over a few hours so they do not all arrive in the same minute.
	pingJitter = 4 * time.Hour
	// pingRetry is the wait after a failure: the next cycle, not a retry storm.
	pingRetry = 3 * time.Hour
	// PingTick is how often the job wakes up to ask whether a ping is due.
	PingTick = time.Hour
)

// SetInstallPing applies the MCHARBOR_INSTALL_PING environment switch.
func (s *Service) SetInstallPing(enabled bool) { s.pingEnvOff = !enabled }

func (s *Service) installPingEnabled(ctx context.Context) bool {
	if s.pingEnvOff {
		return false
	}
	switch strings.ToLower(s.setting(ctx, settingInstallPing, "true")) {
	case "false", "0", "off", "no":
		return false
	}
	return true
}

// InstallPing is a coordinator job body. It tells the licence server this install exists, only
// while no licence key is configured, and says nothing about any failure to anyone: an
// unreachable server, a 429 or a 5xx is simply tried again later.
func (s *Service) InstallPing(ctx context.Context) {
	if err := s.pingOnce(ctx); err != nil {
		s.logger.Debug("licence: install ping not sent", "error", err)
	}
}

func (s *Service) pingOnce(ctx context.Context) error {
	if !s.installPingEnabled(ctx) {
		return nil
	}
	client := s.client(ctx)
	if !client.Configured() {
		return nil
	}

	// A keyed install is covered by the licence check-in; do not also ping.
	var keyed int
	if err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM licenses WHERE active = 1`).Scan(&keyed); err != nil {
		return fmt.Errorf("checking for a licence key: %w", err)
	}
	if keyed > 0 {
		return nil
	}

	if next, err := time.Parse(time.RFC3339, s.setting(ctx, settingInstallPingNext, "")); err == nil && time.Now().Before(next) {
		return nil
	}

	id, err := s.InstallPingID(ctx)
	if err != nil {
		return err
	}
	err = client.Ping(ctx, licenseclient.PingRequest{
		InstallID:    id,
		InstanceType: licenseclient.InstanceServer,
		Version:      s.version,
		Build:        s.build,
	})
	wait := pingInterval + randomUpTo(pingJitter)
	if err != nil {
		wait = pingRetry
	}
	if werr := s.putSetting(ctx, settingInstallPingNext, time.Now().Add(wait).UTC().Format(time.RFC3339)); werr != nil && err == nil {
		err = werr
	}
	return err
}

// InstallPingID returns this install's random ping id, minting it on first use. Safe to call from
// every node: the insert is conditional, and the value that won is read back.
func (s *Service) InstallPingID(ctx context.Context) (string, error) {
	if id := s.setting(ctx, settingInstallPingID, ""); id != "" {
		return id, nil
	}
	id, err := newUUIDv4()
	if err != nil {
		return "", err
	}
	now := time.Now().UTC().Format(time.RFC3339)
	if _, err := s.db.ExecContext(ctx,
		`INSERT INTO settings (id, category, key, value, created_at, updated_at)
		 SELECT ?, 'license', ?, ?, ?, ?
		 WHERE NOT EXISTS (SELECT 1 FROM settings WHERE key = ?)`,
		xid.New().String(), settingInstallPingID, id, now, now, settingInstallPingID,
	); err != nil {
		return "", fmt.Errorf("storing install ping id: %w", err)
	}
	if stored := s.setting(ctx, settingInstallPingID, ""); stored != "" {
		return stored, nil
	}
	return "", errors.New("install ping id not stored")
}

// putSetting upserts one license setting.
func (s *Service) putSetting(ctx context.Context, key, value string) error {
	now := time.Now().UTC().Format(time.RFC3339)
	res, err := s.db.ExecContext(ctx, `UPDATE settings SET value = ?, updated_at = ? WHERE key = ?`, value, now, key)
	if err != nil {
		return err
	}
	if db.RowsAffected(res) > 0 {
		return nil
	}
	_, err = s.db.ExecContext(ctx,
		`INSERT INTO settings (id, category, key, value, created_at, updated_at) VALUES (?, 'license', ?, ?, ?, ?)`,
		xid.New().String(), key, value, now, now)
	return err
}

// newUUIDv4 returns a random RFC 4122 version 4 UUID.
func newUUIDv4() (string, error) {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", fmt.Errorf("generating install ping id: %w", err)
	}
	b[6] = (b[6] & 0x0f) | 0x40
	b[8] = (b[8] & 0x3f) | 0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:]), nil
}

func randomUpTo(limit time.Duration) time.Duration {
	n, err := rand.Int(rand.Reader, big.NewInt(int64(limit)))
	if err != nil {
		return 0
	}
	return time.Duration(n.Int64())
}

// SetBuild sets the release build stamp sent beside the version in the install
// ping and the licence check and activate calls.
func (s *Service) SetBuild(build string) { s.build = build }
