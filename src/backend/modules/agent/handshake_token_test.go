// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package agent

import (
	"net/http/httptest"
	"testing"
)

// TestHandshakeTokenPrefersTheHeader guards both agent generations: the header wins, so a token in a URL is
// only ever read from an agent that sent no header.
func TestHandshakeTokenPrefersTheHeader(t *testing.T) {
	for name, tc := range map[string]struct {
		header, query, want string
		inHeader            bool
	}{
		"header":          {header: "Bearer agt_a", want: "agt_a", inHeader: true},
		"older agent":     {query: "?token=agt_b", want: "agt_b"},
		"header over url": {header: "Bearer agt_a", query: "?token=agt_b", want: "agt_a", inHeader: true},
		"other scheme":    {header: "Basic eDp5", query: "?token=agt_b", want: "agt_b"},
		"empty bearer":    {header: "Bearer  ", want: ""},
		"no token at all": {},
	} {
		r := httptest.NewRequest("GET", "/api/agent/ws"+tc.query, nil)
		if tc.header != "" {
			r.Header.Set("Authorization", tc.header)
		}
		if got, in := handshakeToken(r); got != tc.want || in != tc.inHeader {
			t.Errorf("%s: handshakeToken = %q, %v; want %q, %v", name, got, in, tc.want, tc.inHeader)
		}
	}
}
