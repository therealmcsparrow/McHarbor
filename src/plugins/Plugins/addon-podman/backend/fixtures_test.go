// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package main

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/go-chi/chi/v5"

	"github.com/therealmcsparrow/mcharbor/core/auth"
)

// call is one request the fake libpod API received.
type call struct {
	Method string
	Path   string
	Query  string
	Body   string
}

// fakeLibpod answers the libpod endpoints the plugin uses, with bodies shaped
// like Podman 5's own reports, and records every request.
type fakeLibpod struct {
	mu     sync.Mutex
	calls  []call
	docker bool // answer like Docker: every libpod path is 404
	status map[string]int
	// kubeYAML replaces the generate/kube body when set.
	kubeYAML string
	// podsJSON replaces the pod list body when set.
	podsJSON string
	// kubeByName answers generate/kube per pod name, before kubeYAML.
	kubeByName map[string]string
	// podState answers a pod inspect for each named pod with that State.
	podState map[string]string
	// playBody replaces the play/kube POST report when set.
	playBody string
}

func (f *fakeLibpod) record(r *http.Request) call {
	body, err := io.ReadAll(r.Body)
	if err != nil {
		body = []byte("<unreadable>")
	}
	c := call{Method: r.Method, Path: r.URL.Path, Query: r.URL.RawQuery, Body: string(body)}
	f.mu.Lock()
	f.calls = append(f.calls, c)
	f.mu.Unlock()
	return c
}

func (f *fakeLibpod) seen() []call {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]call(nil), f.calls...)
}

// mutations is every request other than the ping, the one GET that guards each call.
func (f *fakeLibpod) mutations() []call {
	var out []call
	for _, c := range f.seen() {
		if c.Method != http.MethodGet {
			out = append(out, c)
		}
	}
	return out
}

func (f *fakeLibpod) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	c := f.record(r)
	if f.docker {
		w.WriteHeader(http.StatusNotFound)
		say(w, `{"message":"page not found"}`)
		return
	}
	if code, ok := f.status[c.Method+" "+c.Path]; ok {
		w.WriteHeader(code)
		say(w, `{"cause":"no such pod","message":"no pod with name or ID web found: no such pod","response":`+http.StatusText(code)+`}`)
		return
	}
	p := strings.TrimPrefix(c.Path, "/v4.0.0/libpod")
	switch {
	case p == "/_ping":
		w.Header().Set("Libpod-API-Version", "5.2.0")
		say(w, "OK")
	case p == "/pods/json" && f.podsJSON != "":
		say(w, f.podsJSON)
	case p == "/pods/json":
		say(w, `[{"Cgroup":"machine.slice","Containers":[{"Id":"c1","Names":"web-infra","Status":"running"},{"Id":"c2","Names":"web-app","Status":"exited"}],"Created":"2026-12-01T10:00:00Z","Id":"p1","InfraId":"c1","Name":"web","Namespace":"","Networks":["podman"],"Status":"Degraded","Labels":{"app":"web"}}]`)
	case p == "/pods/web/json":
		say(w, `{"Id":"p1","Name":"web","Created":"2026-12-01T10:00:00Z","State":"Degraded","Hostname":"web","Labels":{"app":"web"},"InfraContainerID":"c1","SharedNamespaces":["net","ipc"],"NumContainers":2,"Containers":[{"Id":"c1","Name":"web-infra","State":"running"},{"Id":"c2","Name":"web-app","State":"exited"}]}`)
	case c.Method == http.MethodGet && strings.HasSuffix(p, "/json") && f.podState[strings.TrimSuffix(strings.TrimPrefix(p, "/pods/"), "/json")] != "":
		name := strings.TrimSuffix(strings.TrimPrefix(p, "/pods/"), "/json")
		say(w, `{"Id":"p-`+name+`","Name":"`+name+`","Created":"2026-12-01T10:00:00Z","State":"`+f.podState[name]+`","Containers":[]}`)
	case strings.HasPrefix(p, "/pods/") && c.Method == http.MethodPost:
		say(w, `{"Errs":null,"Id":"p1"}`)
	case strings.HasPrefix(p, "/pods/") && c.Method == http.MethodDelete:
		say(w, `{"Err":null,"Id":"p1","RemovedCtrs":{"c1":null}}`)
	case p == "/generate/kube":
		w.Header().Set("Content-Type", "text/plain")
		if y, ok := f.kubeByName[r.URL.Query().Get("names")]; ok {
			say(w, y)
			return
		}
		if f.kubeYAML != "" {
			say(w, f.kubeYAML)
			return
		}
		say(w, "apiVersion: v1\nkind: Pod\nmetadata:\n  name: web\n")
	case p == "/play/kube" && c.Method == http.MethodPost && f.playBody != "":
		say(w, f.playBody)
	case p == "/play/kube" && c.Method == http.MethodPost:
		say(w, `{"Pods":[{"ID":"p9","Containers":["c9"],"InitContainers":null,"Logs":null,"ContainerErrors":null}],"Volumes":[{"Name":"data"}]}`)
	case p == "/play/kube" && c.Method == http.MethodDelete:
		say(w, `{"StopReport":[{"Id":"p9"}],"RmReport":[{"Id":"p9"}],"VolumeRmReport":[{"Id":"data"}]}`)
	default:
		w.WriteHeader(http.StatusNotFound)
	}
}

// say writes a fixture body; a failed write only ever fails the test that reads it.
func say(w io.Writer, s string) {
	if _, err := io.WriteString(w, s); err != nil {
		return
	}
}

// fixedResolver hands every environment the same test server.
type fixedResolver struct{ srv *httptest.Server }

func (f fixedResolver) Resolve(string) (*libpodClient, error) {
	return &libpodClient{http: f.srv.Client(), base: f.srv.URL}, nil
}

// errResolver fails every environment with err.
type errResolver struct{ err error }

func (e errResolver) Resolve(string) (*libpodClient, error) { return nil, e.err }

// testRegistry mounts the plugin's routes on a chi router, the way the host does.
type testRegistry struct {
	r      chi.Router
	routes []string
}

func (t *testRegistry) Public(m, p string, h http.HandlerFunc)    { t.add(m, p, h) }
func (t *testRegistry) Auth(m, p string, h http.HandlerFunc)      { t.add(m, p, h) }
func (t *testRegistry) Protected(m, p string, h http.HandlerFunc) { t.add(m, p, h) }
func (t *testRegistry) add(m, p string, h http.HandlerFunc) {
	t.routes = append(t.routes, m+" "+p)
	t.r.MethodFunc(m, p, h)
}

type rig struct {
	lib     *fakeLibpod
	handler *Handler
	mux     http.Handler
	reg     *testRegistry
}

func newRig(t *testing.T, lib *fakeLibpod, res endpointResolver) *rig {
	t.Helper()
	if res == nil {
		srv := httptest.NewServer(lib)
		t.Cleanup(srv.Close)
		res = fixedResolver{srv: srv}
	}
	p := &PodmanPlugin{manifest: manifest, handler: &Handler{}}
	reg := &testRegistry{r: chi.NewRouter()}
	if err := p.RegisterRoutes(reg); err != nil {
		t.Fatal(err)
	}
	p.handler.attach(&Service{eng: res}, nil, nil, nil)
	return &rig{lib: lib, handler: p.handler, mux: reg.r, reg: reg}
}

func (r *rig) do(t *testing.T, method, path, body string) (int, map[string]any) {
	t.Helper()
	var rd io.Reader
	if body != "" {
		rd = strings.NewReader(body)
	}
	req := httptest.NewRequest(method, path, rd)
	req = req.WithContext(context.WithValue(req.Context(), auth.UserContextKey, &auth.User{ID: "u1", Username: "op"}))
	rec := httptest.NewRecorder()
	r.mux.ServeHTTP(rec, req)
	out := map[string]any{}
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatalf("%s %s: body is not JSON: %q", method, path, rec.Body.String())
	}
	return rec.Code, out
}
