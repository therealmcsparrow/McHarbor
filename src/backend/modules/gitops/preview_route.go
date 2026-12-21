// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package gitops

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"regexp"
	"strings"
	"time"

	"github.com/therealmcsparrow/mcharbor/core/audit"
	hostnamesc "github.com/therealmcsparrow/mcharbor/core/contracts/hostnames"
	"github.com/therealmcsparrow/mcharbor/core/rbac"
	"github.com/therealmcsparrow/mcharbor/core/redact"
)

// routeReleaseGrace is how long a release that finds no provider installed keeps being retried
// before the lease is dropped: a plugin being repaired is briefly absent, one that was
// uninstalled never comes back and took its routes with it.
const routeReleaseGrace = 24 * time.Hour

// Route states a preview records for the hostname a provider holds.
const (
	routeRequesting = "requesting"
	routeReleasing  = "release_pending"
	routeOrphaned   = "orphaned"
)

// ErrRouteConfig reports a preview-routing setting the pipeline cannot be saved with. The
// reason is a fixed phrase the operator reads, never a wrapped internal error.
type ErrRouteConfig struct{ Reason string }

// routeConfigSentences is what each reason tells the operator who tried to save the settings.
var routeConfigSentences = map[string]string{
	"provider":    "the chosen hostname provider is not installed",
	"owner":       "the provider's routes run as the preview owner: only an administrator may name a user other than yourself",
	"environment": "choose the environment the provider publishes in",
	"target":      "name the container with {stack} so the hostname can only reach the preview's own stack",
	"access":      "you may not manage the route environment, or the preview owner may not",
	"port":        "the port must be between 1 and 65535",
	"hostname":    "set a base domain or a hostname template so each preview has a hostname",
}

// Error returns the sentence for the reason.
func (e *ErrRouteConfig) Error() string {
	if s, ok := routeConfigSentences[e.Reason]; ok {
		return s
	}
	return "the preview routing settings are not valid"
}

// SetHostnames wires the hostname port previews are published through. A nil port keeps every
// preview URL informational.
func (s *Service) SetHostnames(p hostnamesc.Port) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.hostnames = p
}

func (s *Service) hostnamePort() hostnamesc.Port {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.hostnames
}

// HostnameProviders lists the hostname providers the installed plugins declare.
func (s *Service) HostnameProviders() []hostnamesc.Provider {
	if p := s.hostnamePort(); p != nil {
		return p.Providers()
	}
	return []hostnamesc.Provider{}
}

// routeHostPattern is a lower-case dotted DNS name whose last label is alphabetic, so a base
// domain or template can never resolve to an address, a port or a wildcard.
var routeHostPattern = regexp.MustCompile(`^([a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?\.)+[a-z]{2,63}$`)

// routeTargetPattern is a container name that starts with the preview's own stack and adds only
// name characters, so no suffix can turn it into another host, path or port.
var routeTargetPattern = regexp.MustCompile(`^\{stack\}[A-Za-z0-9_{}-]*$`)

// authorizeRoute decides who a pipeline's preview routes run as and whether the saver may
// publish them. Whoever changes the routing becomes its owner, so the provider acts with the
// saver's own reach; only an administrator (roles.manage) may name another user, and the named
// user must then hold the same access. The saver must manage the route environment, which keeps a
// gitops.manage holder from exposing a container in an environment they cannot reach. A save
// that leaves the routing untouched keeps its owner and is not re-judged.
func (s *Service) authorizeRoute(ctx context.Context, saver string, before, p *Pipeline, in *PreviewPolicyInput) error {
	if p.PreviewRouteProvider == "" {
		return nil
	}
	named := in != nil && in.OwnerUserID != nil && strings.TrimSpace(*in.OwnerUserID) != "" &&
		strings.TrimSpace(*in.OwnerUserID) != before.PreviewOwnerUserID
	changed := named || before.PreviewRouteProvider != p.PreviewRouteProvider ||
		before.PreviewRouteEnvironmentID != p.PreviewRouteEnvironmentID ||
		before.PreviewRouteTarget != p.PreviewRouteTarget || before.PreviewRoutePort != p.PreviewRoutePort ||
		before.PreviewBaseDomain != p.PreviewBaseDomain || before.PreviewHostnameTemplate != p.PreviewHostnameTemplate
	if !changed {
		return nil
	}
	checker := s.rbac()
	if checker == nil || strings.TrimSpace(saver) == "" {
		return &ErrRouteConfig{Reason: "access"}
	}
	owner := saver
	if named {
		owner = strings.TrimSpace(*in.OwnerUserID)
	}
	// An administrator who sends the current owner back unchanged (the dialog always does)
	// keeps that owner instead of taking the pipeline over by editing a port.
	keep := !named && in != nil && in.OwnerUserID != nil && before.PreviewOwnerUserID != "" &&
		strings.TrimSpace(*in.OwnerUserID) == before.PreviewOwnerUserID
	if keep {
		if admin, err := checker.HasPermission(ctx, saver, "", rbac.PermRolesManage); err == nil && admin {
			owner = before.PreviewOwnerUserID
		}
	}
	if owner != saver {
		if admin, err := checker.HasPermission(ctx, saver, "", rbac.PermRolesManage); err != nil || !admin {
			return &ErrRouteConfig{Reason: "owner"}
		}
	}
	for _, who := range []string{saver, owner} {
		if ok, err := checker.HasPermission(ctx, who, p.PreviewRouteEnvironmentID, rbac.PermEnvironmentsManage); err != nil || !ok {
			return &ErrRouteConfig{Reason: "access"}
		}
	}
	p.PreviewOwnerUserID = owner
	return nil
}

// validatePreviewRoute holds a pipeline's routing settings to what a provision can act on: a
// declared provider, the principal the calls run as, the environment the provider publishes
// in, a target inside the preview's own stack and a port, and a hostname the template resolves to.
func (s *Service) validatePreviewRoute(p *Pipeline) error {
	if p.PreviewRouteProvider == "" {
		return nil
	}
	declared := false
	for _, d := range s.HostnameProviders() {
		if d.Plugin == p.PreviewRouteProvider {
			declared = true
			break
		}
	}
	host := previewHost(p, &PRPreview{PRNumber: "1", SourceBranch: "branch"})
	switch {
	case !declared:
		return &ErrRouteConfig{Reason: "provider"}
	case strings.TrimSpace(p.PreviewOwnerUserID) == "":
		return &ErrRouteConfig{Reason: "owner"}
	case p.PreviewRouteEnvironmentID == "":
		return &ErrRouteConfig{Reason: "environment"}
	case !routeTargetPattern.MatchString(p.PreviewRouteTarget):
		return &ErrRouteConfig{Reason: "target"}
	case p.PreviewRoutePort < 1 || p.PreviewRoutePort > 65535:
		return &ErrRouteConfig{Reason: "port"}
	case host == "" || len(host) > 253 || !routeHostPattern.MatchString(host):
		return &ErrRouteConfig{Reason: "hostname"}
	}
	return nil
}

// previewUpstream resolves the pipeline's target template for one preview.
func previewUpstream(pipeline *Pipeline, preview *PRPreview) hostnamesc.Upstream {
	target := strings.ReplaceAll(pipeline.PreviewRouteTarget, "{stack}", previewStackName(pipeline, preview))
	target = strings.ReplaceAll(target, "{number}", preview.PRNumber)
	return hostnamesc.Upstream{Target: target, Port: pipeline.PreviewRoutePort}
}

func (s *Service) execRoute(ctx context.Context, query string, args ...any) error {
	_, err := s.db.ExecContext(context.WithoutCancel(ctx), query, args...)
	return err
}

// routeWarning records why a preview kept its informational URL, or why a release is owed.
func (s *Service) routeWarning(ctx context.Context, preview *PRPreview, msg string) {
	preview.RouteWarning = msg
	if err := s.execRoute(ctx, `UPDATE gitops_pr_previews SET route_warning = ?, updated_at = ? WHERE id = ?`,
		msg, time.Now().UTC().Format(time.RFC3339), preview.ID); err != nil {
		slog.Warn("gitops: recording the preview route warning failed", "preview", preview.ID, "error", err)
	}
}

// routeFailure turns a provider error into the sentence the operator reads on the preview.
func routeFailure(provider string, err error) string {
	var refusal *hostnamesc.RefusalError
	switch {
	case errors.Is(err, hostnamesc.ErrUnavailable):
		return fmt.Sprintf("the hostname provider %s is not installed", provider)
	case errors.As(err, &refusal):
		return redact.ErrorDetail(refusal.Message)
	}
	return redact.ErrorDetail(err.Error())
}

// acquireRoute asks the pipeline's provider to publish the preview's hostname and, when it
// does, makes the provider's URL the preview's. Anything short of that leaves the preview with
// its informational URL and a warning; routing never fails a preview.
//
// The lease is written before the request is made, so a crash between the provider acting and
// this process hearing about it still leaves a row that teardown releases.
func (s *Service) acquireRoute(ctx context.Context, pipeline *Pipeline, preview *PRPreview) {
	host := previewHost(pipeline, preview)
	// A lease held under another provider, environment or hostname (a reopened preview whose
	// pipeline was edited meanwhile) is given back before anything new is asked for, and a
	// failed release stops here so the old hostname is never overwritten and lost.
	if preview.RouteHostname != "" && (pipeline.PreviewRouteProvider == "" || preview.RouteHostname != host ||
		preview.RouteProvider != pipeline.PreviewRouteProvider || preview.RouteEnvironmentID != pipeline.PreviewRouteEnvironmentID) {
		if err := s.releaseRoute(ctx, preview); err != nil {
			slog.Warn("gitops: releasing a stale preview route failed", "preview", preview.ID, "error", err)
			return
		}
	}
	if pipeline.PreviewRouteProvider == "" {
		return
	}
	port := s.hostnamePort()
	if port == nil || host == "" {
		msg := "no hostname provider is available"
		if port != nil {
			msg = "the pipeline's hostname template names no hostname"
		}
		s.routeWarning(ctx, preview, msg)
		return
	}
	owner := strings.TrimSpace(pipeline.PreviewOwnerUserID)
	if !s.ownerMayRoute(ctx, owner, pipeline.PreviewRouteEnvironmentID) {
		s.routeWarning(ctx, preview, "the preview owner may no longer manage the route environment, so no hostname was requested; the preview keeps its informational URL")
		return
	}
	now := time.Now().UTC().Format(time.RFC3339)
	if err := s.execRoute(ctx,
		`UPDATE gitops_pr_previews SET route_provider = ?, route_environment_id = ?, route_hostname = ?,
		        route_owner_user_id = ?, route_status = ?, route_warning = '', updated_at = ? WHERE id = ?`,
		pipeline.PreviewRouteProvider, pipeline.PreviewRouteEnvironmentID, host, owner, routeRequesting, now, preview.ID,
	); err != nil {
		s.routeWarning(ctx, preview, "recording the preview route failed, so no hostname was requested")
		slog.Warn("gitops: recording the preview route failed", "preview", preview.ID, "error", err)
		return
	}
	preview.RouteProvider, preview.RouteEnvironmentID = pipeline.PreviewRouteProvider, pipeline.PreviewRouteEnvironmentID
	preview.RouteHostname, preview.RouteOwnerUserID, preview.RouteStatus = host, owner, routeRequesting

	lease, err := port.Request(ctx, owner, pipeline.PreviewRouteProvider, pipeline.PreviewRouteEnvironmentID, host, previewUpstream(pipeline, preview))
	if err != nil {
		slog.Warn("gitops: the hostname provider refused a preview route", "preview", preview.ID, "provider", pipeline.PreviewRouteProvider, "error", err)
		s.clearRoute(ctx, preview, routeFailure(pipeline.PreviewRouteProvider, err)+"; the preview keeps its informational URL")
		return
	}
	preview.RouteHostname, preview.RouteStatus, preview.RouteWarning = lease.Hostname, lease.Status, lease.Detail
	if lease.URL != "" {
		preview.URL = lease.URL
	}
	if err := s.execRoute(ctx,
		`UPDATE gitops_pr_previews SET route_hostname = ?, route_status = ?, route_warning = ?, url = ?, updated_at = ? WHERE id = ?`,
		lease.Hostname, lease.Status, lease.Detail, preview.URL, time.Now().UTC().Format(time.RFC3339), preview.ID,
	); err != nil {
		slog.Error("gitops: recording a granted preview route failed; releasing it", "preview", preview.ID, "error", err)
		if rerr := s.releaseRoute(ctx, preview); rerr != nil {
			slog.Warn("gitops: releasing an unrecorded preview route failed", "preview", preview.ID, "error", rerr)
		}
	}
}

// ownerMayRoute re-checks, when a hostname is about to be requested, that the owner still holds
// environments.manage on the route environment; an owner who was removed or disabled does not.
func (s *Service) ownerMayRoute(ctx context.Context, owner, envID string) bool {
	checker := s.unattendedRBAC()
	if checker == nil || owner == "" {
		return false
	}
	ok, err := checker.HasPermission(ctx, owner, envID, rbac.PermEnvironmentsManage)
	return err == nil && ok
}

// clearRoute forgets the lease columns once the provider no longer holds the hostname, and
// records warning in their place.
func (s *Service) clearRoute(ctx context.Context, preview *PRPreview, warning string) {
	preview.RouteProvider, preview.RouteEnvironmentID, preview.RouteHostname = "", "", ""
	preview.RouteOwnerUserID, preview.RouteStatus, preview.RouteWarning = "", "", warning
	if err := s.execRoute(ctx,
		`UPDATE gitops_pr_previews SET route_provider = '', route_environment_id = '', route_hostname = '',
		        route_owner_user_id = '', route_status = '', route_warning = ?, updated_at = ? WHERE id = ?`,
		warning, time.Now().UTC().Format(time.RFC3339), preview.ID,
	); err != nil {
		slog.Warn("gitops: clearing the preview route failed", "preview", preview.ID, "error", err)
	}
}

// releaseRoute gives the preview's hostname back. A failure keeps the lease on the row with a
// warning, so the reaper's next tick retries it and nothing is left published.
func (s *Service) releaseRoute(ctx context.Context, preview *PRPreview) error {
	if preview.RouteHostname == "" {
		return nil
	}
	port := s.hostnamePort()
	var err error
	if port == nil {
		err = hostnamesc.ErrUnavailable
	} else {
		err = port.Release(ctx, preview.RouteOwnerUserID, hostnamesc.Lease{
			Plugin: preview.RouteProvider, EnvironmentID: preview.RouteEnvironmentID, Hostname: preview.RouteHostname,
		})
	}
	if err == nil {
		s.clearRoute(ctx, preview, "")
		return nil
	}
	preview.RouteStatus = routeReleasing
	if uerr := s.execRoute(ctx,
		`UPDATE gitops_pr_previews SET route_status = ?, route_warning = ?, updated_at = ? WHERE id = ?`,
		routeReleasing, "releasing "+preview.RouteHostname+" failed, it will be retried: "+routeFailure(preview.RouteProvider, err),
		time.Now().UTC().Format(time.RFC3339), preview.ID,
	); uerr != nil {
		slog.Warn("gitops: recording the pending route release failed", "preview", preview.ID, "error", uerr)
	}
	return fmt.Errorf("gitops: releasing the preview hostname %s: %w", preview.RouteHostname, err)
}

// retryRouteReleases is the reaper's step for previews that finished while their provider could
// not release the hostname. A lease whose provider has been absent past routeReleaseGrace is
// dropped, since there is no one left to call.
func (s *Service) retryRouteReleases(ctx context.Context) error {
	ids, err := s.previewIDs(ctx,
		`SELECT id FROM gitops_pr_previews
		 WHERE route_hostname != '' AND route_status = ?
		 ORDER BY updated_at ASC LIMIT ?`,
		routeReleasing, reapBatch)
	if err != nil {
		return fmt.Errorf("gitops: selecting preview routes to release: %w", err)
	}
	var firstErr error
	for _, id := range ids {
		preview, err := s.previewByID(ctx, id)
		if err != nil || preview == nil {
			continue
		}
		rerr := s.releaseRoute(ctx, preview)
		if rerr != nil && errors.Is(rerr, hostnamesc.ErrUnavailable) && routeAbandoned(preview) {
			slog.Warn("gitops: dropping a preview route whose provider never came back", "preview", id, "hostname", preview.RouteHostname)
			s.clearRoute(ctx, preview, "the hostname provider was uninstalled before it released "+preview.RouteHostname)
			continue
		}
		if rerr != nil && !errors.Is(rerr, hostnamesc.ErrUnavailable) && !s.ownerMayRoute(ctx, preview.RouteOwnerUserID, preview.RouteEnvironmentID) {
			s.orphanRoute(ctx, preview)
			continue
		}
		if rerr != nil {
			slog.Warn("gitops: retrying a preview route release failed", "preview", id, "error", rerr)
			if firstErr == nil {
				firstErr = rerr
			}
		}
	}
	return firstErr
}

// previewIDs reads one column of preview ids, closing the cursor before the caller acts on
// any of them so a release never runs while a read is open.
func (s *Service) previewIDs(ctx context.Context, query string, args ...any) ([]string, error) {
	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("gitops: querying preview ids: %w", err)
	}
	defer func() {
		if cerr := rows.Close(); cerr != nil {
			slog.Warn("gitops: closing rows failed", "error", cerr)
		}
	}()
	var ids []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, fmt.Errorf("gitops: scanning a preview id: %w", err)
		}
		ids = append(ids, id)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("gitops: reading preview ids: %w", err)
	}
	return ids, nil
}

// routeAbandoned reports whether a preview closed long enough ago that an absent provider is
// not coming back for its hostname.
func routeAbandoned(preview *PRPreview) bool {
	closed, err := time.Parse(time.RFC3339, preview.ClosedAt)
	return err == nil && time.Since(closed) > routeReleaseGrace
}

// releasePipelineRoutes gives back every hostname the pipeline's previews hold, so deleting the
// pipeline never cascades the only record of a published route away.
func (s *Service) releasePipelineRoutes(ctx context.Context, pipelineID string) error {
	var held []string
	after := ""
	for {
		ids, err := s.previewIDs(ctx,
			`SELECT id FROM gitops_pr_previews
			 WHERE pipeline_id = ? AND route_hostname != '' AND route_status != ? AND id > ?
			 ORDER BY id ASC LIMIT ?`, pipelineID, routeOrphaned, after, reapBatch)
		if err != nil {
			return fmt.Errorf("gitops: selecting the pipeline's preview routes: %w", err)
		}
		if len(ids) == 0 {
			break
		}
		after = ids[len(ids)-1]
		for _, id := range ids {
			preview, err := s.previewByID(ctx, id)
			if err != nil {
				return err
			}
			if preview == nil {
				continue
			}
			host := preview.RouteHostname
			err = s.releaseRoute(ctx, preview)
			switch {
			case err == nil:
			case errors.Is(err, hostnamesc.ErrUnavailable) && routeAbandoned(preview):
				// Past the reaper's 24 h wait nobody is left to call; a provider that is only
				// briefly missing (a repair) must not let the delete drop the record.
				slog.Warn("gitops: dropping a preview route whose provider never came back", "preview", preview.ID, "hostname", host)
			case !s.ownerMayRoute(ctx, preview.RouteOwnerUserID, preview.RouteEnvironmentID):
				s.orphanRoute(ctx, preview)
			default:
				held = append(held, host)
			}
		}
	}
	if len(held) > 0 {
		return &ErrRoutesHeld{Hosts: held}
	}
	return nil
}

// ErrRoutesHeld refuses a pipeline delete while some of its previews' hostnames could not be
// given back, so the rows that record them are not cascaded away.
type ErrRoutesHeld struct{ Hosts []string }

// Error lists the hostnames the provider still holds.
func (e *ErrRoutesHeld) Error() string {
	return "these preview hostnames could not be released and are still published: " + strings.Join(e.Hosts, ", ")
}

// orphanRoute marks a lease nobody can release any more, because its owner lost the access the
// provider checks, so it stops being retried and the operator is told to remove it by hand.
func (s *Service) orphanRoute(ctx context.Context, preview *PRPreview) {
	msg := "orphaned: the preview owner can no longer release " + preview.RouteHostname + " through " + preview.RouteProvider + "; remove it in the provider by hand"
	preview.RouteStatus, preview.RouteWarning = routeOrphaned, msg
	if err := s.execRoute(ctx,
		`UPDATE gitops_pr_previews SET route_status = ?, route_warning = ?, updated_at = ? WHERE id = ?`,
		routeOrphaned, msg, time.Now().UTC().Format(time.RFC3339), preview.ID,
	); err != nil {
		slog.Warn("gitops: recording an orphaned preview route failed", "preview", preview.ID, "error", err)
	}
	slog.Warn("gitops: a preview route is orphaned", "preview", preview.ID, "hostname", preview.RouteHostname, "provider", preview.RouteProvider)
	s.recordAudit(ctx, "", audit.Entry{
		Action:        "gitops.preview.route_orphaned",
		Severity:      "warning",
		EntityType:    "gitops_pr_preview",
		EntityID:      preview.ID,
		EntityName:    "PR #" + preview.PRNumber,
		EnvironmentID: preview.RouteEnvironmentID,
		Details:       "hostname " + preview.RouteHostname + " is still published by " + preview.RouteProvider + " and must be removed by hand",
	})
}

// refreshRoutes re-reads the provisioning state of active previews whose route is not yet
// active, so a certificate that arrives after provisioning turns the state from pending to
// active. A provider that cannot answer leaves the stored state in place.
func (s *Service) refreshRoutes(ctx context.Context) {
	port := s.hostnamePort()
	if port == nil {
		return
	}
	ids, err := s.previewIDs(ctx,
		`SELECT id FROM gitops_pr_previews
		 WHERE status = ? AND route_hostname != '' AND route_status IN (?, ?)
		 ORDER BY updated_at ASC LIMIT ?`,
		previewActive, hostnamesc.StatusPending, hostnamesc.StatusFailed, reapBatch)
	if err != nil {
		slog.Warn("gitops: selecting preview routes to refresh failed", "error", err)
		return
	}
	for _, id := range ids {
		preview, err := s.previewByID(ctx, id)
		if err != nil || preview == nil {
			continue
		}
		l, err := port.Status(ctx, preview.RouteOwnerUserID, hostnamesc.Lease{
			Plugin: preview.RouteProvider, EnvironmentID: preview.RouteEnvironmentID, Hostname: preview.RouteHostname,
		})
		if err != nil {
			slog.Warn("gitops: refreshing a preview route failed", "preview", id, "error", err)
			continue
		}
		if err := s.execRoute(ctx,
			`UPDATE gitops_pr_previews SET route_status = ?, route_warning = ?, updated_at = ? WHERE id = ? AND status = ?`,
			l.Status, l.Detail, time.Now().UTC().Format(time.RFC3339), id, previewActive,
		); err != nil {
			slog.Warn("gitops: recording a refreshed preview route failed", "preview", id, "error", err)
		}
	}
}
