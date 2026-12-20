// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
)

// TestTemplateFailMapsEveryRefusalToItsCode: each failure the template and root check can end in
// answers with its own status and code, and a stray error never leaks its text as the code.
func TestTemplateFailMapsEveryRefusalToItsCode(t *testing.T) {
	tests := []struct {
		err    error
		status int
		code   string
	}{
		{fmt.Errorf("%w: x", errTemplateInvalid), http.StatusBadRequest, codeTemplateInvalid},
		{fmt.Errorf("%w: apps", errTemplateNoNamespace), http.StatusConflict, codeTemplateNoNamespace},
		{fmt.Errorf("%w: Deployment/apps/x", errTemplateExists), http.StatusConflict, codeTemplateExists},
		{fmt.Errorf("%w: /etc", errDataRootInvalid), http.StatusBadRequest, codeDataRootInvalid},
		{fmt.Errorf("%w: n", errProbeNodeNotFound), http.StatusNotFound, codeDataRootNodeMissing},
		{fmt.Errorf("%w: n", errProbeNodeNotReady), http.StatusConflict, codeDataRootNodeNotReady},
		{fmt.Errorf("%w: boom", errProbeFailed), http.StatusConflict, codeDataRootCheck},
		{errProbeTimeout, http.StatusGatewayTimeout, codeDataRootTimeout},
		{ErrNoClusters, http.StatusNotFound, codeClusterNotFound},
		{errors.New("dial tcp 10.0.0.1:6443: refused"), http.StatusInternalServerError, codeTemplateFailed},
	}
	p := &KubernetesPlugin{}
	for _, tc := range tests {
		rec := httptest.NewRecorder()
		p.templateFail(rec, httptest.NewRequest(http.MethodPost, "/", nil), "test", tc.err, codeTemplateFailed)
		var body apiEnvelope
		if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
			t.Fatal(err)
		}
		if rec.Code != tc.status || body.Code != tc.code || body.Success {
			t.Errorf("%v: got %d %q, want %d %q", tc.err, rec.Code, body.Code, tc.status, tc.code)
		}
	}
}
