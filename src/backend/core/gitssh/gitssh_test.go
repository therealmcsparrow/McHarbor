// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package gitssh

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/binary"
	"encoding/pem"
	"errors"
	"fmt"
	"io"
	"net"
	"strings"
	"sync"
	"testing"

	gogit "github.com/go-git/go-git/v5"
	"github.com/go-git/go-git/v5/config"
	"github.com/go-git/go-git/v5/plumbing/transport"
	githttp "github.com/go-git/go-git/v5/plumbing/transport/http"
	"github.com/go-git/go-git/v5/storage/memory"
	"golang.org/x/crypto/ssh"
	"golang.org/x/crypto/ssh/knownhosts"

	"github.com/therealmcsparrow/mcharbor/core/egress"
)

// testServer is an in-process SSH server that answers a Git upload-pack exec with an empty
// ref advertisement, which is enough for go-git to finish a full ls-remote over SSH.
type testServer struct {
	addr    string
	port    int
	hostKey ssh.Signer
	mu      sync.Mutex
	authed  int
}

func newKey(t *testing.T) (ssh.Signer, string) {
	t.Helper()
	_, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	block, err := ssh.MarshalPrivateKey(priv, "")
	if err != nil {
		t.Fatal(err)
	}
	signer, err := ssh.NewSignerFromKey(priv)
	if err != nil {
		t.Fatal(err)
	}
	return signer, string(pem.EncodeToMemory(block))
}

func startServer(t *testing.T, clientKey ssh.PublicKey) *testServer {
	t.Helper()
	hostKey, _ := newKey(t)
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if cerr := ln.Close(); cerr != nil && !errors.Is(cerr, net.ErrClosed) {
			t.Log(cerr)
		}
	})
	srv := &testServer{addr: ln.Addr().String(), port: ln.Addr().(*net.TCPAddr).Port, hostKey: hostKey}
	cfg := &ssh.ServerConfig{
		PublicKeyCallback: func(_ ssh.ConnMetadata, key ssh.PublicKey) (*ssh.Permissions, error) {
			if string(key.Marshal()) == string(clientKey.Marshal()) {
				srv.mu.Lock()
				srv.authed++
				srv.mu.Unlock()
				return &ssh.Permissions{}, nil
			}
			return nil, errors.New("unknown client key")
		},
	}
	cfg.AddHostKey(hostKey)
	go func() { // goroutine lifecycle: ends when the listener is closed by t.Cleanup
		for {
			conn, err := ln.Accept()
			if err != nil {
				return
			}
			go serveConn(conn, cfg)
		}
	}()
	return srv
}

func serveConn(conn net.Conn, cfg *ssh.ServerConfig) {
	sc, chans, reqs, err := ssh.NewServerConn(conn, cfg)
	if err != nil {
		return
	}
	defer func() {
		if cerr := sc.Close(); cerr != nil {
			return
		}
	}()
	go ssh.DiscardRequests(reqs)
	for nc := range chans {
		ch, chReqs, err := nc.Accept()
		if err != nil {
			continue
		}
		for req := range chReqs {
			if req.Type != "exec" {
				if req.WantReply {
					if rerr := req.Reply(false, nil); rerr != nil {
						return
					}
				}
				continue
			}
			if rerr := req.Reply(true, nil); rerr != nil {
				return
			}
			if _, werr := ch.Write([]byte("0000")); werr != nil {
				return
			}
			// go-git answers the advertisement with its own flush; closing before reading
			// it would race the client's write.
			flush := make([]byte, 4)
			if _, rerr := io.ReadFull(ch, flush); rerr != nil && !errors.Is(rerr, io.EOF) {
				return
			}
			status := make([]byte, 4)
			binary.BigEndian.PutUint32(status, 0)
			if _, serr := ch.SendRequest("exit-status", false, status); serr != nil {
				return
			}
			if cerr := ch.Close(); cerr != nil {
				return
			}
		}
	}
}

func (s *testServer) authCount() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.authed
}

func (s *testServer) url() string { return fmt.Sprintf("ssh://git@127.0.0.1:%d/team/app.git", s.port) }

func (s *testServer) pinLine() string {
	return knownhosts.Line([]string{knownhosts.Normalize(s.addr)}, s.hostKey.PublicKey())
}

func allowLoopback(t *testing.T) { t.Setenv(egress.GitAllowEnv, "127.0.0.1") }

func lsRemote(url string, auth transport.AuthMethod) error {
	remote := gogit.NewRemote(memory.NewStorage(), &config.RemoteConfig{Name: "origin", URLs: []string{url}})
	_, err := remote.ListContext(context.Background(), &gogit.ListOptions{Auth: auth})
	if errors.Is(err, transport.ErrEmptyRemoteRepository) {
		return nil
	}
	return err
}

// TestPinnedHostKeyIsAcceptedEndToEnd: a correct known_hosts pin lets go-git complete an
// ls-remote over SSH through the guarded transport.
func TestPinnedHostKeyIsAcceptedEndToEnd(t *testing.T) {
	allowLoopback(t)
	client, clientPEM := newKey(t)
	srv := startServer(t, client.PublicKey())
	auth, err := NewAuth(srv.url(), clientPEM, srv.pinLine())
	if err != nil {
		t.Fatalf("NewAuth: %v", err)
	}
	if err := lsRemote(srv.url(), auth); err != nil {
		t.Fatalf("ls-remote with the right pin: %v", err)
	}
	if srv.authCount() == 0 {
		t.Fatal("the server never authenticated the client key")
	}
}

// TestFingerprintPinIsAccepted: a bare SHA256 fingerprint pin works too.
func TestFingerprintPinIsAccepted(t *testing.T) {
	allowLoopback(t)
	client, clientPEM := newKey(t)
	srv := startServer(t, client.PublicKey())
	auth, err := NewAuth(srv.url(), clientPEM, ssh.FingerprintSHA256(srv.hostKey.PublicKey()))
	if err != nil {
		t.Fatal(err)
	}
	if err := lsRemote(srv.url(), auth); err != nil {
		t.Fatalf("ls-remote with a fingerprint pin: %v", err)
	}
}

// TestHostKeyMismatchIsRefused: a pin for another key refuses the connection before the
// client key is offered.
func TestHostKeyMismatchIsRefused(t *testing.T) {
	allowLoopback(t)
	client, clientPEM := newKey(t)
	srv := startServer(t, client.PublicKey())
	other, _ := newKey(t)
	wrong := knownhosts.Line([]string{knownhosts.Normalize(srv.addr)}, other.PublicKey())
	for name, pins := range map[string]string{
		"other key":             wrong,
		"other fingerprint":     ssh.FingerprintSHA256(other.PublicKey()),
		"right key, other host": knownhosts.Line([]string{"git.example.com"}, srv.hostKey.PublicKey()),
	} {
		auth, err := NewAuth(srv.url(), clientPEM, pins)
		if err != nil {
			t.Fatalf("%s: NewAuth: %v", name, err)
		}
		err = lsRemote(srv.url(), auth)
		if !errors.Is(err, ErrHostKeyMismatch) {
			t.Fatalf("%s: err = %v, want ErrHostKeyMismatch", name, err)
		}
	}
	if srv.authCount() != 0 {
		t.Fatalf("the client key was accepted %d times despite a mismatched host key", srv.authCount())
	}
}

// TestUnpinnedHostIsRefused: no pin means no auth, and go-git with any non-pinned auth (none,
// basic, agent) never reaches the network.
func TestUnpinnedHostIsRefused(t *testing.T) {
	allowLoopback(t)
	client, clientPEM := newKey(t)
	srv := startServer(t, client.PublicKey())
	if _, err := NewAuth(srv.url(), clientPEM, ""); !errors.Is(err, ErrHostKeyNotPinned) {
		t.Fatalf("NewAuth with no pin: err = %v, want ErrHostKeyNotPinned", err)
	}
	if _, err := NewAuth(srv.url(), clientPEM, "# only a comment\n\n"); !errors.Is(err, ErrHostKeyNotPinned) {
		t.Fatalf("NewAuth with only comments: err = %v, want ErrHostKeyNotPinned", err)
	}
	for name, auth := range map[string]transport.AuthMethod{
		"nil":   nil,
		"basic": &githttp.BasicAuth{Username: "git", Password: "token"},
	} {
		if err := lsRemote(srv.url(), auth); !errors.Is(err, egress.ErrSSHNotPinned) {
			t.Fatalf("%s auth: err = %v, want egress.ErrSSHNotPinned", name, err)
		}
	}
}

// TestFetchHostKeysReturnsTheOfferedKey: the fetch reports the server's key, and the line it
// returns is a pin that NewAuth accepts and the server satisfies.
func TestFetchHostKeysReturnsTheOfferedKey(t *testing.T) {
	allowLoopback(t)
	client, clientPEM := newKey(t)
	srv := startServer(t, client.PublicKey())
	keys, err := FetchHostKeys(context.Background(), srv.url())
	if err != nil {
		t.Fatalf("FetchHostKeys: %v", err)
	}
	want := ssh.FingerprintSHA256(srv.hostKey.PublicKey())
	if len(keys) != 1 || keys[0].Fingerprint != want || keys[0].Algorithm != ssh.KeyAlgoED25519 {
		t.Fatalf("keys = %+v, want one ed25519 key %s", keys, want)
	}
	if srv.authCount() != 0 {
		t.Fatal("the fetch authenticated; it must stop at the host key")
	}
	auth, err := NewAuth(srv.url(), clientPEM, keys[0].KnownHostsLine)
	if err != nil {
		t.Fatal(err)
	}
	if err := lsRemote(srv.url(), auth); err != nil {
		t.Fatalf("ls-remote with the fetched pin: %v", err)
	}
}

// TestEgressRefusesMetadataOverSSH: neither the fetch nor a go-git session dials the
// cloud-metadata address, scp-style or ssh://.
func TestEgressRefusesMetadataOverSSH(t *testing.T) {
	t.Setenv(egress.GitAllowEnv, "")
	_, clientPEM := newKey(t)
	host, _ := newKey(t)
	for _, u := range []string{"ssh://git@169.254.169.254/team/app.git", "git@169.254.169.254:team/app.git"} {
		if _, err := FetchHostKeys(context.Background(), u); !errors.Is(err, egress.ErrDestinationRefused) {
			t.Fatalf("FetchHostKeys(%s): err = %v, want ErrDestinationRefused", u, err)
		}
		auth, err := NewAuth(u, clientPEM, ssh.FingerprintSHA256(host.PublicKey()))
		if err != nil {
			t.Fatal(err)
		}
		if err := lsRemote(u, auth); !errors.Is(err, egress.ErrDestinationRefused) {
			t.Fatalf("ls-remote %s: err = %v, want ErrDestinationRefused", u, err)
		}
		if _, err := egress.WithGitPolicy(context.Background(), u); !errors.Is(err, egress.ErrDestinationRefused) {
			t.Fatalf("WithGitPolicy(%s): err = %v, want ErrDestinationRefused", u, err)
		}
	}
}

// TestOptionInjectionURLsAreRefused: nothing that could read as an ssh or git option passes.
func TestOptionInjectionURLsAreRefused(t *testing.T) {
	bad := []string{
		"ssh://-oProxyCommand=touch%20x/repo.git",
		"ssh://git@-oProxyCommand=x/repo.git",
		"-oProxyCommand=x:repo.git",
		"git@-host:repo.git",
		"git@host:-repo.git",
		"git@host:team/--upload-pack=touch x",
		"ssh://git@host/team/--upload-pack=x",
		"ssh://git@host/-u",
		"ext::sh -c touch% /tmp/pwned",
		"git@host:team/../../etc",
		"ssh://git:secret@host/repo.git",
		"ssh://git@host/repo.git?x=1",
		"ssh://git@host:0/repo.git",
		"ssh://git@host:70000/repo.git",
		"ssh://-git@host/repo.git",
		"git@host:repo.git\nother",
		"git@host:repo with space.git",
		"git+ssh://git@host/repo.git",
		"ssh://git@ho_st/repo.git",
	}
	for _, u := range bad {
		if err := ValidateRemoteURL(u); !errors.Is(err, ErrInvalidURL) {
			t.Errorf("ValidateRemoteURL(%q) = %v, want ErrInvalidURL", u, err)
		}
	}
	good := map[string]Endpoint{
		"git@github.com:team/app.git":               {User: "git", Host: "github.com", Port: 22, Path: "team/app.git"},
		"ssh://git@gitlab.example.com:2222/a/b.git": {User: "git", Host: "gitlab.example.com", Port: 2222, Path: "a/b.git"},
		"ssh://gitea.lan/~ops/infra.git":            {User: "git", Host: "gitea.lan", Port: 22, Path: "~ops/infra.git"},
		"deploy@[2001:db8::1]:team/app.git":         {User: "deploy", Host: "2001:db8::1", Port: 22, Path: "team/app.git"},
	}
	for u, want := range good {
		got, err := ParseURL(u)
		if err != nil || got != want {
			t.Errorf("ParseURL(%q) = %+v, %v; want %+v", u, got, err, want)
		}
	}
	if err := ValidateRemoteURL("https://github.com/team/app.git"); err != nil {
		t.Errorf("an https URL was refused: %v", err)
	}
}

// TestHostKeyFormatIsStrict: markers, patterns, garbage and oversized input are refused.
func TestHostKeyFormatIsStrict(t *testing.T) {
	k, _ := newKey(t)
	line := knownhosts.Line([]string{"github.com"}, k.PublicKey())
	keyPart := strings.SplitN(line, " ", 2)[1]
	bad := []string{
		"@cert-authority github.com " + keyPart,
		"@revoked github.com " + keyPart,
		"*.github.com " + keyPart,
		"!evil.com,github.com " + keyPart,
		"github.com ssh-ed25519 notbase64!!",
		"SHA256:short",
		"just some text",
		"-oProxy " + keyPart,
		strings.Repeat(line+"\n", maxHostKeyLines+1),
	}
	for _, b := range bad {
		if _, err := ParseHostKeys(b); !errors.Is(err, ErrInvalidHostKeys) {
			t.Errorf("ParseHostKeys(%.40q) = %v, want ErrInvalidHostKeys", b, err)
		}
	}
	hashed := knownhosts.Line([]string{knownhosts.HashHostname("github.com")}, k.PublicKey())
	pins, err := ParseHostKeys(line + "\n" + hashed + "\n" + ssh.FingerprintSHA256(k.PublicKey()))
	if err != nil || len(pins.pins) != 3 {
		t.Fatalf("valid pins refused: %v", err)
	}
	hashedOnly, err := ParseHostKeys(hashed)
	if err != nil || !hashedOnly.accepts("github.com", k.PublicKey()) || hashedOnly.accepts("gitlab.com", k.PublicKey()) {
		t.Fatalf("a hashed pin must match its host only: %v", err)
	}
}

// TestPassphraseKeyIsRefused: the credential model has no passphrase, so such a key is
// refused by name rather than as a parse failure.
func TestPassphraseKeyIsRefused(t *testing.T) {
	_, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	block, err := ssh.MarshalPrivateKeyWithPassphrase(priv, "", []byte("hunter22"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := ParsePrivateKey(string(pem.EncodeToMemory(block))); !errors.Is(err, ErrKeyPassphrase) {
		t.Fatalf("err = %v, want ErrKeyPassphrase", err)
	}
	if _, err := ParsePrivateKey("not a key"); !errors.Is(err, ErrInvalidKey) {
		t.Fatalf("err = %v, want ErrInvalidKey", err)
	}
	if _, err := ParsePrivateKey("  "); !errors.Is(err, ErrNoKey) {
		t.Fatalf("err = %v, want ErrNoKey", err)
	}
}

// TestAuthNeverPrintsTheKey: the auth's string forms carry no key material.
func TestAuthNeverPrintsTheKey(t *testing.T) {
	_, clientPEM := newKey(t)
	host, _ := newKey(t)
	auth, err := NewAuth("git@github.com:team/app.git", clientPEM, ssh.FingerprintSHA256(host.PublicKey()))
	if err != nil {
		t.Fatal(err)
	}
	body := strings.Split(strings.TrimSpace(clientPEM), "\n")[1]
	for _, s := range []string{auth.String(), fmt.Sprintf("%v", auth), fmt.Sprintf("%+v", *auth)} {
		if strings.Contains(s, body) {
			t.Fatalf("auth rendered key material: %q", s)
		}
	}
}
