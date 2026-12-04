// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package customnodes

import (
	"bytes"
	"context"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/therealmcsparrow/mcharbor/core/router"
)

func quietExecutor() *Executor {
	return NewExecutor(nil, slog.New(slog.NewTextHandler(io.Discard, nil)))
}

// TestRunScriptRefusesAnOversizedScript: goja parses the whole source before the timeout can
// interrupt it, so a script above maxScriptBytes is refused before a VM exists.
func TestRunScriptRefusesAnOversizedScript(t *testing.T) {
	code := "return msg;\n" + strings.Repeat("// padding\n", maxScriptBytes/11+1)
	res, err := quietExecutor().RunScript(context.Background(), code, nil, map[string]any{"payload": 1}, 5)
	if !errors.Is(err, ErrScriptTooLarge) {
		t.Fatalf("err = %v, want ErrScriptTooLarge", err)
	}
	if res == nil || res.Port != "error" {
		t.Fatalf("result = %+v, want the error port", res)
	}
	if _, err := quietExecutor().RunScript(context.Background(), "return msg;", nil, map[string]any{"payload": 1}, 5); err != nil {
		t.Fatalf("a small script was refused: %v", err)
	}
}

// TestRunScriptRefusesAnOversizedResult: the msg a script returns is stored and handed to every
// later node, so one above maxResultBytes goes to the error port instead.
func TestRunScriptRefusesAnOversizedResult(t *testing.T) {
	code := `return { port: "output", msg: { payload: "x".repeat(` + "2 * 1024 * 1024" + `) } };`
	res, err := quietExecutor().RunScript(context.Background(), code, nil, map[string]any{}, 10)
	if !errors.Is(err, ErrResultTooLarge) {
		t.Fatalf("err = %v, want ErrResultTooLarge", err)
	}
	if res == nil || res.Port != "error" {
		t.Fatalf("result = %+v, want the error port", res)
	}
	if strings.Contains(strings.Join(res.Logs, ""), strings.Repeat("x", 1024)) {
		t.Fatal("the oversized payload leaked into the logs")
	}
	ok, err := quietExecutor().RunScript(context.Background(), `return { port: "output", msg: { payload: "x".repeat(1000) } };`, nil, map[string]any{}, 10)
	if err != nil || ok.Port != "output" {
		t.Fatalf("a small result was refused: %+v %v", ok, err)
	}
}

// TestTestRouteRefusesAnOversizedScriptWithItsCode: the save and test routes refuse the script
// with the i18n code before it reaches the runner.
func TestTestRouteRefusesAnOversizedScriptWithItsCode(t *testing.T) {
	h := NewHandler(&router.AppDeps{Logger: slog.New(slog.NewTextHandler(io.Discard, nil))}, nil, quietExecutor())
	body := `{"code":"` + strings.Repeat("a", maxScriptBytes+1) + `"}`
	req := httptest.NewRequest(http.MethodPost, "/custom-nodes/test", bytes.NewBufferString(body))
	rec := httptest.NewRecorder()
	h.HandleTest(rec, req)
	if rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), "err.custom_node.script_too_large") {
		t.Fatalf("HandleTest = %d %s, want 400 err.custom_node.script_too_large", rec.Code, rec.Body.String())
	}
}
