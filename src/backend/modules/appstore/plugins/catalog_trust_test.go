// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package plugins

import (
	"context"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/therealmcsparrow/mcharbor/core/catalogtrust"
	coredb "github.com/therealmcsparrow/mcharbor/core/db"
	"github.com/therealmcsparrow/mcharbor/core/i18n"
)

const trustTestCatalog = "https://catalog.test.invalid/Plugins"

// trustTestKey derives throwaway keys from fixed seeds; "test-root" is the dev/test root and is
// never baked into a host build.
func trustTestKey(name string) ed25519.PrivateKey {
	seed := sha256.Sum256([]byte("mcharbor-plugins-trust-test-only:" + name))
	return ed25519.NewKeyFromSeed(seed[:])
}

type trustFixture struct {
	root, release, stamp ed25519.PrivateKey
	files                map[string][]byte
	tarball              []byte
}

type mapFetcher map[string][]byte

func (m mapFetcher) Fetch(_ context.Context, path string) ([]byte, error) {
	if b, ok := m[path]; ok {
		return b, nil
	}
	return nil, catalogtrust.ErrNotFound
}

func trustHexSum(b []byte) string {
	s := sha256.Sum256(b)
	return hex.EncodeToString(s[:])
}

func signedEnvelope(t *testing.T, typ string, v any, keys ...ed25519.PrivateKey) []byte {
	t.Helper()
	payload, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	env, err := catalogtrust.SignEnvelope(typ, payload, keys...)
	if err != nil {
		t.Fatal(err)
	}
	return env
}

func newTrustFixture(t *testing.T) *trustFixture {
	t.Helper()
	fx := &trustFixture{root: trustTestKey("test-root"), release: trustTestKey("release"), stamp: trustTestKey("timestamp"),
		files: map[string][]byte{}, tarball: []byte("\x1f\x8b fake plugin tarball")}
	keys := map[string]catalogtrust.KeyDecl{}
	role := func(k ed25519.PrivateKey) catalogtrust.RoleDecl {
		pub := k.Public().(ed25519.PublicKey)
		id := catalogtrust.KeyID(pub)
		keys[id] = catalogtrust.KeyDecl{Ed25519: base64.StdEncoding.EncodeToString(pub)}
		return catalogtrust.RoleDecl{KeyIDs: []string{id}, Threshold: 1}
	}
	rp := catalogtrust.RootPayload{Type: "root", Version: 1, Expires: time.Now().Add(catalogtrust.RootLifetime).UTC().Format(time.RFC3339),
		Catalog: trustTestCatalog, Keys: keys,
		Roles: map[string]catalogtrust.RoleDecl{"root": role(fx.root), "release": role(fx.release), "timestamp": role(fx.stamp)}}
	fx.files["root.pin"] = signedEnvelope(t, catalogtrust.RootPayloadType, rp, fx.root)
	return fx
}

// publish writes an index with one plugin row and its snapshot and timestamp.
func (fx *trustFixture) publish(t *testing.T, version int64, snapshotKey ed25519.PrivateKey) {
	t.Helper()
	sig := base64.StdEncoding.EncodeToString(ed25519.Sign(fx.release, fx.tarball))
	index := []byte(`[{"slug":"addon-trusttest","name":"Trust test","versions":[{"version":"2026.12.01","build":"202612041530",` +
		`"download_url":"` + trustTestCatalog + `/files/addon-trusttest-2026.12.01.tar.gz","checksum":"` + trustHexSum(fx.tarball) +
		`","signature":"` + sig + `"}]}]`)
	fx.files["index.json"] = index
	fx.files["snapshot.json"] = signedEnvelope(t, catalogtrust.SnapshotPayloadType, catalogtrust.SnapshotPayload{
		Type: "snapshot", Version: version, RootVersion: 1,
		Index: catalogtrust.IndexMeta{Path: "index.json", SHA256: trustHexSum(index), Length: int64(len(index))}}, snapshotKey)
	fx.files["timestamp.json"] = signedEnvelope(t, catalogtrust.TimestampPayloadType, catalogtrust.TimestampPayload{
		Type: "timestamp", Version: version + 1, Expires: time.Now().Add(catalogtrust.TimestampLifetime).UTC().Format(time.RFC3339), RootVersion: 1,
		Index: catalogtrust.IndexPointer{Version: version, SHA256: trustHexSum(index), Length: int64(len(index))}}, fx.stamp)
}

func trustTestService(t *testing.T, fx *trustFixture, floor int64) *Service {
	t.Helper()
	database, err := coredb.OpenSQLite(filepath.Join(t.TempDir(), "p.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := database.Close(); err != nil {
			t.Errorf("close sqlite: %v", err)
		}
	})
	if err := coredb.Migrate(database, coredb.DriverSQLite); err != nil {
		t.Fatal(err)
	}
	resolver := catalogResolverFunc(func(_ context.Context, kind string) ([]PluginSource, error) {
		if kind != "plugin" {
			return nil, nil
		}
		return []PluginSource{{Name: "official", URL: trustTestCatalog + "/index.json"}}, nil
	})
	svc := NewService(database, resolver, "")
	svc.useTrust(catalogtrust.Pins{Root: fx.files["root.pin"], Floor: floor}, func(string) catalogtrust.Fetcher { return mapFetcher(fx.files) })
	return svc
}

func TestOfficialCatalogIsVerifiedAndPersisted(t *testing.T) {
	fx := newTrustFixture(t)
	fx.publish(t, 202612041530, fx.release)
	svc := trustTestService(t, fx, 202612041530)

	entries, err := svc.listCatalogAll(context.Background())
	if err != nil || len(entries) != 1 || entries[0].Slug != "addon-trusttest" {
		t.Fatalf("verified catalog: entries=%v err=%v", entries, err)
	}
	keys, verified := svc.trustForURL(entries[0].Versions[0].DownloadURL)
	if !verified || len(keys) != 1 || !keys[0].Equal(fx.release.Public()) {
		t.Fatalf("trustForURL: verified=%v keys=%d", verified, len(keys))
	}
	status, err := svc.CatalogTrust(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(status.Sources) != 1 || status.Sources[0].State != TrustStateVerified || status.Sources[0].IndexVersion != 202612041530 {
		t.Fatalf("status: %+v", status)
	}

	// The accepted copy survives a refused refresh, from the database.
	fx.publish(t, 202612041600, trustTestKey("not-listed"))
	entries, err = svc.listCatalogAll(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 {
		t.Fatalf("refused refresh must serve the stored copy, got %d entries", len(entries))
	}
	after, err := svc.CatalogTrust(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	got := after.Sources[0]
	if got.State != TrustStateStoredCopy || got.Reason != "untrusted_key" || got.Code != string(ErrPluginCatalogUntrustedKey) || !got.UsingStoredCopy {
		t.Fatalf("status after refusal: %+v", got)
	}
}

func TestRefusedOfficialCatalogContributesNothing(t *testing.T) {
	fx := newTrustFixture(t)
	fx.publish(t, 202612041530, trustTestKey("not-listed"))
	svc := trustTestService(t, fx, 202612041530)

	entries, err := svc.listCatalogAll(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 0 {
		t.Fatalf("a refused catalog with no stored copy contributed %d entries", len(entries))
	}
	if !svc.officialRefused() {
		t.Fatal("officialRefused must report the refusal so Reconcile keeps every installed build")
	}
	if _, verified := svc.trustForURL(trustTestCatalog + "/files/addon-trusttest-2026.12.01.tar.gz"); verified {
		t.Fatal("a URL from a refused index must not count as verified")
	}
}

func TestInstallerVerifiedRowNeedsTheSignedChecksum(t *testing.T) {
	fx := newTrustFixture(t)
	fx.publish(t, 202612041530, fx.release)
	svc := trustTestService(t, fx, 0)
	if _, err := svc.listCatalogAll(context.Background()); err != nil {
		t.Fatal(err)
	}
	d := &DefaultInstaller{svc: svc}
	url := trustTestCatalog + "/files/addon-trusttest-2026.12.01.tar.gz"

	signed, err := d.verifyTarball(context.Background(), Source{URL: url, AllowUnsigned: true}, fx.tarball)
	if err != nil || !signed {
		t.Fatalf("genuine tarball from a verified row: signed=%v err=%v", signed, err)
	}

	tampered := append([]byte(nil), fx.tarball...)
	tampered[len(tampered)-1] ^= 1
	other := trustTestKey("attacker")
	forged := base64.StdEncoding.EncodeToString(ed25519.Sign(other, tampered))
	signed, err = d.verifyTarball(context.Background(), Source{URL: url, Signature: forged, Checksum: trustHexSum(tampered), AllowUnsigned: true}, tampered)
	if !errors.Is(err, ErrSignatureInvalid) || signed {
		t.Fatalf("tampered tarball with request-supplied checksum and signature: signed=%v err=%v", signed, err)
	}
}

func TestCatalogTrustRouteTranslatesTheReason(t *testing.T) {
	fx := newTrustFixture(t)
	fx.publish(t, 202612041530, trustTestKey("not-listed"))
	svc := trustTestService(t, fx, 202612041530)
	h := NewHandler(nil, svc, nil)

	r := httptest.NewRequest(http.MethodGet, "/appstore/plugins/catalog/trust", nil)
	r.Header.Set("Accept-Language", "nl")
	w := httptest.NewRecorder()
	i18n.Middleware(h.catalogTrustHandler(nil)).ServeHTTP(w, r)
	if w.Code != http.StatusOK {
		t.Fatalf("trust route: %d %s", w.Code, w.Body.String())
	}
	var env struct {
		Data CatalogTrustStatus `json:"data"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &env); err != nil {
		t.Fatal(err)
	}
	if len(env.Data.Sources) != 1 {
		t.Fatalf("sources: %+v", env.Data)
	}
	s := env.Data.Sources[0]
	if s.State != TrustStateRefused || s.Code != string(ErrPluginCatalogUntrustedKey) || !strings.Contains(s.Message, "sleutel") {
		t.Fatalf("want the Dutch untrusted-key message, got %+v", s)
	}
}

type trustLogLines struct{ lines []string }

func (l *trustLogLines) Info(msg string, _ ...any)  { l.lines = append(l.lines, "info "+msg) }
func (l *trustLogLines) Warn(msg string, _ ...any)  { l.lines = append(l.lines, "warn "+msg) }
func (l *trustLogLines) Error(msg string, _ ...any) { l.lines = append(l.lines, "error "+msg) }

// TestReconcileStopsOnARefusedCatalog: a refused official catalog is not an empty one, so Reconcile
// makes no per-plugin decision at all rather than reading every official plugin as dropped.
func TestReconcileStopsOnARefusedCatalog(t *testing.T) {
	fx := newTrustFixture(t)
	fx.publish(t, 202612041530, trustTestKey("not-listed"))
	svc := trustTestService(t, fx, 202612041530)
	if _, err := svc.InsertInstalledRowWithBuild(context.Background(), "addon-trusttest", "2026.11.01", "202611010000", "Trust test", "", "", true); err != nil {
		t.Fatal(err)
	}
	log := &trustLogLines{}
	NewHandler(nil, svc, nil).Reconcile(context.Background(), log)
	joined := strings.Join(log.lines, "\n")
	if !strings.Contains(joined, "error plugins: catalog refused") {
		t.Fatalf("Reconcile did not report the refusal:\n%s", joined)
	}
	if strings.Contains(joined, "no catalog artifact") || strings.Contains(joined, "repair") {
		t.Fatalf("Reconcile judged installed plugins against a refused catalog:\n%s", joined)
	}
}
