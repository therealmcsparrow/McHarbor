// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package agent

import (
	"crypto/ed25519"
	"crypto/rand"
	"encoding/binary"
	"io"
	"net"
	"strings"
	"testing"

	"golang.org/x/crypto/ssh"
)

// fakeSSHExec is an SSH server that accepts one exec request, records its command and the stdin
// that follows, and exits 0.
func fakeSSHExec(t *testing.T) (*ssh.Client, <-chan [2]string) {
	t.Helper()
	_, key, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	signer, err := ssh.NewSignerFromKey(key)
	if err != nil {
		t.Fatal(err)
	}
	cfg := &ssh.ServerConfig{NoClientAuth: true}
	cfg.AddHostKey(signer)
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = ln.Close() }) //nolint:errcheck // test teardown
	got := make(chan [2]string, 1)
	go func() {
		conn, err := ln.Accept()
		if err != nil {
			return
		}
		_, chans, reqs, err := ssh.NewServerConn(conn, cfg)
		if err != nil {
			return
		}
		go ssh.DiscardRequests(reqs)
		for nc := range chans {
			ch, chReqs, err := nc.Accept()
			if err != nil {
				return
			}
			for req := range chReqs {
				if req.Type != "exec" {
					_ = req.Reply(false, nil) //nolint:errcheck // test server
					continue
				}
				_ = req.Reply(true, nil) //nolint:errcheck // test server
				cmd := string(req.Payload[4:])
				stdin, err := io.ReadAll(ch)
				if err != nil {
					return
				}
				got <- [2]string{cmd, string(stdin)}
				status := make([]byte, 4)
				binary.BigEndian.PutUint32(status, 0)
				if _, err := ch.SendRequest("exit-status", false, status); err != nil {
					return
				}
				_ = ch.Close() //nolint:errcheck // test server
				return
			}
		}
	}()
	client, err := ssh.Dial("tcp", ln.Addr().String(), &ssh.ClientConfig{User: "u", HostKeyCallback: ssh.InsecureIgnoreHostKey()}) //nolint:gosec // G106: test server on loopback
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = client.Close() }) //nolint:errcheck // test teardown
	return client, got
}

// TestDeployScriptTravelsOnStdin: the deploy script carries the agent token, so it must reach the
// host on stdin, never as the exec command a remote ps would show.
func TestDeployScriptTravelsOnStdin(t *testing.T) {
	client, got := fakeSSHExec(t)
	script := "set -e\nMCHARBOR_AGENT_TOKEN='" + handoverTestToken + "'\necho ok\n"
	if _, err := runSSHScript(client, script); err != nil {
		t.Fatalf("runSSHScript: %v", err)
	}
	seen := <-got
	if strings.Contains(seen[0], handoverTestToken) {
		t.Fatalf("the token is in the exec command: %q", seen[0])
	}
	if seen[0] != sshScriptRunner || seen[1] != script {
		t.Fatalf("exec %q with stdin %q; want the runner and the script on stdin", seen[0], seen[1])
	}
}
