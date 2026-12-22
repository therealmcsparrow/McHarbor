// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package agent

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"testing"
)

func TestSealedStorageRefusesAnAgentWithoutTheCapabilityWithoutSending(t *testing.T) {
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	for _, caps := range [][]string{nil, {}, {HostServiceCapability}} {
		tr := NewAgentTransport(&AgentConnection{Capabilities: caps}, nil, logger)
		if tr.SealedStorageSupported() {
			t.Fatalf("capabilities %v read as sealed storage support", caps)
		}
		// The connection has no socket: a write would panic, so a nil error here means it refused first.
		if _, err := tr.SealedStorageStatus(context.Background(), "/var/lib/mcharbor-sealed"); !errors.Is(err, ErrSealedStorageUnsupported) {
			t.Fatalf("status on capabilities %v: %v, want ErrSealedStorageUnsupported", caps, err)
		}
		if _, err := tr.SealedStorageSetup(context.Background(), "/var/lib/mcharbor-sealed", 1<<30); !errors.Is(err, ErrSealedStorageUnsupported) {
			t.Fatalf("setup on capabilities %v: %v, want ErrSealedStorageUnsupported", caps, err)
		}
	}
	if !NewAgentTransport(&AgentConnection{Capabilities: []string{SealedStorageCapability}}, nil, logger).SealedStorageSupported() {
		t.Fatal("an advertised capability was not read")
	}
}
