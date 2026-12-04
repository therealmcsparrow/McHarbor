// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

// Package storage is the contract storage locations are reached through: the
// storage_locations module lists them and moves objects for workflow nodes, which
// never import it.
//
// Layer: platform.
package storage

import (
	"context"

	"github.com/therealmcsparrow/mcharbor/core/module"
)

// LocationSummary is the subset of storage location fields
// the workflow storage-location nodes need.
type LocationSummary struct {
	ID           string
	Name         string
	LocationType string
	BasePath     string
	Enabled      bool
}

// LocationReader reads storage locations on behalf of
// workflow nodes.
type LocationReader interface {
	List(ctx context.Context) ([]LocationSummary, error)
	ByID(ctx context.Context, id string) (*LocationSummary, error)
}

// ObjectSummary is one object returned by a storage listing.
type ObjectSummary struct {
	Key          string `json:"key"`
	Size         int64  `json:"size"`
	LastModified string `json:"lastModified,omitempty"`
}

// TestStep mirrors one phase of a storage connection probe.
type TestStep struct {
	Name    string `json:"name"`
	Status  string `json:"status"`
	Detail  string `json:"detail,omitempty"`
	Latency string `json:"latency,omitempty"`
}

// TestResult is the outcome of a storage connection test.
type TestResult struct {
	StorageLocationID string     `json:"storageLocationId"`
	LocationName      string     `json:"locationName"`
	LocationType      string     `json:"locationType"`
	OverallStatus     string     `json:"overallStatus"`
	Duration          string     `json:"duration"`
	Steps             []TestStep `json:"steps"`
}

// UsageSummary is the used / total capacity a location reports.
type UsageSummary struct {
	Supported  bool    `json:"supported"`
	UsedBytes  int64   `json:"usedBytes"`
	TotalBytes int64   `json:"totalBytes"`
	FreeBytes  int64   `json:"freeBytes"`
	Percent    float64 `json:"percent"`
}

// ObjectOperator performs object-level operations against a
// storage location through the adapter contract (local or plugin).
type ObjectOperator interface {
	ListObjects(ctx context.Context, locationID, prefix string) ([]ObjectSummary, error)
	UploadObject(ctx context.Context, locationID, key string, data []byte) error
	DownloadObject(ctx context.Context, locationID, key string) ([]byte, error)
	DeleteObject(ctx context.Context, locationID, key string) error
	Test(ctx context.Context, locationID string) (*TestResult, error)
	Usage(ctx context.Context, locationID string) (*UsageSummary, error)
}

// Key names the workflow storage-location reader in a module plan; main.go builds it from the storage_locations module.
var Key = module.NewKey[LocationReader]("storage.locations")

// ObjectsKey names the object operator in a module plan; main.go builds it from the storage_locations module.
var ObjectsKey = module.NewKey[ObjectOperator]("storage.objects")
