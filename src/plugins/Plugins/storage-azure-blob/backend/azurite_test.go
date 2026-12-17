// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"math/rand"
	"net"
	"os/exec"
	"strings"
	"testing"
	"time"

	"github.com/Azure/azure-sdk-for-go/sdk/storage/azblob"
	"github.com/Azure/azure-sdk-for-go/sdk/storage/azblob/container"
	"github.com/Azure/azure-sdk-for-go/sdk/storage/azblob/sas"
)

// The container name is fixed so a crashed run can only ever leave one known
// container behind, and cleanup removes exactly that name.
const (
	azuriteContainer = "mcharbor-test-azurite"
	azuriteImage     = "mcr.microsoft.com/azure-storage/azurite"
	// Azurite's published development account; it is not a secret.
	azuriteAccount = "devstoreaccount1"
	azuriteKey     = "Eby8vdM02xNOcqFlqUwJPLlmEtlCDXJ1OUzFT50uSRZ6IFsuFq2UVErCz4I6tq/K1SZFPTOtr/KBHBeksoGMGw=="
)

func docker(ctx context.Context, args ...string) (string, error) {
	out, err := exec.CommandContext(ctx, "docker", args...).CombinedOutput()
	return strings.TrimSpace(string(out)), err
}

// startAzurite runs the blob emulator and returns its endpoint, or skips the
// test when Docker or the image is unavailable.
func startAzurite(t *testing.T) string {
	t.Helper()
	if testing.Short() {
		t.Skip("short mode: Azurite integration test skipped")
	}
	if _, err := exec.LookPath("docker"); err != nil {
		t.Skip("docker is not installed")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()
	if out, err := docker(ctx, "info", "--format", "{{.ServerVersion}}"); err != nil {
		t.Skipf("docker daemon unavailable: %v %s", err, out)
	}

	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	port := l.Addr().(*net.TCPAddr).Port
	_ = l.Close()

	// Remove a leftover from a crashed earlier run, by exact name only.
	if out, err := docker(ctx, "rm", "-f", azuriteContainer); err != nil {
		t.Logf("no leftover %s to remove: %s", azuriteContainer, out)
	}
	t.Cleanup(func() {
		cctx, ccancel := context.WithTimeout(context.Background(), time.Minute)
		defer ccancel()
		if out, err := docker(cctx, "rm", "-f", azuriteContainer); err != nil {
			t.Errorf("removing %s: %v %s", azuriteContainer, err, out)
		}
	})
	out, err := docker(ctx, "run", "-d", "--name", azuriteContainer,
		"-p", fmt.Sprintf("127.0.0.1:%d:10000", port),
		azuriteImage, "azurite-blob", "--blobHost", "0.0.0.0", "--skipApiVersionCheck", "--loose")
	if err != nil {
		t.Skipf("cannot start Azurite (image unavailable offline?): %v %s", err, out)
	}

	addr := fmt.Sprintf("127.0.0.1:%d", port)
	deadline := time.Now().Add(60 * time.Second)
	for {
		conn, derr := net.DialTimeout("tcp", addr, time.Second)
		if derr == nil {
			_ = conn.Close()
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("Azurite did not open %s in time", addr)
		}
		time.Sleep(500 * time.Millisecond)
	}
	return "http://" + addr + "/" + azuriteAccount
}

func TestAzuriteRoundTrip(t *testing.T) {
	endpoint := startAzurite(t)
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()

	cred, err := azblob.NewSharedKeyCredential(azuriteAccount, azuriteKey)
	if err != nil {
		t.Fatal(err)
	}
	admin, err := container.NewClientWithSharedKeyCredential(endpoint+"/backups", cred, nil)
	if err != nil {
		t.Fatal(err)
	}
	// Azurite needs a moment after the port opens before it serves requests.
	var created bool
	for i := 0; i < 20 && !created; i++ {
		if _, err = admin.Create(ctx, nil); err == nil {
			created = true
			break
		}
		time.Sleep(500 * time.Millisecond)
	}
	if !created {
		t.Fatalf("cannot create container: %v", err)
	}

	cfg := map[string]string{
		cfgAccountName: azuriteAccount, cfgContainer: "backups", cfgPrefix: "it/run1",
		cfgAuthMethod: authAccountKey, cfgAccountKey: azuriteKey, cfgEndpoint: endpoint,
	}
	c := &azureClient{env: clientEnv{blockSize: 1 << 20, concurrency: 4, pageSize: 5}}

	t.Run("test and steps", func(t *testing.T) {
		if err := c.Test(ctx, cfg); err != nil {
			t.Fatal(err)
		}
		steps, err := c.TestSteps(ctx, cfg)
		if err != nil {
			t.Fatal(err)
		}
		for _, s := range steps {
			if s.Status != "pass" {
				t.Fatalf("step %+v", s)
			}
		}
	})

	t.Run("large chunked upload and download", func(t *testing.T) {
		data := make([]byte, 12<<20+123)
		rand.New(rand.NewSource(1)).Read(data)
		if err := c.Upload(ctx, cfg, "big/backup.bin", streamReader{bytes.NewReader(data)}); err != nil {
			t.Fatal(err)
		}
		rc, err := c.Download(ctx, cfg, "big/backup.bin")
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = rc.Close() }()
		got, err := io.ReadAll(rc)
		if err != nil {
			t.Fatal(err)
		}
		if sha256.Sum256(got) != sha256.Sum256(data) {
			t.Fatalf("round trip differs: %d vs %d bytes", len(got), len(data))
		}
	})

	t.Run("list pages and delete", func(t *testing.T) {
		for i := 0; i < 12; i++ {
			if err := c.Upload(ctx, cfg, fmt.Sprintf("list/%02d.txt", i), strings.NewReader("x")); err != nil {
				t.Fatal(err)
			}
		}
		objs, err := c.List(ctx, cfg, "list/")
		if err != nil {
			t.Fatal(err)
		}
		if len(objs) != 12 || objs[0].Key != "list/00.txt" {
			t.Fatalf("list = %d objects, first %+v", len(objs), objs)
		}
		if err := c.Delete(ctx, cfg, "list/00.txt"); err != nil {
			t.Fatal(err)
		}
		if err := c.Delete(ctx, cfg, "list/00.txt"); err != nil {
			t.Fatalf("second delete must be a no-op: %v", err)
		}
		objs, _ = c.List(ctx, cfg, "list/")
		if len(objs) != 11 {
			t.Fatalf("after delete: %d", len(objs))
		}
	})

	t.Run("sas token", func(t *testing.T) {
		qp, err := sas.AccountSignatureValues{
			Protocol:      sas.ProtocolHTTPSandHTTP,
			ExpiryTime:    time.Now().Add(time.Hour),
			Permissions:   (&sas.AccountPermissions{Read: true, Write: true, Delete: true, List: true, Create: true}).String(),
			ResourceTypes: (&sas.AccountResourceTypes{Container: true, Object: true}).String(),
		}.SignWithSharedKey(cred)
		if err != nil {
			t.Fatal(err)
		}
		sasCfg := map[string]string{
			cfgAccountName: azuriteAccount, cfgContainer: "backups", cfgAuthMethod: authSAS,
			cfgSASToken: qp.Encode(), cfgEndpoint: endpoint,
		}
		if err := c.Test(ctx, sasCfg); err != nil {
			t.Fatal(err)
		}
		if err := c.Upload(ctx, sasCfg, "sas.txt", strings.NewReader("via sas")); err != nil {
			t.Fatal(err)
		}
	})

	t.Run("actionable failures", func(t *testing.T) {
		missing := map[string]string{}
		for k, v := range cfg {
			missing[k] = v
		}
		missing[cfgContainer] = "no-such-container"
		if err := c.Test(ctx, missing); !errors.Is(err, errContainerMissing) {
			t.Fatalf("missing container: %v", err)
		}
		bad := map[string]string{}
		for k, v := range cfg {
			bad[k] = v
		}
		bad[cfgAccountKey] = "d3Jvbmcta2V5LXdyb25nLWtleS13cm9uZy1rZXk="
		if err := c.Test(ctx, bad); !errors.Is(err, errAuth) {
			t.Fatalf("wrong key: %v", err)
		}
	})
}
