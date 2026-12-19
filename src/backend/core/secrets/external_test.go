// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package secrets

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

type fakeCaller struct {
	value string
	err   error
	delay time.Duration
	calls atomic.Int32
	last  atomic.Pointer[ExternalRef]
}

func (f *fakeCaller) FetchExternal(ctx context.Context, ref ExternalRef, _ ResolveScope) (string, error) {
	f.calls.Add(1)
	f.last.Store(&ref)
	if f.delay > 0 {
		time.Sleep(f.delay)
	}
	return f.value, f.err
}

func (f *fakeCaller) ApproveExternal(context.Context, ExternalRef, ExternalResource) error {
	return f.err
}

func (f *fakeCaller) SourceEnvironment(context.Context, string) (string, bool, error) {
	return "", true, nil
}

func (f *fakeCaller) RebindExternal(context.Context, string, string, string) error { return f.err }

func (f *fakeCaller) ForgetExternal(context.Context, string, string) error { return f.err }

func (f *fakeCaller) ExternalApproved(context.Context, ExternalRef, ExternalResource) (bool, error) {
	return false, f.err
}

func (f *fakeCaller) RevokeExternal(context.Context, ExternalRef, ExternalResource) error {
	return f.err
}

func withCaller(t *testing.T, svc *Service, c SecretSourceCaller) {
	t.Helper()
	reg := NewCallerRegistry()
	if c != nil {
		if err := reg.Register(c); err != nil {
			t.Fatal(err)
		}
	}
	svc.external = reg
}

func TestParseReferencesExternal(t *testing.T) {
	cases := []struct {
		name      string
		in        string
		wantNames []string
		wantText  string
	}{
		{"an external reference with a field", "${secret:ext://vault-prod/db/creds#password}",
			[]string{"ext://vault-prod/db/creds#password"}, "${secret:ext://vault-prod/db/creds#password}"},
		{"an external reference beside a vault one", "${secret:USER}:${secret:ext://bao/app}",
			[]string{"USER", "ext://bao/app"}, "${secret:USER}:${secret:ext://bao/app}"},
		{"an escaped external reference is literal", "$${secret:ext://bao/app}", nil, "${secret:ext://bao/app}"},
		{"no path is not a reference", "${secret:ext://bao}", nil, "${secret:ext://bao}"},
		{"a parent segment is not a reference", "${secret:ext://bao/../etc}", nil, "${secret:ext://bao/../etc}"},
		{"an empty field is not a reference", "${secret:ext://bao/app#}", nil, "${secret:ext://bao/app#}"},
		{"an uppercase source is not a reference", "${secret:ext://Bao/app}", nil, "${secret:ext://Bao/app}"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			names, text := parseReferences(tc.in)
			if !reflect.DeepEqual(names, tc.wantNames) {
				t.Errorf("names = %v, want %v", names, tc.wantNames)
			}
			if text != tc.wantText {
				t.Errorf("text = %q, want %q", text, tc.wantText)
			}
		})
	}
}

func TestParseExternalRef(t *testing.T) {
	ref, ok := ParseExternalRef("ext://vault-prod/kv/data/app#password")
	if !ok {
		t.Fatal("a well-formed reference did not parse")
	}
	want := ExternalRef{Raw: "ext://vault-prod/kv/data/app#password", Source: "vault-prod", Path: "kv/data/app", Field: "password"}
	if ref != want {
		t.Errorf("got %+v, want %+v", ref, want)
	}
	if _, ok := ParseExternalRef("DB_PASSWORD"); ok {
		t.Error("a vault name parsed as external")
	}
	if _, ok := ParseExternalRef("ext:///app"); ok {
		t.Error("an empty source parsed")
	}
}

func TestResolveExternalSubstitutes(t *testing.T) {
	svc, _ := newTestService(t, fakeAuthorizer{global: true})
	mustCreate(t, svc, CreateRequest{Name: "DB_USER", Scope: ScopeGlobal, Value: "admin"})
	caller := &fakeCaller{value: "s3cr3t"}
	withCaller(t, svc, caller)

	got, err := svc.ResolveValue(context.Background(), "${secret:DB_USER}:${secret:ext://bao/db#password}", ResolveScope{}, "DSN")
	if err != nil {
		t.Fatalf("resolving: %v", err)
	}
	if got != "admin:s3cr3t" {
		t.Errorf("got %q", got)
	}
	if ref := caller.last.Load(); ref == nil || ref.Source != "bao" || ref.Path != "db" || ref.Field != "password" {
		t.Errorf("caller saw %+v", ref)
	}
}

func TestResolveExternalWithoutACallerFailsNamingTheSecret(t *testing.T) {
	svc, _ := newTestService(t, fakeAuthorizer{global: true})
	withCaller(t, svc, nil)
	_, err := svc.ResolveValue(context.Background(), "${secret:ext://bao/db}", ResolveScope{}, "PW")
	var ext *ExternalError
	if !errors.As(err, &ext) || ext.Reason != ReasonUnavailable {
		t.Fatalf("want an unavailable ExternalError, got %v", err)
	}
	if !strings.Contains(err.Error(), "ext://bao/db") {
		t.Errorf("the error does not name the secret: %v", err)
	}
}

func TestResolveExternalTimeoutNamesTheSecret(t *testing.T) {
	svc, _ := newTestService(t, fakeAuthorizer{global: true})
	withCaller(t, svc, &fakeCaller{value: "late", delay: 300 * time.Millisecond})
	svc.externalTimeout = 20 * time.Millisecond

	start := time.Now()
	_, err := svc.ResolveValue(context.Background(), "${secret:ext://bao/slow#pw}", ResolveScope{}, "PW")
	if elapsed := time.Since(start); elapsed > 200*time.Millisecond {
		t.Errorf("the timeout did not bound the fetch: took %v", elapsed)
	}
	var ext *ExternalError
	if !errors.As(err, &ext) || ext.Reason != ReasonTimeout {
		t.Fatalf("want a timeout ExternalError, got %v", err)
	}
	if !strings.Contains(err.Error(), "ext://bao/slow#pw") {
		t.Errorf("the error does not name the secret: %v", err)
	}
}

func TestResolveExternalScrubsTheCallersError(t *testing.T) {
	svc, _ := newTestService(t, fakeAuthorizer{global: true})
	withCaller(t, svc, &fakeCaller{err: errors.New("upstream said: token=hvs.SUPERSECRET denied")})
	_, err := svc.ResolveValue(context.Background(), "${secret:ext://bao/db}", ResolveScope{}, "PW")
	if err == nil {
		t.Fatal("a failing fetch resolved")
	}
	if strings.Contains(err.Error(), "SUPERSECRET") {
		t.Errorf("the caller's error text leaked: %v", err)
	}
	if !strings.Contains(err.Error(), "ext://bao/db") {
		t.Errorf("the error does not name the secret: %v", err)
	}
}

func TestResolveExternalKeepsATypedReason(t *testing.T) {
	svc, _ := newTestService(t, fakeAuthorizer{global: true})
	withCaller(t, svc, &fakeCaller{err: &ExternalError{Reason: ReasonNotFound}})
	_, err := svc.ResolveValue(context.Background(), "${secret:ext://bao/gone}", ResolveScope{}, "PW")
	if !errors.Is(err, ErrNotFound) {
		t.Errorf("a not-found fetch should match ErrNotFound: %v", err)
	}
	if !strings.Contains(err.Error(), "ext://bao/gone") {
		t.Errorf("the error does not name the secret: %v", err)
	}
}

// TestOneExternalGrammar holds the allow-list, the link checks and the resolver to the same idea of
// an `ext://` name: what ReferencesIn reports is an external reference exactly when the resolver
// would hand it to a source, and the vault never answers for one.
func TestOneExternalGrammar(t *testing.T) {
	for _, name := range []string{"ext://bao/app/db#pw", "ext://Bao/app", "ext://bao/../x", "ext://op.main/x", "ext://bao/a b", "DB_PASSWORD"} {
		_, parsed := ParseExternalRef(name)
		if ExternalReference(name) != parsed {
			t.Errorf("%q: ExternalReference=%v, ParseExternalRef=%v", name, ExternalReference(name), parsed)
		}
	}
	if got := ReferencesIn("${secret:ext://bao/app#pw}"); len(got) != 1 || !ExternalReference(got[0]) {
		t.Fatalf("ReferencesIn did not report the external reference: %v", got)
	}
	if c := lookupCandidates("ext://bao/app#pw", ResolveScope{EnvironmentID: "env-a", StackName: "web"}); len(c) != 0 {
		t.Fatalf("the vault was asked for an external reference: %d queries", len(c))
	}
	svc, _ := newTestService(t, fakeAuthorizer{global: true})
	if sec, err := svc.VisibleSecret(context.Background(), "ext://bao/app#pw", "env-a", "web"); err != nil || sec != nil {
		t.Fatalf("VisibleSecret on an external reference = %v, %v; want nil, nil", sec, err)
	}
}

func TestCallerRegistry(t *testing.T) {
	reg := NewCallerRegistry()
	if reg.Caller() != nil {
		t.Fatal("an empty registry returned a caller")
	}
	if err := reg.Register(&fakeCaller{}); err != nil {
		t.Fatal(err)
	}
	if err := reg.Register(&fakeCaller{}); !errors.Is(err, ErrCallerRegistered) {
		t.Errorf("a second caller was accepted: %v", err)
	}
	if err := reg.Register(nil); err == nil {
		t.Error("a nil caller was accepted")
	}
}
