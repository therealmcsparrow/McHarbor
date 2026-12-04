// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package workflows

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"testing"
)

type fakeSBOM struct {
	gotEnv, gotImage, gotFormat string
	err                         error
}

func (f *fakeSBOM) GenerateSBOM(_ context.Context, envID, imageRef, format string) (*SBOMResult, error) {
	f.gotEnv, f.gotImage, f.gotFormat = envID, imageRef, format
	if f.err != nil {
		return nil, f.err
	}
	return &SBOMResult{ID: "sb1", ImageDigest: "sha256:abc", Format: "cyclonedx", Scanner: "trivy", PackageCount: 42}, nil
}

func sbomTestService(g SBOMGenerator) *Service {
	return &Service{logger: slog.New(slog.NewTextHandler(io.Discard, nil)), sbomGenerator: g}
}

func sbomNode(image string) *CanvasNode {
	return &CanvasNode{ID: "n1", Action: "generate-sbom", Config: map[string]interface{}{"image": image, "format": "spdx"}}
}

func TestGenerateSBOMNodeStoresAndReportsTheDocument(t *testing.T) {
	g := &fakeSBOM{}
	port, out, err := sbomTestService(g).ExecuteNode(context.Background(), sbomNode(" app:1 "), NewMsg(nil), &FlowContext{}, "env-a")
	if err != nil || port != "output" {
		t.Fatalf("port %q err %v, want output", port, err)
	}
	if g.gotEnv != "env-a" || g.gotImage != "app:1" || g.gotFormat != "spdx" {
		t.Fatalf("generator got env %q image %q format %q", g.gotEnv, g.gotImage, g.gotFormat)
	}
	p, _ := out["payload"].(map[string]interface{})
	if p["id"] != "sb1" || p["imageDigest"] != "sha256:abc" || p["packageCount"] != 42 {
		t.Fatalf("payload = %+v", p)
	}
}

func TestGenerateSBOMNodeFailuresTakeTheErrorPort(t *testing.T) {
	port, out, err := sbomTestService(&fakeSBOM{err: errors.New("scanner exploded: secret-path")}).
		ExecuteNode(context.Background(), sbomNode("app:1"), NewMsg(nil), &FlowContext{}, "env-a")
	if err != nil || port != "error" {
		t.Fatalf("port %q err %v, want error port", port, err)
	}
	if p, _ := out["payload"].(map[string]interface{}); p["error"] != "SBOM generation failed" {
		t.Fatalf("the cause must not leak into the payload: %+v", p)
	}
	port, _, err = sbomTestService(nil).ExecuteNode(context.Background(), sbomNode("app:1"), NewMsg(nil), &FlowContext{}, "env-a")
	if err != nil || port != "error" {
		t.Fatalf("no generator: port %q err %v, want error port", port, err)
	}
	if _, _, err := sbomTestService(&fakeSBOM{}).ExecuteNode(context.Background(), sbomNode("  "), NewMsg(nil), &FlowContext{}, "env-a"); err == nil {
		t.Fatal("an empty image must be refused")
	}
}
