// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

// Package cluster is the read-only view of cluster readiness and membership
// that health, compliance and support report on without importing the cluster module.
//
// Layer: platform.
package cluster

import (
	"context"

	"github.com/therealmcsparrow/mcharbor/core/module"
)

// ReadyCheck is one readiness condition. It carries a name and a verdict only: the
// probe is public, so a failure never explains itself to an anonymous caller.
// Its fields must stay identical to the cluster module's ReadyCheck, which converts to it.
type ReadyCheck struct {
	Name string `json:"name"`
	OK   bool   `json:"ok"`
}

// Instance is one node as the registry sees it; its fields must stay identical to
// the cluster module's Instance, which converts to it.
type Instance struct {
	ID           string `json:"id"`
	Hostname     string `json:"hostname"`
	Version      string `json:"version"`
	Build        string `json:"build"`
	HARole       string `json:"haRole"`
	State        string `json:"state"`
	AdvertiseURL string `json:"advertiseUrl"`
	Agents       int    `json:"agents"`
	StartedAt    string `json:"startedAt"`
	HeartbeatAt  string `json:"heartbeatAt"`
	Alive        bool   `json:"alive"`
	Self         bool   `json:"self"`
}

// Membership is this node's identity in the instance registry plus the topology
// it can see; the cluster module's Registry implements it.
type Membership interface {
	NodeID() string
	Role() string
	State() string
	List(ctx context.Context) ([]Instance, error)
}

// Readiness is the cluster service's view for reporting modules; Membership is
// nil until main attaches the registry.
type Readiness interface {
	Ready(ctx context.Context) (bool, []ReadyCheck)
	Membership() Membership
}

// Provider is what the cluster service satisfies; a reporting module holds it and
// calls Info at request time. A nil Provider means a build without clustering.
type Provider interface {
	Info() Readiness
}

// Key names the cluster service in a module plan; main.go supplies it.
var Key = module.NewKey[Provider]("cluster")
