// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package main

import (
	"context"
	_ "embed"
	"errors"
	"path"
	"regexp"
	"strings"

	"github.com/gorilla/websocket"
)

// sealedSetupScript is scripts/sealed-storage/setup-tpm.sh, copied byte for byte (a test keeps the
// two equal) so the agent runs the exact script an operator would run by hand.
//
//go:embed sealed_storage_setup.sh
var sealedSetupScript []byte

// Bounds on a sealed storage request. The root must sit under sealedRootPrefix, and the image is
// between 64 MiB and 64 GiB: a sealed volume holds a handful of small secret files.
const (
	sealedRootPrefix = "/var/lib/"
	sealedRootMaxLen = 200
	sealedSizeMin    = int64(64) << 20
	sealedSizeMax    = int64(64) << 30
)

// sealedRootPattern is the setup script's own charset for --root; anything else would reach the
// script as an argument it refuses, or a shell would read as an option.
var sealedRootPattern = regexp.MustCompile(`^/[A-Za-z0-9/._-]+$`)

// validSealedRoot refuses any root that is not an absolute, clean path strictly under
// sealedRootPrefix in the script's charset; the server checks the same, and this side holds when
// a patched server does not.
func validSealedRoot(root string) error {
	switch {
	case root == "" || len(root) > sealedRootMaxLen:
		return errors.New("the sealed root must be a path of at most 200 characters")
	case !sealedRootPattern.MatchString(root):
		return errors.New("the sealed root may only contain letters, digits, slashes, dots, underscores and dashes")
	case path.Clean(root) != root || strings.Contains(root, ".."):
		return errors.New("the sealed root must be a clean absolute path")
	case !strings.HasPrefix(root, sealedRootPrefix) || len(root) <= len(sealedRootPrefix):
		return errors.New("the sealed root must be a folder under /var/lib/")
	}
	for _, seg := range strings.Split(strings.TrimPrefix(root, "/"), "/") {
		if strings.HasPrefix(seg, "-") || strings.HasPrefix(seg, ".") {
			return errors.New("no part of the sealed root may start with a dash or a dot")
		}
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
