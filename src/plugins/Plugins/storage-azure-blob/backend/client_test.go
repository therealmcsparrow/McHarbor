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
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/Azure/azure-sdk-for-go/sdk/azcore"
	"github.com/Azure/azure-sdk-for-go/sdk/azcore/policy"
	"github.com/Azure/azure-sdk-for-go/sdk/azidentity"
	"github.com/therealmcsparrow/mcharbor/core/plugin"
)

func testClient() *azureClient {
	return &azureClient{env: clientEnv{retries: -1, blockSize: 1 << 20, concurrency: 2, now: func() time.Time { return fixedNow }}}
}

func ctxT(t *testing.T) context.Context {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	t.Cleanup(cancel)
	return ctx
}

// fixture starts the fake and returns a config pointing at it.
func fixture(t *testing.T, extra map[string]string) (*fakeBlob, map[string]string) {
	t.Helper()
	f := newFakeBlob("backups")
	srv := f.start()
	t.Cleanup(srv.Close)
	cfg := baseCfg(map[string]string{cfgEndpoint: srv.URL})
	for k, v := range extra {
		cfg[k] = v
	}
	return f, cfg
}

func TestAccountKeyAuthSignsWithSharedKey(t *testing.T) {
	f, cfg := fixture(t, nil)
	if err := testClient().Test(ctxT(t), cfg); err != nil {
		t.Fatal(err)
	}
	reqs := f.calls("GET", "")
	if len(reqs) != 1 || !strings.HasPrefix(reqs[0].auth, "SharedKey myaccount:") {
		t.Fatalf("want one SharedKey request, got %+v", reqs)
	}
}

func TestSASAuthSendsTokenInQueryOnly(t *testing.T) {
	f, cfg := fixture(t, map[string]string{cfgAuthMethod: authSAS, cfgSASToken: "?sv=2022-11-02&sig=THESIG&se=2027-01-01T00:00:00Z", cfgAccountKey: ""})
	if err := testClient().Test(ctxT(t), cfg); err != nil {
		t.Fatal(err)
	}
	reqs := f.calls("GET", "")
	if len(reqs) != 1 {
		t.Fatalf("want one request, got %d", len(reqs))
	}
	if reqs[0].auth != "" {
		t.Fatalf("SAS must not send an Authorization header, got %q", reqs[0].auth)
	}
	if got := reqs[0].query["sig"]; len(got) != 1 || got[0] != "THESIG" {
		t.Fatalf("sig query = %v", got)
	}
}

type fakeCred struct{ token string }

func (c fakeCred) GetToken(context.Context, policy.TokenRequestOptions) (azcore.AccessToken, error) {
	return azcore.AccessToken{Token: c.token, ExpiresOn: time.Now().Add(time.Hour)}, nil
}

func TestEntraAuthUsesServicePrincipalBearerToken(t *testing.T) {
	f := newFakeBlob("backups")
	srv := httptest.NewTLSServer(f) // a bearer token is only ever sent over TLS
	t.Cleanup(srv.Close)

	var gotCfg azureConfig
	var gotOpts *azidentity.ClientSecretCredentialOptions
	c := testClient()
	c.env.transport = srv.Client()
	c.env.newEntra = func(ac azureConfig, o *azidentity.ClientSecretCredentialOptions) (azcore.TokenCredential, error) {
		gotCfg, gotOpts = ac, o
		return fakeCred{token: "entra-token"}, nil
	}
	cfg := baseCfg(map[string]string{
		cfgEndpoint: srv.URL, cfgAuthMethod: authEntraID, cfgAccountKey: "",
		cfgTenantID: "tenant-1", cfgClientID: "client-1", cfgClientSecret: "secret-1",
		cfgAuthorityHost: "https://login.microsoftonline.us/",
	})
	if err := c.Test(ctxT(t), cfg); err != nil {
		t.Fatal(err)
	}
	if gotCfg.tenantID != "tenant-1" || gotCfg.clientID != "client-1" || gotCfg.clientSecret != "secret-1" {
		t.Fatalf("credential built from %+v", gotCfg)
	}
	if gotOpts.Cloud.ActiveDirectoryAuthorityHost != "https://login.microsoftonline.us/" {
		t.Fatalf("authority host not passed on: %q", gotOpts.Cloud.ActiveDirectoryAuthorityHost)
	}
	reqs := f.calls("GET", "")
	if len(reqs) != 1 || reqs[0].auth != "Bearer entra-token" {
		t.Fatalf("want a Bearer request, got %+v", reqs)
	}
}

func TestDefaultEntraCredentialIsClientSecretCredential(t *testing.T) {
	cred, err := defaultEntraCredential(azureConfig{tenantID: "00000000-0000-0000-0000-000000000000", clientID: "c", clientSecret: "s"}, &azidentity.ClientSecretCredentialOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := cred.(*azidentity.ClientSecretCredential); !ok {
		t.Fatalf("got %T", cred)
	}
}

func TestEndpointOverrideIsHonoured(t *testing.T) {
	f := newFakeBlob("backups")
	f.basePath = "/devstoreaccount1"
	srv := f.start()
	t.Cleanup(srv.Close)
	cfg := baseCfg(map[string]string{cfgEndpoint: srv.URL + "/devstoreaccount1"})
	if err := testClient().Upload(ctxT(t), cfg, "a.txt", strings.NewReader("hi")); err != nil {
		t.Fatal(err)
	}
	if string(f.blobs["a.txt"]) != "hi" {
		t.Fatalf("blobs = %v", f.blobs)
	}
	if p := f.calls("PUT", "*")[0].path; p != "/devstoreaccount1/backups/a.txt" {
		t.Fatalf("request path = %s", p)
	}
}

func TestPrefixAppliedToUploadDownloadDeleteList(t *testing.T) {
	f, cfg := fixture(t, map[string]string{cfgPrefix: "prod/daily"})
	c, ctx := testClient(), ctxT(t)
	if err := c.Upload(ctx, cfg, "2026/a.bin", strings.NewReader("one")); err != nil {
		t.Fatal(err)
	}
	if _, ok := f.blobs["prod/daily/2026/a.bin"]; !ok {
		t.Fatalf("blob not stored under prefix: %v", f.blobs)
	}
	rc, err := c.Download(ctx, cfg, "2026/a.bin")
	if err != nil {
		t.Fatal(err)
	}
	b, _ := io.ReadAll(rc)
	_ = rc.Close()
	if string(b) != "one" {
		t.Fatalf("download = %q", b)
	}
	f.blobs["other/x"] = []byte("not ours")
	objs, err := c.List(ctx, cfg, "2026/")
	if err != nil {
		t.Fatal(err)
	}
	if len(objs) != 1 || objs[0].Key != "2026/a.bin" || objs[0].Size != 3 {
		t.Fatalf("list = %+v", objs)
	}
	if got := f.calls("GET", "list")[0].query["prefix"][0]; got != "prod/daily/2026/" {
		t.Fatalf("list prefix sent = %q", got)
	}
	if err := c.Delete(ctx, cfg, "2026/a.bin"); err != nil {
		t.Fatal(err)
	}
	if _, ok := f.blobs["prod/daily/2026/a.bin"]; ok {
		t.Fatal("blob still present after delete")
	}
	if _, ok := f.blobs["other/x"]; !ok {
		t.Fatal("delete touched a blob outside the prefix")
	}
}

// streamReader hides Len and Seek, so the SDK sees a plain stream and cannot size it up front.
type streamReader struct{ r io.Reader }

func (s streamReader) Read(p []byte) (int, error) { return s.r.Read(p) }

func TestUploadStreamsLargeInputInBlocks(t *testing.T) {
	f, cfg := fixture(t, nil)
	data := make([]byte, 3<<20+512<<10) // 3.5 MiB with a 1 MiB block size
	rand.New(rand.NewSource(7)).Read(data)

	if err := testClient().Upload(ctxT(t), cfg, "big.bin", streamReader{bytes.NewReader(data)}); err != nil {
		t.Fatal(err)
	}
	if got := f.blobs["big.bin"]; sha256.Sum256(got) != sha256.Sum256(data) {
		t.Fatalf("stored blob differs: %d bytes vs %d", len(got), len(data))
	}
	blocks := f.calls("PUT", "block")
	if len(blocks) < 4 {
		t.Fatalf("want at least 4 staged blocks, got %d", len(blocks))
	}
	for _, b := range blocks {
		if b.bodyLen > 1<<20 {
			t.Fatalf("a request carried %d bytes, more than one block", b.bodyLen)
		}
	}
	if len(f.calls("PUT", "blocklist")) != 1 {
		t.Fatal("blocks were not committed with one Put Block List")
	}
}

func TestSmallUploadIsOneRequest(t *testing.T) {
	f, cfg := fixture(t, nil)
	if err := testClient().Upload(ctxT(t), cfg, "small", streamReader{strings.NewReader("tiny")}); err != nil {
		t.Fatal(err)
	}
	if len(f.calls("PUT", "block")) != 0 || string(f.blobs["small"]) != "tiny" {
		t.Fatalf("small blob should use Put Blob: blocks=%d blobs=%v", len(f.calls("PUT", "block")), f.blobs)
	}
}

func TestEmptyUploadCreatesEmptyBlob(t *testing.T) {
	f, cfg := fixture(t, nil)
	if err := testClient().Upload(ctxT(t), cfg, "empty", streamReader{strings.NewReader("")}); err != nil {
		t.Fatal(err)
	}
	if b, ok := f.blobs["empty"]; !ok || len(b) != 0 {
		t.Fatalf("empty blob not stored: %v", f.blobs)
	}
}

func TestListFollowsContinuationMarkers(t *testing.T) {
	f, cfg := fixture(t, nil)
	for i := 0; i < 5; i++ {
		f.blobs[fmt.Sprintf("n/%02d", i)] = []byte("x")
	}
	c := testClient()
	c.env.pageSize = 2
	objs, err := c.List(ctxT(t), cfg, "n/")
	if err != nil {
		t.Fatal(err)
	}
	if len(objs) != 5 {
		t.Fatalf("want 5 objects across pages, got %d: %+v", len(objs), objs)
	}
	pages := f.calls("GET", "list")
	if len(pages) != 3 {
		t.Fatalf("want 3 page requests, got %d", len(pages))
	}
	if m := pages[1].query["marker"]; len(m) != 1 || m[0] != "page-2" {
		t.Fatalf("second page marker = %v", m)
	}
	if m := pages[2].query["marker"]; len(m) != 1 || m[0] != "page-4" {
		t.Fatalf("third page marker = %v", m)
	}
}

func TestDeleteMissingBlobIsNoOp(t *testing.T) {
	_, cfg := fixture(t, nil)
	if err := testClient().Delete(ctxT(t), cfg, "never-existed"); err != nil {
		t.Fatalf("delete of a missing blob must succeed: %v", err)
	}
}

func TestDeleteLeavesSnapshotsAndReportsThem(t *testing.T) {
	f, cfg := fixture(t, nil)
	f.blobs["snap"] = []byte("x")
	f.snapshots["snap"] = true
	err := testClient().Delete(ctxT(t), cfg, "snap")
	if !errors.Is(err, errSnapshots) {
		t.Fatalf("want errSnapshots, got %v", err)
	}
	for _, r := range f.calls("DELETE", "*") {
		if r.header.Get("x-ms-delete-snapshots") != "" {
			t.Fatal("delete must not ask Azure to remove snapshots")
		}
	}
}

func TestDownloadMissingBlobReportsIt(t *testing.T) {
	_, cfg := fixture(t, nil)
	_, err := testClient().Download(ctxT(t), cfg, "nope")
	if !errors.Is(err, errBlobMissing) {
		t.Fatalf("want errBlobMissing, got %v", err)
	}
}

func TestTestReportsActionableErrors(t *testing.T) {
	t.Run("container missing", func(t *testing.T) {
		f, cfg := fixture(t, nil)
		f.containerGone = true
		err := testClient().Test(ctxT(t), cfg)
		if !errors.Is(err, errContainerMissing) || !strings.Contains(err.Error(), `"backups"`) {
			t.Fatalf("got %v", err)
		}
	})
	t.Run("authentication failed", func(t *testing.T) {
		f, cfg := fixture(t, nil)
		f.denyCode = "AuthenticationFailed"
		err := testClient().Test(ctxT(t), cfg)
		if !errors.Is(err, errAuth) || !strings.Contains(err.Error(), "account key") {
			t.Fatalf("got %v", err)
		}
	})
	t.Run("authenticated but not permitted", func(t *testing.T) {
		f, cfg := fixture(t, nil)
		f.denyCode = "AuthorizationPermissionMismatch"
		err := testClient().Test(ctxT(t), cfg)
		if !errors.Is(err, errPermission) || !strings.Contains(err.Error(), "Storage Blob Data Contributor") {
			t.Fatalf("got %v", err)
		}
	})
	t.Run("network", func(t *testing.T) {
		l, err := net.Listen("tcp", "127.0.0.1:0")
		if err != nil {
			t.Fatal(err)
		}
		addr := l.Addr().String()
		_ = l.Close() // nothing listens here now
		cfg := baseCfg(map[string]string{cfgEndpoint: "http://" + addr})
		err = testClient().Test(ctxT(t), cfg)
		if !errors.Is(err, errNetwork) || !strings.Contains(err.Error(), addr) {
			t.Fatalf("got %v", err)
		}
	})
	t.Run("config error before any request", func(t *testing.T) {
		f, cfg := fixture(t, map[string]string{cfgAccountKey: ""})
		var ce *configError
		if err := testClient().Test(ctxT(t), cfg); !errors.As(err, &ce) {
			t.Fatalf("got %v", err)
		}
		if len(f.reqs) != 0 {
			t.Fatal("an invalid config must not reach the network")
		}
	})
}

func TestTestStepsRoundTrip(t *testing.T) {
	f, cfg := fixture(t, nil)
	steps, err := testClient().TestSteps(ctxT(t), cfg)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"connect", "write", "change", "delete"}
	if len(steps) != len(want) {
		t.Fatalf("steps = %+v", steps)
	}
	for i, s := range steps {
		if s.Name != want[i] || s.Status != "pass" || s.Latency == "" {
			t.Fatalf("step %d = %+v", i, s)
		}
	}
	if len(f.blobs) != 0 {
		t.Fatalf("probe blob left behind: %v", f.blobs)
	}
}

func TestTestStepsStopsAtFirstFailure(t *testing.T) {
	f, cfg := fixture(t, nil)
	f.containerGone = true
	steps, err := testClient().TestSteps(ctxT(t), cfg)
	if err != nil {
		t.Fatal(err)
	}
	if len(steps) != 1 || steps[0].Name != "connect" || steps[0].Status != "fail" || !strings.Contains(steps[0].Detail, "container") {
		t.Fatalf("steps = %+v", steps)
	}
}

func TestClassifyNeverLeaksCredentials(t *testing.T) {
	c, err := parseConfig(baseCfg(nil), fixedNow)
	if err != nil {
		t.Fatal(err)
	}
	got := classify(c, errors.New("dial failed for key "+testKey))
	if !errors.Is(got, errNetwork) {
		t.Fatalf("class lost: %v", got)
	}
	if strings.Contains(got.Error(), testKey) {
		t.Fatalf("credential leaked: %v", got)
	}
}

func TestRefusedAddresses(t *testing.T) {
	for addr, want := range map[string]bool{
		"169.254.169.254:80": true, "100.100.100.200:80": true, "0.0.0.0:80": true,
		"[fe80::1]:80": true, "[::ffff:169.254.169.254]:80": true,
		"127.0.0.1:10000": false, "10.0.0.5:443": false, "52.1.1.1:443": false,
	} {
		err := refuseMetadata("tcp", addr, nil)
		if (err != nil) != want {
			t.Errorf("%s refused=%v, want %v", addr, err != nil, want)
		}
	}
}

func TestSchemaFlagsSecretsAndMatchesLocales(t *testing.T) {
	secret := map[string]bool{cfgAccountKey: true, cfgSASToken: true, cfgClientSecret: true}
	seen := map[string]bool{}
	for _, f := range azureConfigSchema() {
		if seen[f.Key] {
			t.Fatalf("duplicate key %s", f.Key)
		}
		seen[f.Key] = true
		if secret[f.Key] != f.Secret || secret[f.Key] != (f.Type == "secret") {
			t.Errorf("%s: Secret=%v Type=%s", f.Key, f.Secret, f.Type)
		}
	}
	for k := range secret {
		if !seen[k] {
			t.Errorf("secret field %s not declared", k)
		}
	}
}

var _ plugin.RicherStorageTester = (*azureClient)(nil)
