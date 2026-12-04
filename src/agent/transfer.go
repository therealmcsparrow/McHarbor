// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package main

import (
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/therealmcsparrow/mcharbor-agent/internal/errlog"
)

const transferReceiverTTL = 30 * time.Minute
const (
	transferKindImage   = "image"
	transferKindArchive = "archive"
	transferKindProbe   = "probe"
)

type transferReceiver struct {
	token       string
	kind        string
	containerID string
	targetPath  string
	expiresAt   time.Time
}

type transferReceiverAuthCheck struct {
	allowed       bool
	existed       bool
	expired       bool
	kindMatched   bool
	bearerPresent bool
	tokenMatched  bool
	receiverKind  string
}

type transferReporter func(WSMessage)

// transferIdleTimeout closes a kept-alive connection nobody is using, the same 60s the McHarbor
// servers use; without it an idle peer holds a socket on the agent host forever.
const transferIdleTimeout = 60 * time.Second

// TransferServer receives one-use direct uploads from peer agents.
type TransferServer struct {
	listen       string
	advertiseURL string
	candidates   []string
	port         int
	agentMarker  string
	proxy        *Proxy
	logger       *slog.Logger
	server       *http.Server
	receivers    map[string]transferReceiver
	reporter     transferReporter
	mu           sync.Mutex
	reporterMu   sync.Mutex
}

// NewTransferServer builds the direct-transfer receiver.
//
// Only a blank listen address disables it. An operator who sets no advertise URL
// gets one derived from the host's own interfaces, so agent-to-agent transfer
// works with no configuration on the common topologies. An explicit advertise
// URL still wins outright, because the operator knows about port forwarding and
// reverse proxies that no amount of interface enumeration can discover.
func NewTransferServer(listen, advertiseURL, agentToken string, proxy *Proxy, logger *slog.Logger) *TransferServer {
	listen = strings.TrimSpace(listen)
	advertiseURL = strings.TrimRight(strings.TrimSpace(advertiseURL), "/")
	if listen == "" {
		return nil
	}

	candidates := make([]string, 0, 4)
	if advertiseURL != "" {
		candidates = append(candidates, advertiseURL)
	}
	// Local candidates come after any explicit URL but before the reflexive
	// candidate the server appends. Two agents behind the same router reach
	// each other on a LAN address; most consumer routers will not hairpin the
	// public one, so trying local first avoids a guaranteed failed probe.
	for _, candidate := range deriveLocalCandidates(listen) {
		if candidate != advertiseURL {
			candidates = append(candidates, candidate)
		}
	}

	primary := advertiseURL
	if primary == "" && len(candidates) > 0 {
		primary = candidates[0]
	}

	return &TransferServer{
		listen:       listen,
		advertiseURL: primary,
		candidates:   candidates,
		port:         transferPortFromListen(listen),
		agentMarker:  shortTokenFingerprint(agentToken),
		proxy:        proxy,
		logger:       logger,
		receivers:    make(map[string]transferReceiver),
	}
}

func (s *TransferServer) Start(ctx context.Context) error {
	if s == nil {
		return nil
	}
	mux := http.NewServeMux()
	mux.HandleFunc("/api/transfer/image/", s.handleImageUpload)
	mux.HandleFunc("/api/transfer/archive/", s.handleArchiveUpload)
	mux.HandleFunc("/api/transfer/probe/", s.handleProbeUpload)
	s.server = &http.Server{
		Handler:           mux,
		ReadHeaderTimeout: 15 * time.Second,
		IdleTimeout:       transferIdleTimeout,
	}
	var listenConfig net.ListenConfig
	listener, err := listenConfig.Listen(ctx, "tcp", s.listen)
	if err != nil {
		return fmt.Errorf("listening for direct transfers: %w", err)
	}
	go func() {
		<-ctx.Done()
		shutdownCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
		defer cancel()
		if err := s.server.Shutdown(shutdownCtx); err != nil {
			s.logger.Warn("direct transfer server shutdown failed", "error", err)
		}
	}()
	go func() {
		s.logger.Info("direct transfer receiver listening", "listen", s.listen)
		if err := s.server.Serve(listener); err != nil && err != http.ErrServerClosed {
			s.logger.Error("direct transfer receiver stopped", "error", err)
		}
	}()
	return nil
}

func (s *TransferServer) AdvertiseURL() string {
	if s == nil {
		return ""
	}
	return s.advertiseURL
}

// Candidates returns every base URL a peer agent may try, in preference order.
func (s *TransferServer) Candidates() []string {
	if s == nil {
		return nil
	}
	out := make([]string, len(s.candidates))
	copy(out, s.candidates)
	return out
}

// Port returns the listening port, which the server uses to build the
// reflexive candidate from the address it observed the agent connect from.
func (s *TransferServer) Port() int {
	if s == nil {
		return 0
	}
	return s.port
}

func (s *TransferServer) SetReporter(reporter transferReporter) {
	if s == nil {
		return
	}
	s.reporterMu.Lock()
	s.reporter = reporter
	s.reporterMu.Unlock()
}

func (s *TransferServer) Prepare(transferID, token string) (string, *TransferReceiverMarker, error) {
	return s.prepareReceiver(transferID, token, transferKindImage, "/api/transfer/image/", "", "")
}

func (s *TransferServer) PrepareProbe(transferID, token string) (string, *TransferReceiverMarker, error) {
	return s.prepareReceiver(transferID, token, transferKindProbe, "/api/transfer/probe/", "", "")
}

func (s *TransferServer) PrepareArchive(transferID, token, containerID, targetPath string) (string, *TransferReceiverMarker, error) {
	return s.prepareReceiver(transferID, token, transferKindArchive, "/api/transfer/archive/", containerID, targetPath)
}

func (s *TransferServer) prepareReceiver(transferID, token, kind, pathPrefix, containerID, targetPath string) (string, *TransferReceiverMarker, error) {
	if s == nil {
		return "", nil, fmt.Errorf("direct transfer receiver is not configured")
	}
	transferID = strings.TrimSpace(transferID)
	token = strings.TrimSpace(token)
	if transferID == "" || token == "" {
		return "", nil, fmt.Errorf("invalid direct transfer receiver request")
	}

	now := time.Now()
	expiresAt := now.Add(transferReceiverTTL)
	s.mu.Lock()
	for id, receiver := range s.receivers {
		if now.After(receiver.expiresAt) {
			delete(s.receivers, id)
		}
	}
	s.receivers[transferID] = transferReceiver{
		token:       token,
		kind:        kind,
		containerID: strings.TrimSpace(containerID),
		targetPath:  strings.TrimSpace(targetPath),
		expiresAt:   expiresAt,
	}
	s.mu.Unlock()

	receiverURL := s.advertiseURL + pathPrefix + transferID
	marker := &TransferReceiverMarker{
		TransferID:       transferID,
		Kind:             kind,
		ExpiresAt:        expiresAt.UTC().Format(time.RFC3339),
		TokenFingerprint: shortTokenFingerprint(token),
		AgentMarker:      s.agentMarker,
	}
	s.logger.Debug("direct transfer receiver prepared", "transferId", transferID, "kind", kind, "url", receiverURL, "tokenFingerprint", marker.TokenFingerprint, "agentMarker", marker.AgentMarker)
	return receiverURL, marker, nil
}

func (s *TransferServer) Cancel(transferID string) {
	if s == nil {
		return
	}
	s.mu.Lock()
	delete(s.receivers, transferID)
	s.mu.Unlock()
	s.logger.Debug("direct transfer receiver cancelled", "transferId", transferID)
}

func (s *TransferServer) handleImageUpload(w http.ResponseWriter, r *http.Request) {
	s.writeReceiverHeaders(w)
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}

	transferID := strings.TrimPrefix(r.URL.Path, "/api/transfer/image/")
	if transferID == "" || strings.Contains(transferID, "/") {
		http.Error(w, "not found", http.StatusNotFound)
		return
	}

	check := s.consumeReceiver(transferID, transferKindImage, r.Header.Get("Authorization"))
	if !check.allowed {
		s.logReceiverAuthFailure(transferID, transferKindImage, r.RemoteAddr, check)
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		if r.Body != nil {
			errlog.Discard(r.Body, 1024)
		}
		return
	}
	s.logger.Debug("direct transfer receiver authorized", "transferId", transferID, "kind", transferKindImage, "remote", r.RemoteAddr)

	file, cleanup, err := s.stageTransferBody(r.Body, "mcharbor-agent-direct-image-*.tar")
	if err != nil {
		s.logger.Warn("direct transfer image staging failed", "transferId", transferID, "error", err)
		http.Error(w, "image staging failed", http.StatusBadGateway)
		return
	}
	defer cleanup()

	if err := s.proxy.LoadImage(r.Context(), file); err != nil {
		s.logger.Warn("direct transfer image load failed", "transferId", transferID, "error", err)
		http.Error(w, "image load failed", http.StatusBadGateway)
		return
	}

	w.WriteHeader(http.StatusNoContent)
}

func (s *TransferServer) handleArchiveUpload(w http.ResponseWriter, r *http.Request) {
	s.writeReceiverHeaders(w)
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}

	transferID := strings.TrimPrefix(r.URL.Path, "/api/transfer/archive/")
	if transferID == "" || strings.Contains(transferID, "/") {
		http.Error(w, "not found", http.StatusNotFound)
		return
	}

	check, receiver := s.consumeReceiverWithMetadata(transferID, transferKindArchive, r.Header.Get("Authorization"))
	if !check.allowed {
		s.logReceiverAuthFailure(transferID, transferKindArchive, r.RemoteAddr, check)
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		if r.Body != nil {
			errlog.Discard(r.Body, 1024)
		}
		return
	}
	if strings.TrimSpace(receiver.containerID) == "" || strings.TrimSpace(receiver.targetPath) == "" {
		http.Error(w, "invalid archive receiver", http.StatusBadRequest)
		return
	}
	s.logger.Debug("direct transfer receiver authorized", "transferId", transferID, "kind", transferKindArchive, "remote", r.RemoteAddr)

	file, cleanup, err := s.stageTransferBody(r.Body, "mcharbor-agent-direct-archive-*.tar")
	if err != nil {
		s.logger.Warn("direct transfer archive staging failed", "transferId", transferID, "error", err)
		http.Error(w, "archive staging failed", http.StatusBadGateway)
		return
	}
	defer cleanup()

	if err := s.proxy.CopyArchiveToContainer(r.Context(), receiver.containerID, receiver.targetPath, file, -1); err != nil {
		s.logger.Warn("direct transfer archive restore failed", "transferId", transferID, "error", err)
		http.Error(w, "archive restore failed", http.StatusBadGateway)
		return
	}

	w.WriteHeader(http.StatusNoContent)
}

func (s *TransferServer) handleProbeUpload(w http.ResponseWriter, r *http.Request) {
	s.writeReceiverHeaders(w)
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}

	transferID := strings.TrimPrefix(r.URL.Path, "/api/transfer/probe/")
	if transferID == "" || strings.Contains(transferID, "/") {
		http.Error(w, "not found", http.StatusNotFound)
		return
	}

	check := s.consumeReceiver(transferID, transferKindProbe, r.Header.Get("Authorization"))
	if !check.allowed {
		s.logReceiverAuthFailure(transferID, transferKindProbe, r.RemoteAddr, check)
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		if r.Body != nil {
			errlog.Discard(r.Body, 1024)
		}
		return
	}
	s.logger.Debug("direct transfer receiver authorized", "transferId", transferID, "kind", transferKindProbe, "remote", r.RemoteAddr)
	if r.Body != nil {
		errlog.Discard(r.Body, 1024)
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *TransferServer) consumeReceiver(transferID, kind, authHeader string) transferReceiverAuthCheck {
	check, _ := s.consumeReceiverWithMetadata(transferID, kind, authHeader)
	return check
}

func (s *TransferServer) consumeReceiverWithMetadata(transferID, kind, authHeader string) (transferReceiverAuthCheck, transferReceiver) {
	check := transferReceiverAuthCheck{
		bearerPresent: strings.HasPrefix(authHeader, "Bearer ") && strings.TrimSpace(strings.TrimPrefix(authHeader, "Bearer ")) != "",
	}
	token := strings.TrimPrefix(authHeader, "Bearer ")

	s.mu.Lock()
	receiver, ok := s.receivers[transferID]
	check.existed = ok
	check.receiverKind = receiver.kind
	if ok && time.Now().After(receiver.expiresAt) {
		delete(s.receivers, transferID)
		check.expired = true
		ok = false
	}
	if ok {
		delete(s.receivers, transferID)
	}
	s.mu.Unlock()

	if !ok {
		return check, transferReceiver{}
	}
	check.kindMatched = receiver.kind == kind
	if !check.kindMatched {
		return check, receiver
	}
	check.tokenMatched = subtle.ConstantTimeCompare([]byte(token), []byte(receiver.token)) == 1
	check.allowed = check.tokenMatched
	return check, receiver
}

func (s *TransferServer) stageTransferBody(reader io.Reader, pattern string) (*os.File, func(), error) {
	file, err := os.CreateTemp("", pattern)
	if err != nil {
		return nil, nil, fmt.Errorf("creating temporary transfer archive: %w", err)
	}
	path := file.Name()
	cleanup := func() {
		if err := file.Close(); err != nil {
			s.logger.Warn("close temporary transfer archive failed", "path", path, "error", err)
		}
		if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
			s.logger.Warn("remove temporary transfer archive failed", "path", path, "error", err)
		}
	}
	if _, err := io.Copy(file, reader); err != nil {
		cleanup()
		return nil, nil, fmt.Errorf("staging transfer archive: %w", err)
	}
	if _, err := file.Seek(0, io.SeekStart); err != nil {
		cleanup()
		return nil, nil, fmt.Errorf("rewinding transfer archive: %w", err)
	}
	return file, cleanup, nil
}

func (s *TransferServer) logReceiverAuthFailure(transferID, kind, remote string, check transferReceiverAuthCheck) {
	s.logger.Debug("direct transfer receiver authorization failed",
		"transferId", transferID,
		"kind", kind,
		"remote", remote,
		"receiverExists", check.existed,
		"receiverExpired", check.expired,
		"receiverKind", check.receiverKind,
		"kindMatched", check.kindMatched,
		"bearerPresent", check.bearerPresent,
		"tokenMatched", check.tokenMatched,
		"agentMarker", s.agentMarker,
	)
	s.reportReceiverAuthFailure(transferID, kind, remote, check)
}

func (s *TransferServer) reportReceiverAuthFailure(transferID, kind, remote string, check transferReceiverAuthCheck) {
	s.reporterMu.Lock()
	reporter := s.reporter
	s.reporterMu.Unlock()
	if reporter == nil {
		return
	}
	reporter(WSMessage{
		Type: MsgTransferResult,
		Transfer: &TransferPayload{
			TransferID: transferID,
			Kind:       kind,
			StatusCode: http.StatusUnauthorized,
			Success:    false,
			Error:      "direct transfer receiver authorization failed",
			Diagnostic: &TransferAuthDiagnostic{
				ReceiverExists:       check.existed,
				ReceiverExpired:      check.expired,
				ReceiverKind:         check.receiverKind,
				KindMatched:          check.kindMatched,
				BearerPresent:        check.bearerPresent,
				TokenMatched:         check.tokenMatched,
				RemoteAddr:           remote,
				ResponderAgentMarker: s.agentMarker,
			},
		},
	})
}

func (s *TransferServer) writeReceiverHeaders(w http.ResponseWriter) {
	if strings.TrimSpace(s.agentMarker) != "" {
		w.Header().Set("X-McHarbor-Agent-Marker", s.agentMarker)
	}
	w.Header().Set("X-McHarbor-Transfer-Receiver", "mcharbor-agent")
}

func shortTokenFingerprint(value string) string {
	value = strings.TrimSpace(value)
	if value == "" {
		return ""
	}
	sum := sha256.Sum256([]byte(value))
	return hex.EncodeToString(sum[:])[:16]
}
