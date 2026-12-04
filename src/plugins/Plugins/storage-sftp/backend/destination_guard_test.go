// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package main

import (
	"context"
	"errors"
	"net"
	"testing"
	"time"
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

func TestGuardedDialerRefusesUnixSockets(t *testing.T) {
	d := guardedDialer(time.Second)
	if err := d.Control("unix", "/var/run/docker.sock", nil); !errors.Is(err, errDestinationRefused) {
		t.Fatalf("unix control = %v, want errDestinationRefused", err)
	}
}

func TestGuardedDialerRefusesMetadataAndReachesLoopback(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	t.Cleanup(cancel)
	d := guardedDialer(time.Second)
	if _, err := d.DialContext(ctx, "tcp", "169.254.169.254:22"); !errors.Is(err, errDestinationRefused) {
		t.Errorf("metadata dial = %v, want errDestinationRefused", err)
	}
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	t.Cleanup(func() {
		if err := ln.Close(); err != nil {
			t.Logf("close listener: %v", err)
		}
	})
	conn, err := d.DialContext(ctx, "tcp", ln.Addr().String())
	if err != nil {
		t.Fatalf("loopback dial refused: %v", err)
	}
	if err := conn.Close(); err != nil {
		t.Logf("close conn: %v", err)
	}
}

func TestSFTPDialRefusesMetadataHost(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	t.Cleanup(cancel)
	_, _, err := sftpDial(ctx, map[string]string{"server": "169.254.169.254", "username": "u", "password": "p", "auth_method": "password", "host_key_fingerprint": "SHA256:x"})
	if !errors.Is(err, errDestinationRefused) {
		t.Fatalf("sftpDial = %v, want errDestinationRefused", err)
	}
}
