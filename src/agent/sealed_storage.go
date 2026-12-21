// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package main

import (
	"context"
	_ "embed"
	"errors"
	"regexp"
	"strings"

	"github.com/gorilla/websocket"
)

// sealedSetupScript is scripts/sealed-storage/setup-tpm.sh, copied byte for byte (a test keeps the
// two equal) so the agent runs the exact script an operator would run by hand.
//
//go:embed sealed_storage_setup.sh
var sealedSetupScript []byte

// Bounds on a sealed storage request. The root is sealedRootBase or one folder directly below it,
// never a system data directory such as /var/lib/docker, which the setup would mount over at every
// boot. The image is between 64 MiB and 64 GiB: a sealed volume holds a few small secret files.
const (
	sealedRootBase = "/var/lib/mcharbor-sealed"
	sealedSizeMin  = int64(64) << 20
	sealedSizeMax  = int64(64) << 30
)

// sealedRootSegment is the one folder name allowed below sealedRootBase: the setup script's
// charset, not starting with a dot or a dash, so it never names a parent or reads as an option.
var sealedRootSegment = regexp.MustCompile(`^[A-Za-z0-9_][A-Za-z0-9._-]{0,63}$`)

// validSealedRoot admits only sealedRootBase or sealedRootBase/<one folder>. It must stay in step
// with validSetupRoot in src/backend/modules/secrets/sealed_agent.go: both sides refuse, so a
// patched server alone cannot point the setup at another folder.
func validSealedRoot(root string) error {
	if root == sealedRootBase {
		return nil
	}
	rest, ok := strings.CutPrefix(root, sealedRootBase+"/")
	if !ok || !sealedRootSegment.MatchString(rest) || strings.Contains(rest, "..") {
		return errors.New("the sealed root must be /var/lib/mcharbor-sealed or one folder directly below it")
	}
	return nil
}

// validSealedSize refuses an image size outside [sealedSizeMin, sealedSizeMax].
func validSealedSize(size int64) error {
	if size < sealedSizeMin || size > sealedSizeMax {
		return errors.New("the sealed storage size must be between 64 MiB and 64 GiB")
	}
	return nil
}

// sealedStorageResultType names the reply to a sealed storage request type.
func sealedStorageResultType(reqType string) string {
	if reqType == MsgSealedStorageSetup {
		return MsgSealedStorageSetupResult
	}
	return MsgSealedStorageStatusResult
}

// handleSealedStorageRequest answers one sealed storage request on its own goroutine: a setup
// runs for minutes and the read loop keeps serving everything else meanwhile.
func (a *Agent) handleSealedStorageRequest(ctx context.Context, conn *websocket.Conn, reqType, reqID string, req SealedStoragePayload) {
	reply := sealedStorageReply(ctx, reqType, req)
	writeMu.Lock()
	err := conn.WriteJSON(WSMessage{Type: sealedStorageResultType(reqType), ID: reqID, SealedStorage: reply})
	writeMu.Unlock()
	if err != nil {
		a.logger.Warn("sealed storage: sending the reply failed", "type", reqType, "error", err)
	}
}

// sealedUnsupported is the reply of an agent that cannot act on the host.
func sealedUnsupported(req SealedStoragePayload, why string) *SealedStoragePayload {
	return &SealedStoragePayload{Root: req.Root, ErrorCode: SealedStorageErrUnsupported, Error: why}
}
