// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package terminal

import (
	"net/http"
	"testing"
)

func TestExecAttachAccepted(t *testing.T) {
	raw := http.Header{"Content-Type": []string{"application/vnd.docker.raw-stream"}}
	cases := []struct {
		name string
		resp http.Response
		want bool
	}{
		{"docker 101", http.Response{StatusCode: 101}, true},
		{"podman 200 raw stream", http.Response{StatusCode: 200, Header: raw}, true},
		{"200 json error body", http.Response{StatusCode: 200, Header: http.Header{"Content-Type": []string{"application/json"}}}, false},
		{"404", http.Response{StatusCode: 404}, false},
	}
	for _, c := range cases {
		if got := execAttachAccepted(&c.resp); got != c.want {
			t.Errorf("%s: got %v want %v", c.name, got, c.want)
		}
	}
}
