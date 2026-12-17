// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package main

import (
	"encoding/xml"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

// fakeBlob is an in-memory stand-in for the Azure Blob REST surface the plugin
// uses: container properties (GET restype=container), Put Blob, Put Block, Put Block List, Get Blob,
// Delete Blob and List Blobs with continuation markers.
type fakeBlob struct {
	mu sync.Mutex

	container     string
	basePath      string // path segment before the container, for endpoint override tests
	containerGone bool   // answer 404 ContainerNotFound
	denyCode      string // when set, every request fails with 403 and this error code
	snapshots     map[string]bool

	blobs  map[string][]byte
	blocks map[string][]byte // blob + "|" + block id
	reqs   []fakeReq
}

type fakeReq struct {
	method, path string
	query        map[string][]string
	auth         string
	header       http.Header
	bodyLen      int
}

func newFakeBlob(container string) *fakeBlob {
	return &fakeBlob{container: container, blobs: map[string][]byte{}, blocks: map[string][]byte{}, snapshots: map[string]bool{}}
}

func (f *fakeBlob) start() *httptest.Server { return httptest.NewServer(f) }

func (f *fakeBlob) calls(method, comp string) []fakeReq {
	f.mu.Lock()
	defer f.mu.Unlock()
	var out []fakeReq
	for _, r := range f.reqs {
		c := ""
		if v := r.query["comp"]; len(v) > 0 {
			c = v[0]
		}
		if r.method == method && (comp == "*" || c == comp) {
			out = append(out, r)
		}
	}
	return out
}

func (f *fakeBlob) fail(w http.ResponseWriter, status int, code string) {
	w.Header().Set("x-ms-error-code", code)
	w.Header().Set("Content-Type", "application/xml")
	w.WriteHeader(status)
	if status != http.StatusNotFound || code != "ContainerNotFound" {
		if _, err := fmt.Fprintf(w, `<?xml version="1.0" encoding="utf-8"?><Error><Code>%s</Code><Message>fake</Message></Error>`, code); err != nil {
			return
		}
	}
}

func (f *fakeBlob) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	body, _ := io.ReadAll(r.Body)
	f.mu.Lock()
	defer f.mu.Unlock()
	q := r.URL.Query()
	f.reqs = append(f.reqs, fakeReq{method: r.Method, path: r.URL.Path, query: q, auth: r.Header.Get("Authorization"), header: r.Header.Clone(), bodyLen: len(body)})
	w.Header().Set("x-ms-version", "2025-01-05")
	w.Header().Set("ETag", `"0x1"`)
	w.Header().Set("Last-Modified", time.Now().UTC().Format(http.TimeFormat))

	if f.denyCode != "" {
		f.fail(w, http.StatusForbidden, f.denyCode)
		return
	}
	root := f.basePath + "/" + f.container
	if r.URL.Path != root && !strings.HasPrefix(r.URL.Path, root+"/") {
		f.fail(w, http.StatusNotFound, "ContainerNotFound")
		return
	}
	if f.containerGone {
		f.fail(w, http.StatusNotFound, "ContainerNotFound")
		return
	}
	name := strings.TrimPrefix(strings.TrimPrefix(r.URL.Path, root), "/")

	switch {
	case name == "" && (r.Method == http.MethodHead || (r.Method == http.MethodGet && q.Get("restype") == "container" && q.Get("comp") == "")):
		w.WriteHeader(http.StatusOK)
	case name == "" && r.Method == http.MethodGet && q.Get("comp") == "list":
		f.list(w, q)
	case r.Method == http.MethodPut && q.Get("comp") == "block":
		f.blocks[name+"|"+q.Get("blockid")] = body
		w.WriteHeader(http.StatusCreated)
	case r.Method == http.MethodPut && q.Get("comp") == "blocklist":
		var bl struct {
			Latest []string `xml:"Latest"`
		}
		if err := xml.Unmarshal(body, &bl); err != nil {
			f.fail(w, http.StatusBadRequest, "InvalidXmlDocument")
			return
		}
		var all []byte
		for _, id := range bl.Latest {
			all = append(all, f.blocks[name+"|"+id]...)
		}
		f.blobs[name] = all
		w.WriteHeader(http.StatusCreated)
	case r.Method == http.MethodPut:
		f.blobs[name] = body
		w.WriteHeader(http.StatusCreated)
	case r.Method == http.MethodGet:
		data, ok := f.blobs[name]
		if !ok {
			f.fail(w, http.StatusNotFound, "BlobNotFound")
			return
		}
		w.Header().Set("Content-Length", strconv.Itoa(len(data)))
		w.Header().Set("x-ms-blob-type", "BlockBlob")
		w.WriteHeader(http.StatusOK)
		if _, err := w.Write(data); err != nil {
			return
		}
	case r.Method == http.MethodDelete:
		if _, ok := f.blobs[name]; !ok {
			f.fail(w, http.StatusNotFound, "BlobNotFound")
			return
		}
		if f.snapshots[name] && r.Header.Get("x-ms-delete-snapshots") == "" {
			f.fail(w, http.StatusConflict, "SnapshotsPresent")
			return
		}
		delete(f.blobs, name)
		w.WriteHeader(http.StatusAccepted)
	default:
		f.fail(w, http.StatusBadRequest, "UnsupportedHttpVerb")
	}
}

// list serves List Blobs. The marker is the index of the next blob in sorted
// order, and at most maxresults blobs go out per page.
func (f *fakeBlob) list(w http.ResponseWriter, q map[string][]string) {
	get := func(k string) string {
		if v := q[k]; len(v) > 0 {
			return v[0]
		}
		return ""
	}
	prefix := get("prefix")
	var names []string
	for n := range f.blobs {
		if strings.HasPrefix(n, prefix) {
			names = append(names, n)
		}
	}
	sort.Strings(names)
	start, _ := strconv.Atoi(strings.TrimPrefix(get("marker"), "page-"))
	size := 2
	if v, err := strconv.Atoi(get("maxresults")); err == nil && v > 0 {
		size = v
	}
	end := start + size
	next := ""
	if end < len(names) {
		next = fmt.Sprintf("page-%d", end)
	} else {
		end = len(names)
	}
	var sb strings.Builder
	sb.WriteString(`<?xml version="1.0" encoding="utf-8"?><EnumerationResults ContainerName="` + f.container + `"><Blobs>`)
	for _, n := range names[start:end] {
		mod := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC).Format(http.TimeFormat)
		sb.WriteString("<Blob><Name>" + n + "</Name><Properties><Last-Modified>" + mod +
			"</Last-Modified><Content-Length>" + strconv.Itoa(len(f.blobs[n])) + "</Content-Length></Properties></Blob>")
	}
	sb.WriteString("</Blobs><NextMarker>" + next + "</NextMarker></EnumerationResults>")
	w.Header().Set("Content-Type", "application/xml")
	w.WriteHeader(http.StatusOK)
	if _, err := io.WriteString(w, sb.String()); err != nil {
		return
	}
}
