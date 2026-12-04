// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package main

import (
	"context"
	"crypto/tls"
	"database/sql"
	"errors"
	"io/fs"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/therealmcsparrow/mcharbor/core/certgen"
	"github.com/therealmcsparrow/mcharbor/core/config"
	"github.com/therealmcsparrow/mcharbor/core/docker"
	coremw "github.com/therealmcsparrow/mcharbor/core/middleware"
	"github.com/therealmcsparrow/mcharbor/core/tlsconfig"
	pluginspkg "github.com/therealmcsparrow/mcharbor/modules/appstore/plugins"
	"github.com/therealmcsparrow/mcharbor/modules/settings"
	"github.com/therealmcsparrow/mcharbor/modules/system"
)

// serve puts r behind the TLS, redirect and plain listeners, waits for a signal or a
// self-restart request, shuts them down and returns the process exit code.
func (p *platform) serve(r chi.Router) int {
	cfg, logger, database := p.cfg, p.logger, p.database
	// Check TLS settings. The DB-stored setting overrides the
	// env-var default; an empty DB value (fresh install) falls back
	// to the cfg defaults so HTTPS is on by default.
	tlsEnabled := readSettingWithDefault(database, "tls_enabled", cfg.TLSEnabled)
	tlsForceHTTPS := readSettingWithDefault(database, "tls_force_https", cfg.TLSForceHTTPS)
	certPath := filepath.Join(cfg.DataDir, "tls", "cert.pem")
	keyPath := filepath.Join(cfg.DataDir, "tls", "key.pem")

	// Mint or renew the locally-issued certificate when TLS is enabled.
	// First-boot installs land on HTTPS without UI interaction; an
	// operator upload (writeTLSFiles) lands on the same path and is left
	// untouched by EnsureLeaf, which only replaces certificates the local
	// CA issued. The fingerprints are logged because `docker logs` is the
	// out-of-band channel an operator verifies the browser against.
	// An uploaded certificate is recorded in `settings`, and its presence is
	// the authoritative answer to "is the cert on disk McHarbor's to touch?".
	// certgen's own check reads the certificate's Organization, which an
	// operator's cert could coincidentally match.
	operatorCert := readSetting(database, "tls_cert") != ""
	if tlsEnabled && !operatorCert {
		tlsDir := filepath.Join(cfg.DataDir, "tls")
		// SELF_SIGNED_SAN_EXTRA is already folded in by
		// config.computeTLSSANs, which routes entries that parse as IPs
		// into IPAddresses instead of DNSNames — appending them again
		// here put every extra IP in DNSNames, where it never matches.
		hosts, ips := defaultCertSANs(cfg)
		genPath, genKey, genErr := certgen.EnsureLeaf(tlsDir, hosts, ips)
		if genErr != nil {
			if _, statErr := os.Stat(certPath); errors.Is(statErr, fs.ErrNotExist) {
				logger.Warn("certificate generation failed; falling back to HTTP", "error", genErr)
				tlsEnabled = false
			} else {
				logger.Warn("certificate renewal failed; serving the existing certificate", "error", genErr)
			}
		} else {
			certPath = genPath
			keyPath = genKey
			if fp, fpErr := tlsconfig.Fingerprint(certPath); fpErr == nil {
				logger.Info("TLS certificate ready", "cert", certPath, "sha256", fp)
			}
			if caFP, caErr := certgen.CAFingerprint(tlsDir); caErr == nil {
				logger.Info("local root CA ready; install it to trust this host",
					"ca", certgen.CACertPath(tlsDir), "sha256", caFP)
			}
		}
	}

	// Verify cert files exist when TLS is enabled
	_, certErr := os.Stat(certPath)
	_, keyErr := os.Stat(keyPath)
	certsExist := certErr == nil && keyErr == nil
	useTLS := tlsEnabled && certsExist

	// Defaults that are right for a LAN and wrong for a public host, said once
	// at boot with the env var that addresses each.
	postureFacts := config.PostureFacts{
		AuthDisabled: cfg.AuthDisable, TLSEnabled: useTLS, LocallyIssuedCert: useTLS && certgen.IsLocallyIssued(certPath),
		HSTSMaxAge: cfg.HSTSMaxAge, AllowedOrigins: cfg.AllowedOrigins, PluginRequireSignature: pluginspkg.RequireSignatureFromEnv(),
	}
	config.LogPosture(logger, config.PostureWarnings(postureFacts))
	// Settings → System shows the same findings, from these same facts.
	settings.RecordPosture(postureFacts)

	// Apply ForceHTTPS middleware if enabled
	var httpHandler http.Handler = r
	if tlsForceHTTPS && useTLS {
		httpHandler = coremw.ForceHTTPS(logger, cfg.Addr())(r)
		logger.Info("force HTTPS redirect enabled")
	}
	httpHandler = coremw.ForwardedHeaderWarning(logger, len(cfg.TrustedProxyCIDRs) > 0)(httpHandler)

	// Create HTTP server. When TLS is on, populate TLSConfig from
	// the centralized tlsconfig helper so MinVersion, AEAD cipher
	// ordering, and curve preferences are applied uniformly across
	// the main, redirect, and transfer listeners (Phase 2 hardening;
	// same helper used by the cert reload watcher in Phase 7).
	srv := &http.Server{
		Addr:         cfg.Addr(),
		Handler:      httpHandler,
		ReadTimeout:  30 * time.Second,
		WriteTimeout: 120 * time.Second,
		IdleTimeout:  60 * time.Second,
	}

	// Phase 7 default-HTTPS: the cert reload watcher owns the
	// *tls.Config. Constructing it before `srv.TLSConfig` is set
	// lets us hot-swap the in-memory config (cert upload, regenerate
	// button) without restarting the listener. Stored in tlsHolder,
	// which support reads at request time.
	var certReloader *tlsconfig.Reloader
	if useTLS {
		certReloader = tlsconfig.NewReloader(certPath, keyPath, uint16(cfg.TLSMinVersion))
		if _, reloadErr := certReloader.Reload(); reloadErr != nil {
			logger.Warn("initial tls config build failed; falling back to HTTP", "error", reloadErr)
			useTLS = false
		} else {
			srv.TLSConfig = certReloader.Current().(*tls.Config)
			p.tlsHolder.Store(certReloader)
		}
	}

	// Build a recovery HTTP listener (default :8080) that only
	// serves ForceHTTPS redirects. Operators who fat-fingered the cert
	// upload can hit this plain-HTTP endpoint and bounce to HTTPS to
	// recover; the same handler therefore also serves /api/health
	// over plain HTTP so external healthchecks and load balancers keep
	// working regardless of TLS state.
	//
	// `cfg.Addr()` is the main HTTPS listener's host:port, so the
	// redirect points the user at the correct destination regardless
	// of the bind addresses (which may differ between the recovery
	// listener and the production one).
	redirectSrv := &http.Server{
		Addr:         cfg.HTTPRedirectAddr,
		Handler:      coremw.ForceHTTPS(logger, cfg.Addr())(r),
		ReadTimeout:  30 * time.Second,
		WriteTimeout: 30 * time.Second,
		IdleTimeout:  60 * time.Second,
	}

	// Optional second main listener that serves the full app over
	// plain HTTP on a separate port. Independent of the main TLS
	// listener on cfg.Port — both can run side by side so the UI is
	// reachable on HTTP and HTTPS at the same time. Set
	// HTTP_LISTEN_ADDR=":8705" (or any free port) to enable.
	var httpMainSrv *http.Server
	if cfg.HTTPListenAddr != "" {
		httpMainSrv = &http.Server{
			Addr:         cfg.HTTPListenAddr,
			Handler:      r,
			ReadTimeout:  30 * time.Second,
			WriteTimeout: 120 * time.Second,
			IdleTimeout:  60 * time.Second,
		}
	}

	// Graceful shutdown
	done := make(chan os.Signal, 1)
	signal.Notify(done, os.Interrupt, syscall.SIGTERM)

	go func() {
		if useTLS {
			logger.Info("server listening with TLS", "addr", cfg.Addr(), "min_version", cfg.TLSMinVersion)
			if err := srv.ListenAndServeTLS(certPath, keyPath); err != nil && err != http.ErrServerClosed {
				logger.Error("tls server error", "error", err)
				os.Exit(1)
			}
		} else {
			if tlsEnabled && !certsExist {
				logger.Warn("TLS enabled but certificate files not found, falling back to HTTP", "certPath", certPath)
			}
			logger.Info("server listening", "addr", cfg.Addr())
			if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
				logger.Error("server error", "error", err)
				os.Exit(1)
			}
		}
	}()

	if cfg.HTTPRedirectAddr != "" {
		go func() {
			logger.Info("http redirect listener", "addr", cfg.HTTPRedirectAddr)
			if err := redirectSrv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
				logger.Error("http redirect listener error", "error", err)
			}
		}()
	}

	if httpMainSrv != nil {
		go func() {
			logger.Info("plain http main listener", "addr", cfg.HTTPListenAddr)
			if err := httpMainSrv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
				logger.Error("plain http main listener error", "error", err)
			}
		}()
	}

	// Phase 7 default-HTTPS: cert reload watcher. Polls
	// $DATA_DIR/tls/cert.pem SHA-256 every 30s; when the
	// fingerprint changes (admin upload, regenerate button,
	// first-boot generation), the in-memory TLSConfig is
	// atomically swapped on every server so concurrent
	// handshakes never observe a half-loaded cert.
	if certReloader != nil {
		renewHosts, renewIPs := defaultCertSANs(cfg)
		renewDir := filepath.Join(cfg.DataDir, "tls")
		if operatorCert {
			// Renewal is McHarbor's job only for certificates McHarbor issued.
			renewDir = ""
		}
		go runCertReloadWatcher(certReloader, srv, logger, renewDir, renewHosts, renewIPs)
	}

	select {
	case sig := <-done:
		logger.Info("shutting down...", "signal", sig.String())
	case <-p.restartRequested:
		logger.Info("shutting down for a self-restart...", "exit_code", system.SelfRestartExitCode)
	}

	ctx, cancel := context.WithTimeout(context.Background(), docker.CallTimeout)
	defer cancel()

	if err := srv.Shutdown(ctx); err != nil {
		logger.Error("server shutdown error", "error", err)
	}
	if cfg.HTTPRedirectAddr != "" {
		if err := redirectSrv.Shutdown(ctx); err != nil {
			logger.Error("http redirect listener shutdown error", "error", err)
		}
	}
	if httpMainSrv != nil {
		if err := httpMainSrv.Shutdown(ctx); err != nil {
			logger.Error("plain http main listener shutdown error", "error", err)
		}
	}

	logger.Info("server stopped")
	if p.selfRestart.Load() {
		return system.SelfRestartExitCode
	}
	return 0
}

// runCertReloadWatcher polls the on-disk cert's SHA-256 every
// 30 seconds. When the fingerprint changes, it asks the Reloader to
// rebuild the *tls.Config and atomically swaps `srv.TLSConfig` so
// subsequent TLS handshakes present the new cert. Existing
// in-flight handshakes complete with the previous config — Go's
// http.Server reads TLSConfig once per handshake.
//
// The watcher runs until the process exits. Errors are logged at
// warn level and never abort the loop, so a transient stat error
// doesn't disable cert rotation forever.
//
// `interval` is the poll cadence. 30s is the sweet spot between
// "operator sees the change promptly after upload" and "don't burn CPU
// every second for nothing". The actual fingerprint comparison is
// cheap (two hex strings).
func runCertReloadWatcher(reloader *tlsconfig.Reloader, srv *http.Server, logger *slog.Logger, tlsDir string, hosts []string, ips []net.IP) {
	const interval = 30 * time.Second
	// One renewal check an hour. The leaf is valid for 90 days and is
	// reissued 30 days out, so the window is enormous compared with the
	// cadence; checking more often only burns a parse per tick.
	const renewEvery = 120

	// Seed with whatever the Reloader currently holds — first poll
	// is a no-op unless something changed during boot.
	last := reloader.CertFingerprint()

	ticker := time.NewTicker(interval)
	defer ticker.Stop()

	logger.Info("cert reload watcher started", "interval", interval.String())

	ticks := 0
	for range ticker.C {
		ticks++
		if tlsDir != "" && ticks%renewEvery == 0 {
			// Reissue rather than wait for expiry. A failure here is not
			// fatal: the current leaf still has a month of validity, and
			// the next hourly pass tries again.
			due, renewErr := certgen.NeedsRenewal(reloader.CertPath())
			if renewErr != nil {
				logger.Warn("cert reload watcher: renewal check failed", "error", renewErr)
			} else if due {
				if _, _, issueErr := certgen.IssueLeaf(tlsDir, hosts, ips); issueErr != nil {
					logger.Warn("cert reload watcher: leaf renewal failed", "error", issueErr)
				} else {
					logger.Info("cert reload watcher: leaf renewed")
				}
			}
		}

		current, err := reloader.OnDiskFingerprint()
		if err != nil {
			logger.Warn("cert reload watcher: failed to fingerprint on-disk cert", "error", err)
			continue
		}
		if current == "" || current == last {
			continue
		}

		fp, err := reloader.Reload()
		if err != nil {
			logger.Warn("cert reload watcher: reload failed", "error", err)
			continue
		}
		if fp == "" {
			continue
		}

		// Atomically swap the server's TLSConfig. The Reloader's
		// own mutex guards the cached *tls.Config; here we just
		// publish the new pointer under srv's own internal lock
		// by re-assigning TLSConfig (which is a *tls.Config
		// pointer field — assigning the new value is itself the
		// atomic publication we want for subsequent reads by
		// the http.Server handshake path).
		if cfg := reloader.Current(); cfg != nil {
			srv.TLSConfig = cfg.(*tls.Config)
			logger.Info("cert reload watcher: TLS certificate reloaded", "fingerprint", fp)
		}
		last = fp
	}
}

// readSetting reads a single setting value from the DB, returning "" on error.
func readSetting(database *sql.DB, key string) string {
	var val string
	err := database.QueryRowContext(context.Background(), "SELECT value FROM settings WHERE key = ?", key).Scan(&val)
	if err != nil {
		return ""
	}
	return val
}

// readSettingWithDefault returns the DB value when present, falling
// back to the supplied bool default. Used to flip the DB-stored
// setting on top of the env-driven cfg default without losing the
// opt-in/opt-out escape hatch.
func readSettingWithDefault(database *sql.DB, key string, def bool) bool {
	val := readSetting(database, key)
	if val == "" {
		return def
	}
	return val == "true"
}

// defaultCertSANs returns the hostnames and IPs the auto-generated
// self-signed cert should advertise. The list itself is computed once in
// config.computeTLSSANs so this path and Settings -> "regenerate
// self-signed" cannot drift: localhost, the OS hostname and
// host.docker.internal as DNS names; 127.0.0.1, ::1 and every address
// bound to a live non-loopback adapter as IPs, so the cert is valid when
// McHarbor is opened from another machine on the LAN and not only from
// the box it runs on.
func defaultCertSANs(cfg *config.Config) ([]string, []net.IP) {
	hosts := append([]string(nil), cfg.TLSSANHosts...)
	ips := make([]net.IP, 0, len(cfg.TLSSANIPs))
	for _, raw := range cfg.TLSSANIPs {
		if ip := net.ParseIP(raw); ip != nil {
			ips = append(ips, ip)
		}
	}
	return hosts, ips
}
