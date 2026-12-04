// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package storage_locations

import (
	"context"
	"database/sql"

	storagec "github.com/therealmcsparrow/mcharbor/core/contracts/storage"
	"github.com/therealmcsparrow/mcharbor/core/encryption"
)

// locationReader answers workflow storage-location nodes.
type locationReader struct {
	svc *Service
}

// List lists every storage location.
func (r locationReader) List(ctx context.Context) ([]storagec.LocationSummary, error) {
	items, err := r.svc.List(ctx)
	if err != nil {
		return nil, err
	}
	summaries := make([]storagec.LocationSummary, 0, len(items))
	for _, item := range items {
		summaries = append(summaries, storagec.LocationSummary{
			ID:           item.ID,
			Name:         item.Name,
			LocationType: item.LocationType,
			BasePath:     item.BasePath,
			Enabled:      item.Enabled,
		})
	}
	return summaries, nil
}

// ByID returns one location, or nil when there is none.
func (r locationReader) ByID(ctx context.Context, id string) (*storagec.LocationSummary, error) {
	item, err := r.svc.ByID(ctx, id)
	if err != nil || item == nil {
		return nil, err
	}
	return &storagec.LocationSummary{
		ID:           item.ID,
		Name:         item.Name,
		LocationType: item.LocationType,
		BasePath:     item.BasePath,
		Enabled:      item.Enabled,
	}, nil
}

// NewLocationReader builds the workflow nodes' view of storage locations.
func NewLocationReader(db *sql.DB, enc *encryption.Service) storagec.LocationReader {
	return locationReader{
		svc: NewService(db, enc),
	}
}

// objectOperator answers storage-object and storage-location-test workflow nodes,
// and the plugin package store; Service dispatches to the adapter owning the location type.
type objectOperator struct {
	svc            *Service
	pluginAdapters func() any
}

func (o objectOperator) ready() *Service {
	if o.pluginAdapters != nil {
		if rt := o.pluginAdapters(); rt != nil {
			o.svc.SetPluginRuntime(rt)
		}
	}
	return o.svc
}

// ListObjects lists the objects under prefix.
func (o objectOperator) ListObjects(ctx context.Context, locationID, prefix string) ([]storagec.ObjectSummary, error) {
	items, err := o.ready().ListObjects(ctx, locationID, prefix)
	if err != nil {
		return nil, err
	}
	out := make([]storagec.ObjectSummary, 0, len(items))
	for _, item := range items {
		out = append(out, storagec.ObjectSummary{Key: item.Key, Size: item.Size, LastModified: item.LastModified})
	}
	return out, nil
}

// UploadObject writes data at key.
func (o objectOperator) UploadObject(ctx context.Context, locationID, key string, data []byte) error {
	return o.ready().UploadObject(ctx, locationID, key, data)
}

// DownloadObject reads the object at key.
func (o objectOperator) DownloadObject(ctx context.Context, locationID, key string) ([]byte, error) {
	return o.ready().DownloadObject(ctx, locationID, key)
}

// DeleteObject deletes the object at key.
func (o objectOperator) DeleteObject(ctx context.Context, locationID, key string) error {
	return o.ready().DeleteObject(ctx, locationID, key)
}

// Test probes the location step by step.
func (o objectOperator) Test(ctx context.Context, locationID string) (*storagec.TestResult, error) {
	result, err := o.ready().TestStorageLocation(ctx, locationID)
	if err != nil || result == nil {
		return nil, err
	}
	steps := make([]storagec.TestStep, 0, len(result.Steps))
	for _, step := range result.Steps {
		steps = append(steps, storagec.TestStep{Name: step.Name, Status: step.Status, Detail: step.Detail, Latency: step.Latency})
	}
	return &storagec.TestResult{
		StorageLocationID: result.StorageLocationID,
		LocationName:      result.LocationName,
		LocationType:      result.LocationType,
		OverallStatus:     result.OverallStatus,
		Duration:          result.Duration,
		Steps:             steps,
	}, nil
}

// Usage reports the location's used and total capacity.
func (o objectOperator) Usage(ctx context.Context, locationID string) (*storagec.UsageSummary, error) {
	usage, err := o.ready().Usage(ctx, locationID)
	if err != nil || usage == nil {
		return nil, err
	}
	return &storagec.UsageSummary{
		Supported:  usage.Supported,
		UsedBytes:  usage.UsedBytes,
		TotalBytes: usage.TotalBytes,
		FreeBytes:  usage.FreeBytes,
		Percent:    usage.Percent,
	}, nil
}

// NewObjectOperator builds the object operator; pluginAdapters is resolved per call
// because plugin-owned location types load after the consumers are built.
func NewObjectOperator(db *sql.DB, enc *encryption.Service, pluginAdapters func() any) storagec.ObjectOperator {
	return objectOperator{
		svc:            NewService(db, enc),
		pluginAdapters: pluginAdapters,
	}
}
