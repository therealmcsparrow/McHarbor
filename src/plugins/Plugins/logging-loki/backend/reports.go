// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package main

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/therealmcsparrow/mcharbor/core/plugin"
)

// lokiPlatform is the platform token the stored-log rows carry in the shared facet tables.
const lokiPlatform = "loki"

var errNoReportTypes = errors.New("loki: this provider contributes facets only")

// volumeReader is the optional second read of the store: how many bytes a selector holds. It is a
// separate interface so the fakes of lokiReader need no new method.
type volumeReader interface {
	volume(ctx context.Context, t lokiTarget, selector string, start, end time.Time) (int64, error)
}

// volume sums the bytes Loki's index reports for the streams selector matches.
func (c *lokiClient) volume(ctx context.Context, t lokiTarget, selector string, start, end time.Time) (int64, error) {
	q := url.Values{
		"query": {selector},
		"start": {strconv.FormatInt(start.UnixNano(), 10)},
		"end":   {strconv.FormatInt(end.UnixNano(), 10)},
	}
	var res volumeAnswer
	if err := c.get(ctx, t, "/loki/api/v1/index/volume", q, &res); err != nil {
		return 0, err
	}
	return res.total()
}

// volumeAnswer is Loki's index/volume vector: one sample per matched stream group.
type volumeAnswer struct {
	Data struct {
		Result []struct {
			Value []any `json:"value"`
		} `json:"result"`
	} `json:"data"`
}

// total adds the byte count of every sample; an unreadable sample fails the sum rather than
// being skipped, so a partial total is never reported as the whole.
func (a volumeAnswer) total() (int64, error) {
	var total int64
	for _, r := range a.Data.Result {
		if len(r.Value) != 2 {
			continue
		}
		s, isString := r.Value[1].(string)
		if !isString {
			continue
		}
		n, err := strconv.ParseInt(s, 10, 64)
		if err != nil {
			return 0, fmt.Errorf("%w: unreadable volume %q", ErrUpstream, s)
		}
		total += n
	}
	return total, nil
}

// StoredBytes is how many bytes of logs the store holds for envID, read through the same
// read path a query uses.
func (s *Service) StoredBytes(ctx context.Context, envID string) (int64, error) {
	reader, canVolume := s.loki.(volumeReader)
	if !canVolume {
		return 0, fmt.Errorf("%w: volume", ErrInvalidInput)
	}
	selector, err := buildLogQL(envID, nil, "", "contains")
	if err != nil {
		return 0, err
	}
	st, err := s.db.store(ctx)
	if err != nil {
		return 0, err
	}
	target, err := s.readTarget(st, envID)
	if err != nil {
		return 0, err
	}
	end := time.Now()
	return reader.volume(ctx, target, strings.TrimSpace(selector), end.Add(-maxQueryRange), end)
}

// retentionOf is envID's retention in days, the default when the environment has no tenant row.
func (s *Service) retentionOf(ctx context.Context, envID string) int {
	tenants, err := s.db.tenants(ctx)
	if err != nil {
		return DefaultRetentionDays
	}
	for _, t := range tenants {
		if t.EnvironmentID == envID {
			return t.RetentionDays
		}
	}
	return DefaultRetentionDays
}

func lokiReportSpec() plugin.ReportProviderSpec {
	return plugin.ReportProviderSpec{
		Slug:        "logging-loki",
		DisplayName: "Loki log store",
		Facets: []plugin.ReportFacetDecl{{
			Facet: plugin.ReportFacetCapacity, Platform: lokiPlatform, PlatformLabelKey: "reporting.platform.label",
		}},
	}
}

// reportProvider answers the capacity facet with each environment's stored logs and retention.
type reportProvider struct {
	plugin *LokiPlugin
}

var (
	_ plugin.ReportProviderClient   = (*reportProvider)(nil)
	_ plugin.ReportFacetContributor = (*reportProvider)(nil)
)

// Build is never asked for a type: the provider declares none.
func (r *reportProvider) Build(_ context.Context, _ plugin.ReportRequest) (plugin.ReportResult, error) {
	return plugin.ReportResult{}, errNoReportTypes
}

// Subjects lists nothing; the provider owns no subject kind.
func (r *reportProvider) Subjects(_ context.Context, _ string, _ plugin.ReportRequest) ([]plugin.ReportSubjectOption, error) {
	return nil, nil
}

// ContributeFacet reports the bytes the store holds for the environment, beside its retention. The
// caller's own loki.view grant is re-checked, because Reporting's key says nothing about logs.
func (r *reportProvider) ContributeFacet(ctx context.Context, req plugin.ReportFacetRequest) (plugin.ReportFacetResult, error) {
	if req.Facet != plugin.ReportFacetCapacity {
		return plugin.ReportFacetResult{}, fmt.Errorf("loki: facet %q is not contributed", req.Facet)
	}
	src := func(ok bool, note string) []plugin.ReportSourceStatus {
		return []plugin.ReportSourceStatus{{Key: "loki.volume", Label: "Loki stored logs", OK: ok, Note: note}}
	}
	svc := r.plugin.handler.svc
	if svc == nil || strings.TrimSpace(req.UserID) == "" || strings.TrimSpace(req.EnvironmentID) == "" {
		return plugin.ReportFacetResult{Sources: src(false, "not available")}, nil
	}
	if !svc.allowed(req.UserID, req.EnvironmentID, "loki.view") {
		return plugin.ReportFacetResult{Sources: src(false, "not permitted")}, nil
	}
	if _, err := svc.db.store(ctx); err != nil {
		if errors.Is(err, ErrNoStore) {
			return plugin.ReportFacetResult{Sources: src(false, "no log store configured")}, nil
		}
		return plugin.ReportFacetResult{Sources: src(false, "could not be read")}, nil
	}
	bytes, err := svc.StoredBytes(ctx, req.EnvironmentID)
	if err != nil {
		return plugin.ReportFacetResult{Sources: src(false, "the store did not answer")}, nil
	}
	days := svc.retentionOf(ctx, req.EnvironmentID)
	row := plugin.ReportCapacityRow{
		FacetIdentity: plugin.ReportFacetIdentity{
			Platform: lokiPlatform, Kind: "log tenant", ID: req.EnvironmentID, Name: req.Environment,
			EnvironmentID: req.EnvironmentID, Environment: req.Environment,
		},
		Resource: fmt.Sprintf("stored logs, %d day retention, no size cap", days),
		Used:     float64(bytes) / float64(1<<30), HasUsed: true, Unit: "GiB",
	}
	return plugin.ReportFacetResult{Capacity: []plugin.ReportCapacityRow{row}, Sources: src(true, "")}, nil
}

// RegisterAdapters contributes the stored logs to the shared capacity facet.
func (p *LokiPlugin) RegisterAdapters(reg plugin.AdapterRegistry) error {
	if err := reg.Reporting().Register(lokiReportSpec(), &reportProvider{plugin: p}); err != nil {
		return fmt.Errorf("loki: register report provider: %w", err)
	}
	return nil
}
