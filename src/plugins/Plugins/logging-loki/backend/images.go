// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package main

// Every image the plugin runs, pinned by the multi-arch index digest read from Docker Hub on
// 2026-12-18. Moving one is a reviewed change here and in scripts/dependencies/host-requirements.json.
const (
	// lokiImage is Grafana Loki 3.7.4, the single binary.
	lokiImage = "grafana/loki:3.7.4@sha256:87f0a067673756a3cede1bcbf0c74875f7df9b09fddb53e399d0c576f756cfcc"
	// gatewayImage is the official nginx image, 1.30.9 on Alpine (the stable line). It runs the
	// token gateway and, on each Docker environment, the socket proxy's path allow-list.
	gatewayImage = "nginx:1.30.9-alpine@sha256:83cc137be6094da4a311e2882a048eb15d463ff06250f4c05dd611d27468bdce"
	// alloyImage is Grafana Alloy 1.17.0, the log shipper on Docker and Kubernetes.
	alloyImage = "grafana/alloy:v1.17.0@sha256:41c41849989b7e054ccbadc17938ee1e5592fe26bfbc56ef3ffc109c0b0b2739"
)
