// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

//go:build !linux

package main

import "context"

// sealedStorageCapabilities is empty off Linux: there is no LUKS2, TPM enrolment or systemd here.
func sealedStorageCapabilities() []string { return nil }

// sealedStorageReply refuses every request off Linux.
func sealedStorageReply(_ context.Context, _ string, req SealedStoragePayload) *SealedStoragePayload {
	return sealedUnsupported(req, "sealed storage is only supported on Linux hosts running systemd")
}
