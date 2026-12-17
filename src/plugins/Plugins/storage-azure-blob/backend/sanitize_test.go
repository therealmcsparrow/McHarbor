// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package main

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"
)

// A SAS token with characters that percent-encode, so a leak can show up raw,
// single-encoded or double-encoded.
const (
	sasSecret = "SECRETsig+/value=="
	sasToken  = "sv=2022-11-02&se=2027-01-01T00%3A00%3A00Z&sr=c&sp=rwdl&skoid=OBJECTID1234&sig=SECRETsig%2B%2Fvalue%3D%3D"
)

func sasCfg(extra map[string]string) map[string]string {
	cfg := baseCfg(map[string]string{cfgAuthMethod: authSAS, cfgSASToken: sasToken, cfgAccountKey: ""})
	for k, v := range extra {
		cfg[k] = v
	}
	return cfg
}

// assertNoSAS fails when any form of the token's secret parts is in text.
func assertNoSAS(t *testing.T, text string) {
	t.Helper()
	for _, leak := range []string{
		"SECRETsig", sasSecret, url.QueryEscape(sasSecret), "OBJECTID1234", "sig=S", "sig%3DS", "sig%253DS",
	} {
		if strings.Contains(text, leak) {
			t.Fatalf("error text leaks %q: %s", leak, text)
		}
	}
}

func assertNotURLError(t *testing.T, err error) {
	t.Helper()
	var ue *url.Error
	if errors.As(err, &ue) {
		t.Fatalf("a *url.Error (full request URL) is reachable from the returned error: %v", err)
	}
}

func TestRefusedAddressErrorDoesNotLeakSAS(t *testing.T) {
	cfg := sasCfg(map[string]string{cfgEndpoint: "http://169.254.169.254"})
	err := testClient().Test(ctxT(t), cfg)
	if !errors.Is(err, errDestinationRefused) {
		t.Fatalf("want the refused-destination class, got %v", err)
	}
	assertNoSAS(t, err.Error())
	assertNotURLError(t, err)
}

func TestDeadlineAndCancelErrorsDoNotLeakSAS(t *testing.T) {
	release := make(chan struct{})
	hang := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select {
		case <-r.Context().Done():
		case <-release:
		}
	}))
	t.Cleanup(hang.Close)
	t.Cleanup(func() { close(release) }) // runs first, so Close is not left waiting on a stuck handler
	cfg := sasCfg(map[string]string{cfgEndpoint: hang.URL})

	dctx, cancel := context.WithTimeout(context.Background(), 80*time.Millisecond)
	defer cancel()
	err := testClient().Test(dctx, cfg)
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("deadline class lost: %v", err)
	}
	assertNoSAS(t, err.Error())
	assertNotURLError(t, err)

	cctx, ccancel := context.WithCancel(context.Background())
	time.AfterFunc(80*time.Millisecond, ccancel)
	err = testClient().Upload(cctx, cfg, "x", strings.NewReader("data"))
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("cancel class lost: %v", err)
	}
	assertNoSAS(t, err.Error())
	assertNotURLError(t, err)
}

func TestNetworkErrorDoesNotLeakSAS(t *testing.T) {
	err := testClient().Test(ctxT(t), sasCfg(map[string]string{cfgEndpoint: "http://127.0.0.1:1"}))
	if !errors.Is(err, errNetwork) {
		t.Fatalf("got %v", err)
	}
	assertNoSAS(t, err.Error())
	assertNotURLError(t, err)
}

type failingReader struct{ err error }

func (f failingReader) Read([]byte) (int, error) { return 0, f.err }
func (f failingReader) Close() error             { return nil }

func TestDownloadReadErrorsAreSanitised(t *testing.T) {
	c, err := parseConfig(sasCfg(nil), fixedNow)
	if err != nil {
		t.Fatal(err)
	}
	raw := &url.Error{Op: "Get", URL: "https://myaccount.blob.core.windows.net/backups/a?" + sasToken, Err: io.ErrUnexpectedEOF}
	r := &sanitizedReader{rc: failingReader{err: raw}, cfg: c}
	_, rerr := r.Read(make([]byte, 8))
	if rerr == nil {
		t.Fatal("expected a read error")
	}
	assertNoSAS(t, rerr.Error())
	assertNotURLError(t, rerr)

	r = &sanitizedReader{rc: failingReader{err: io.EOF}, cfg: c}
	if _, rerr = r.Read(make([]byte, 8)); rerr != io.EOF {
		t.Fatalf("EOF must pass through unchanged, got %v", rerr)
	}
}

func TestRedactStripsReorderedAndEncodedQueries(t *testing.T) {
	c, err := parseConfig(sasCfg(nil), fixedNow)
	if err != nil {
		t.Fatal(err)
	}
	// The SDK sorts and re-encodes the query; the stored token string never appears verbatim.
	reordered := `Get "https://a.blob.core.windows.net/c?restype=container&sig=SECRETsig%252B%252Fvalue%253D%253D&sv=2022-11-02&skoid=OBJECTID1234"`
	encoded := `https%3A%2F%2Fa%2Fc%3Fsig%3DSECRETsig%252B&se%3D2027`
	for _, in := range []string{reordered, encoded, "sig=SECRETsig"} {
		assertNoSAS(t, c.redact(in))
	}
}

func TestEntraOverPlainHTTPIsAClearConfigError(t *testing.T) {
	cfg := baseCfg(map[string]string{
		cfgAuthMethod: authEntraID, cfgAccountKey: "", cfgTenantID: "t", cfgClientID: "c", cfgClientSecret: "s",
		cfgEndpoint: "http://127.0.0.1:10000/devstoreaccount1",
	})
	_, err := parseConfig(cfg, fixedNow)
	var ce *configError
	if !errors.As(err, &ce) || !strings.Contains(err.Error(), "Entra ID needs an https endpoint") {
		t.Fatalf("got %v", err)
	}
	if err := testClient().Test(ctxT(t), cfg); !errors.As(err, &ce) {
		t.Fatalf("Test must refuse before any request: %v", err)
	}
}

func TestSDKBearerOverHTTPIsClassified(t *testing.T) {
	c, _ := parseConfig(baseCfg(nil), fixedNow)
	err := classify(c, errors.New("authenticated requests are not permitted for non TLS protected (https) endpoints"))
	if !errors.Is(err, errEntraTLS) || !strings.Contains(err.Error(), "https") {
		t.Fatalf("got %v", err)
	}
}
