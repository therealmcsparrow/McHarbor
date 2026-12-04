// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package customnodes

import (
	"context"
	"io"
	"log/slog"
	"testing"
)

func portsExecutor(t *testing.T, code string) *Executor {
	t.Helper()
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	svc := NewService(t.TempDir(), logger)
	if err := svc.Init(); err != nil {
		t.Fatal(err)
	}
	err := svc.Create(CreateCustomNodeInput{
		Definition: CustomNodeDefinition{Key: "ports-node", Label: "Ports", Category: "utility", OutputPorts: []string{"output", "other"}},
		Code:       code,
	})
	if err != nil {
		t.Fatal(err)
	}
	return NewExecutor(svc, logger)
}

// TestExecuteRoutesAnUndeclaredPortToError: a port the node never declared would end the branch silently.
func TestExecuteRoutesAnUndeclaredPortToError(t *testing.T) {
	ex := portsExecutor(t, `return { port: "typo", msg: { payload: 1 } };`)
	res, err := ex.Execute(context.Background(), "ports-node", nil, map[string]any{}, 5)
	if err != nil || res.Port != "error" {
		t.Fatalf("result = %+v, %v; want the error port", res, err)
	}
	ok := portsExecutor(t, `return { port: "other", msg: { payload: 1 } };`)
	res, err = ok.Execute(context.Background(), "ports-node", nil, map[string]any{}, 5)
	if err != nil || res.Port != "other" {
		t.Fatalf("a declared port was refused: %+v, %v", res, err)
	}
}
