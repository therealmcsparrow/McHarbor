// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package main

import (
	"context"
	"errors"
	"net/netip"
	"strings"
	"testing"
)

func TestCheckDestinationRefusesHostileAddresses(t *testing.T) {
	for _, addr := range []string{
		"169.254.169.254:25",
		"[fd00:ec2::254]:25",
		"100.100.100.200:25",
		"0.0.0.0:25",
		"[::]:25",
		"[fe80::1]:25",
		"[fe80::1%eth0]:25",
		"224.0.0.1:25",
		"[ff02::1]:25",
		"255.255.255.255:25",
		"[::ffff:169.254.169.254]:25",
		"[64:ff9b::a9fe:a9fe]:25",
		"[64:ff9b:1:a9fe:a9:fe00::]:25",
		"[2002:a9fe:a9fe::1]:25",
		"[2001:0:a9fe:a9fe::1]:25",
		"[2001:0:4136:e378:8000:63bf:5601:5601]:25",
		"[2001:db8::5efe:a9fe:a9fe]:25",
		"[::a9fe:a9fe]:25",
		"[::ffff:100.100.100.200]:25",
		"not-an-address",
		"relay.example.com:25",
	} {
		if err := checkDestination(addr); !errors.Is(err, errDestinationRefused) {
			t.Errorf("checkDestination(%q) = %v, want errDestinationRefused", addr, err)
		}
	}
}

func TestCheckDestinationAllowsLANLoopbackAndPublic(t *testing.T) {
	for _, addr := range []string{
		"127.0.0.1:25",
		"[::1]:25",
		"10.0.0.5:25",
		"172.16.4.2:25",
		"192.168.1.10:25",
		"[fd12:3456::1]:25",
		"[64:ff9b::a00:5]:25",
		"8.8.8.8:25",
		"[2606:4700::1111]:25",
	} {
		if err := checkDestination(addr); err != nil {
			t.Errorf("checkDestination(%q) = %v, want nil", addr, err)
		}
	}
}

func TestPinNFSServer(t *testing.T) {
	ctx := context.Background()
	for _, host := range []string{"169.254.169.254", "64:ff9b::a9fe:a9fe", "::ffff:169.254.169.254", "fd00:ec2::254"} {
		if _, err := pinNFSServer(ctx, host); !errors.Is(err, errDestinationRefused) {
			t.Errorf("pinNFSServer(%q) = %v, want errDestinationRefused", host, err)
		}
	}
	for host, want := range map[string]string{"10.0.0.5": "10.0.0.5", "127.0.0.1": "127.0.0.1", "fd12:3456::1": "fd12:3456::1"} {
		got, err := pinNFSServer(ctx, host)
		if err != nil || got.String() != want {
			t.Errorf("pinNFSServer(%q) = %v, %v, want %s", host, got, err, want)
		}
	}
	if got, err := pinNFSServer(ctx, "localhost"); err != nil || !got.IsLoopback() {
		t.Errorf("pinNFSServer(localhost) = %v, %v, want a loopback address", got, err)
	}
}

func TestNFSPinnedMountUsesTheAddressNotTheName(t *testing.T) {
	source, opts := nfsPinnedMount(netip.MustParseAddr("10.0.0.5"), "/exports/backup", "vers=4,sec=sys")
	if source != "10.0.0.5:/exports/backup" || !strings.HasSuffix(opts, ",addr=10.0.0.5") {
		t.Errorf("v4 pinned mount = %q, %q", source, opts)
	}
	source, opts = nfsPinnedMount(netip.MustParseAddr("fd12:3456::1"), "/e", "sec=sys")
	if source != "[fd12:3456::1]:/e" || !strings.HasSuffix(opts, ",addr=fd12:3456::1") {
		t.Errorf("v6 pinned mount = %q, %q", source, opts)
	}
}
