// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package scans

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"strings"
	"sync"

	cerrdefs "github.com/containerd/errdefs"
	dockerclient "github.com/moby/moby/client"

	"github.com/therealmcsparrow/mcharbor/core/docker"
	plugin "github.com/therealmcsparrow/mcharbor/core/plugin"
	"github.com/therealmcsparrow/mcharbor/internal/closeutil"
)

// sbomListWorkers bounds how many environments fleet search lists at once;
// a container list through the agent costs seconds, so they run in parallel.
const sbomListWorkers = 8

// ErrSBOMFormatInvalid is returned for a format other than CycloneDX or SPDX.
var ErrSBOMFormatInvalid = errors.New("scans: unsupported SBOM format")

// ErrSBOMNoGenerator is returned when no enabled, installed scanner can
// produce the requested format.
var ErrSBOMNoGenerator = errors.New("scans: no scanner can generate that SBOM format")

// ErrSBOMImageMissing is returned when the image is not present in the environment.
var ErrSBOMImageMissing = errors.New("scans: image not found in environment")

// ErrSBOMDocumentTooLarge is returned when an adapter returns more than MaxSBOMBytes.
var ErrSBOMDocumentTooLarge = errors.New("scans: SBOM document exceeds the size limit")

// NormalizeSBOMFormat maps the short names the CLI and UI use onto the
// stored format values, refusing anything else.
func NormalizeSBOMFormat(f string) (string, error) {
	switch strings.ToLower(strings.TrimSpace(f)) {
	case "", "cyclonedx", plugin.SBOMFormatCycloneDX:
		return plugin.SBOMFormatCycloneDX, nil
	case "spdx", plugin.SBOMFormatSPDX:
		return plugin.SBOMFormatSPDX, nil
	default:
		return "", ErrSBOMFormatInvalid
	}
}

// SBOMService generates, stores and searches image SBOMs. It holds the
// docker pool only to turn a reference into the digest SBOMs are keyed by
// and to learn which images run where; the scan Service never needs either.
type SBOMService struct {
	db      *sql.DB
	store   *SBOMStore
	configs *ConfigService
	pool    *docker.ClientPool
	logger  *slog.Logger
}

// NewSBOMService wires the service; pool may be nil in tests that only
// exercise storage and search.
func NewSBOMService(database *sql.DB, configs *ConfigService, pool *docker.ClientPool, logger *slog.Logger) *SBOMService {
	if logger == nil {
		logger = slog.Default()
	}
	return &SBOMService{db: database, store: NewSBOMStore(database), configs: configs, pool: pool, logger: logger}
}

// SBOMImage is what the image page reads: the digest a reference resolves
// to, the SBOMs stored for it, and which formats can be generated now.
type SBOMImage struct {
	ImageDigest       string       `json:"imageDigest"`
	SBOMs             []SBOMRecord `json:"sboms"`
	GeneratorFormats  []string     `json:"generatorFormats"`
	GeneratorScanners []string     `json:"generatorScanners"`
}

// sbomGenerator is one enabled scanner instance able to produce SBOMs.
type sbomGenerator struct {
	bound   boundScanner
	gen     plugin.SBOMGenerator
	formats []string
}

// generators lists every enabled, installed, runnable scanner instance that
// implements SBOMGenerator, default first.
func (s *SBOMService) generators(ctx context.Context) ([]sbomGenerator, error) {
	rows, err := s.configs.readRows(ctx)
	if err != nil {
		return nil, err
	}
	slices.SortStableFunc(rows, func(a, b scannerRow) int {
		switch {
		case a.isDefault == b.isDefault:
			return 0
		case a.isDefault:
			return -1
		default:
			return 1
		}
	})
	var out []sbomGenerator
	for _, row := range rows {
		if !row.enabled {
			continue
		}
		bound, err := s.configs.bind(ctx, row)
		if err != nil || !bound.spec.Capabilities.SupportsSBOM {
			continue
		}
		gen, ok := bound.client.(plugin.SBOMGenerator)
		if !ok || !bound.Available(ctx) {
			continue
		}
		out = append(out, sbomGenerator{bound: bound, gen: gen, formats: bound.spec.Capabilities.SBOMFormats})
	}
	return out, nil
}

// Capability reports which formats the installed scanners can generate.
func (s *SBOMService) Capability(ctx context.Context) (formats, scanners []string, err error) {
	gens, err := s.generators(ctx)
	if err != nil {
		return nil, nil, err
	}
	formats, scanners = []string{}, []string{}
	for _, g := range gens {
		scanners = append(scanners, g.bound.name)
		for _, f := range g.formats {
			if !slices.Contains(formats, f) {
				formats = append(formats, f)
			}
		}
	}
	return formats, scanners, nil
}

// inspectImage resolves imageRef in envID to its content digest (the image
// ID containers report) and the most precise reference a scanner can pull.
func (s *SBOMService) inspectImage(ctx context.Context, envID, imageRef string) (digest, scanRef string, err error) {
	if s.pool == nil {
		return "", "", errors.New("scans: no docker pool")
	}
	cli, err := s.pool.GetContext(ctx, envID)
	if err != nil {
		return "", "", fmt.Errorf("getting docker client: %w", err)
	}
	callCtx, cancel := context.WithTimeout(ctx, docker.CallTimeout)
	defer cancel()
	info, err := cli.ImageInspect(callCtx, imageRef)
	if err != nil {
		if cerrdefs.IsNotFound(err) {
			return "", "", ErrSBOMImageMissing
		}
		return "", "", fmt.Errorf("inspecting image: %w", err)
	}
	scanRef = imageRef
	// A repo digest names exactly these bytes, so a scanner pulling from the
	// registry reads the image that runs rather than whatever the tag moved to.
	if len(info.RepoDigests) > 0 {
		scanRef = info.RepoDigests[0]
	}
	return info.ID, scanRef, nil
}

// Image returns the SBOM state of imageRef in envID.
func (s *SBOMService) Image(ctx context.Context, envID, imageRef string) (SBOMImage, error) {
	digest, _, err := s.inspectImage(ctx, envID, imageRef)
	if err != nil {
		return SBOMImage{}, err
	}
	sboms, err := s.store.ForDigest(ctx, digest)
	if err != nil {
		return SBOMImage{}, err
	}
	formats, scanners, err := s.Capability(ctx)
	if err != nil {
		return SBOMImage{}, err
	}
	return SBOMImage{ImageDigest: digest, SBOMs: sboms, GeneratorFormats: formats, GeneratorScanners: scanners}, nil
}

// Generate produces and stores the SBOM of imageRef in envID, replacing any
// earlier one of the same digest and format.
func (s *SBOMService) Generate(ctx context.Context, envID, imageRef, format string) (SBOMRecord, error) {
	format, err := NormalizeSBOMFormat(format)
	if err != nil {
		return SBOMRecord{}, err
	}
	gens, err := s.generators(ctx)
	if err != nil {
		return SBOMRecord{}, err
	}
	idx := slices.IndexFunc(gens, func(g sbomGenerator) bool { return slices.Contains(g.formats, format) })
	if idx < 0 {
		return SBOMRecord{}, ErrSBOMNoGenerator
	}
	g := gens[idx]
	digest, scanRef, err := s.inspectImage(ctx, envID, imageRef)
	if err != nil {
		return SBOMRecord{}, err
	}
	genCtx, cancel := context.WithTimeout(ctx, g.bound.timeout)
	defer cancel()
	doc, err := g.gen.GenerateSBOM(genCtx, g.bound.config, scanRef, format)
	if err != nil {
		return SBOMRecord{}, fmt.Errorf("scanner %s: %w", g.bound.name, err)
	}
	if len(doc) > plugin.MaxSBOMBytes {
		return SBOMRecord{}, ErrSBOMDocumentTooLarge
	}
	pkgs, err := ParseSBOM(format, doc)
	if err != nil {
		return SBOMRecord{}, err
	}
	return s.store.Save(ctx, SBOMRecord{
		ImageDigest:   digest,
		Format:        format,
		ImageRef:      imageRef,
		Scanner:       g.bound.scannerType,
		EnvironmentID: envID,
	}, doc, pkgs)
}

// Document returns a stored SBOM for export.
func (s *SBOMService) Document(ctx context.Context, envID, imageRef, format string) (SBOMRecord, []byte, error) {
	format, err := NormalizeSBOMFormat(format)
	if err != nil {
		return SBOMRecord{}, nil, err
	}
	digest, _, err := s.inspectImage(ctx, envID, imageRef)
	if err != nil {
		return SBOMRecord{}, nil, err
	}
	return s.store.Document(ctx, digest, format)
}

// Packages pages through the packages of imageRef's newest SBOM.
func (s *SBOMService) Packages(ctx context.Context, envID, imageRef, search string, page, perPage int) ([]SBOMPackage, int64, error) {
	digest, _, err := s.inspectImage(ctx, envID, imageRef)
	if err != nil {
		return nil, 0, err
	}
	return s.store.Packages(ctx, digest, search, page, perPage)
}

// SBOMEnvironment names one environment fleet search may read.
type SBOMEnvironment struct {
	ID   string
	Name string
}

// SBOMContainerRef is one running container whose image carries a match.
type SBOMContainerRef struct {
	EnvironmentID   string `json:"environmentId"`
	EnvironmentName string `json:"environmentName"`
	ContainerID     string `json:"containerId"`
	ContainerName   string `json:"containerName"`
}

// SBOMSearchHit is one matched package in one image, with where it runs.
type SBOMSearchHit struct {
	SBOMPackage
	ImageDigest string             `json:"imageDigest"`
	ImageRef    string             `json:"imageRef"`
	Containers  []SBOMContainerRef `json:"containers"`
}

// SBOMSearchResult is the fleet search answer. Unreachable lists the
// environments whose containers could not be listed, so a partial answer
// never reads as "not running anywhere".
type SBOMSearchResult struct {
	Hits        []SBOMSearchHit `json:"hits"`
	Unreachable []string        `json:"unreachable"`
}

// ActiveEnvironments returns every active environment, for the handler to
// filter down to the ones the caller may read.
func (s *SBOMService) ActiveEnvironments(ctx context.Context) ([]SBOMEnvironment, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id, name FROM environments WHERE is_active = 1 ORDER BY name LIMIT 1000`)
	if err != nil {
		return nil, fmt.Errorf("listing environments: %w", err)
	}
	defer func() { closeutil.Report(rows.Close(), "rows") }()
	out := []SBOMEnvironment{}
	for rows.Next() {
		var e SBOMEnvironment
		if err := rows.Scan(&e.ID, &e.Name); err != nil {
			return nil, fmt.Errorf("scanning environment: %w", err)
		}
		out = append(out, e)
	}
	return out, rows.Err()
}

// Search answers "which environments and containers run package query,
// optionally below version below" across envs.
func (s *SBOMService) Search(ctx context.Context, query, below string, envs []SBOMEnvironment) (SBOMSearchResult, error) {
	hits, err := s.store.SearchPackages(ctx, query, below)
	if err != nil {
		return SBOMSearchResult{}, err
	}
	refs, err := s.imageRefs(ctx, hits)
	if err != nil {
		return SBOMSearchResult{}, err
	}
	running, unreachable := s.runningByImage(ctx, envs)
	allowed := make(map[string]bool, len(envs))
	for _, e := range envs {
		allowed[e.ID] = true
	}
	return joinSearch(hits, refs, running, unreachable, allowed), nil
}

// sbomOrigin is where a digest's newest SBOM was generated from.
type sbomOrigin struct {
	ref   string
	envID string
}

// joinSearch attaches running containers to each package hit. A hit is
// kept only when its image runs in, or its SBOM came from, an environment
// the caller may read, so search never names another tenant's images.
// Kept pure so the join is tested without a docker daemon.
func joinSearch(hits []PackageHit, refs map[string]sbomOrigin, running map[string][]SBOMContainerRef, unreachable []string, allowed map[string]bool) SBOMSearchResult {
	out := SBOMSearchResult{Hits: make([]SBOMSearchHit, 0, len(hits)), Unreachable: unreachable}
	if out.Unreachable == nil {
		out.Unreachable = []string{}
	}
	for _, h := range hits {
		containers := running[h.ImageDigest]
		origin := refs[h.ImageDigest]
		if len(containers) == 0 && !allowed[origin.envID] {
			continue
		}
		if containers == nil {
			containers = []SBOMContainerRef{}
		}
		out.Hits = append(out.Hits, SBOMSearchHit{
			SBOMPackage: h.SBOMPackage,
			ImageDigest: h.ImageDigest,
			ImageRef:    origin.ref,
			Containers:  containers,
		})
	}
	return out
}

// imageRefs reads the last reference and environment each matched digest
// was generated from.
func (s *SBOMService) imageRefs(ctx context.Context, hits []PackageHit) (map[string]sbomOrigin, error) {
	out := map[string]sbomOrigin{}
	for _, h := range hits { // bounded by maxSBOMRows in SearchPackages
		if _, done := out[h.ImageDigest]; done {
			continue
		}
		var o sbomOrigin
		err := s.db.QueryRowContext(ctx, `SELECT image_ref, COALESCE(environment_id, '') FROM image_sboms
			WHERE image_digest = ? ORDER BY updated_at DESC LIMIT 1`, h.ImageDigest).Scan(&o.ref, &o.envID)
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return nil, fmt.Errorf("reading SBOM image ref: %w", err)
		}
		out[h.ImageDigest] = o
	}
	return out, nil
}

// runningByImage lists running containers in every environment concurrently
// and indexes them by image ID.
func (s *SBOMService) runningByImage(ctx context.Context, envs []SBOMEnvironment) (map[string][]SBOMContainerRef, []string) {
	out := map[string][]SBOMContainerRef{}
	unreachable := []string{}
	if s.pool == nil {
		return out, unreachable
	}
	var mu sync.Mutex
	var wg sync.WaitGroup
	sem := make(chan struct{}, sbomListWorkers)
	for _, env := range envs {
		wg.Add(1)
		sem <- struct{}{}
		// goroutine lifecycle: joined by wg.Wait below; each call is bounded by docker.CallTimeout.
		go func(env SBOMEnvironment) {
			defer wg.Done()
			defer func() { <-sem }()
			refs, err := s.listRunning(ctx, env)
			mu.Lock()
			defer mu.Unlock()
			if err != nil {
				s.logger.Warn("sbom search: listing containers failed", "environment", env.ID, "error", err)
				unreachable = append(unreachable, env.Name)
				return
			}
			for imageID, list := range refs {
				out[imageID] = append(out[imageID], list...)
			}
		}(env)
	}
	wg.Wait()
	slices.Sort(unreachable)
	return out, unreachable
}

func (s *SBOMService) listRunning(ctx context.Context, env SBOMEnvironment) (map[string][]SBOMContainerRef, error) {
	cli, err := s.pool.GetContext(ctx, env.ID)
	if err != nil {
		return nil, fmt.Errorf("getting docker client: %w", err)
	}
	callCtx, cancel := context.WithTimeout(ctx, docker.CallTimeout)
	defer cancel()
	res, err := cli.ContainerList(callCtx, dockerclient.ContainerListOptions{All: false})
	if err != nil {
		return nil, fmt.Errorf("listing containers: %w", err)
	}
	out := map[string][]SBOMContainerRef{}
	for _, c := range res.Items {
		name := ""
		if len(c.Names) > 0 {
			name = strings.TrimPrefix(c.Names[0], "/")
		}
		out[c.ImageID] = append(out[c.ImageID], SBOMContainerRef{
			EnvironmentID:   env.ID,
			EnvironmentName: env.Name,
			ContainerID:     c.ID,
			ContainerName:   name,
		})
	}
	return out, nil
}
