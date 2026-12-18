// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package images

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/moby/moby/api/types/image"
	"github.com/moby/moby/client"

	"github.com/therealmcsparrow/mcharbor/core/redact"
)

const (
	maxKeepLabels    = 50
	maxKeepLabelLen  = 253
	maxOlderThanDays = 3650
	maxPruneErrors   = 20
	reasonUnused     = "unused"
	reasonOlderThan  = "older_than"
	reasonDangling   = "dangling"
	danglingRepoTag  = "<none>:<none>"
	hoursPerDay      = 24
	shortIDLength    = 12
)

// ErrInvalidPruneOptions is returned for options a prune must not run with.
var ErrInvalidPruneOptions = errors.New("invalid prune options")

// PruneOptions narrows which unused images a prune may remove. The zero value keeps the old
// behaviour: every image no container uses.
type PruneOptions struct {
	// OlderThanDays spares images created more recently than this many days ago; 0 means any age.
	OlderThanDays int `json:"olderThanDays"`
	// KeepLabels spares an image carrying a label named "key" or matching "key=value".
	KeepLabels []string `json:"keepLabels"`
	// DanglingOnly limits the prune to images without a tag.
	DanglingOnly bool `json:"danglingOnly"`
	// DryRun lists what would be removed and removes nothing.
	DryRun bool `json:"dryRun"`
}

// Validate rejects options that could widen a prune by accident, so a bad value never
// silently turns into "remove everything".
func (o PruneOptions) Validate() error {
	if o.OlderThanDays < 0 || o.OlderThanDays > maxOlderThanDays {
		return fmt.Errorf("%w: olderThanDays must be between 0 and %d", ErrInvalidPruneOptions, maxOlderThanDays)
	}
	if len(o.KeepLabels) > maxKeepLabels {
		return fmt.Errorf("%w: at most %d keep labels", ErrInvalidPruneOptions, maxKeepLabels)
	}
	for _, l := range o.KeepLabels {
		key, _, _ := strings.Cut(strings.TrimSpace(l), "=")
		if strings.TrimSpace(key) == "" || len(l) > maxKeepLabelLen {
			return fmt.Errorf("%w: a keep label needs a key", ErrInvalidPruneOptions)
		}
	}
	return nil
}

// PruneCandidate is one image a prune removed, or in a dry run would remove.
type PruneCandidate struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Size    int64  `json:"size"`
	AgeDays int    `json:"ageDays"`
	// Reason is a code the UI translates: unused, older_than or dangling.
	Reason string `json:"reason"`
}

// PruneOutcome extends Docker's prune report with what the filters decided.
type PruneOutcome struct {
	image.PruneReport
	DryRun     bool             `json:"dryRun"`
	Candidates []PruneCandidate `json:"candidates"`
	// Errors holds the daemon's own message for each image it refused to remove.
	Errors []string `json:"errors,omitempty"`
	// RestoreFailures counts refused images whose removed tags could not all be put back.
	RestoreFailures int `json:"restoreFailures,omitempty"`
}

// Prune removes the unused images o allows, one by one and never with force, so an image a
// container or another image still needs is reported and left in place.
func (s *Service) Prune(ctx context.Context, envID string, o PruneOptions) (PruneOutcome, error) {
	if err := o.Validate(); err != nil {
		return PruneOutcome{}, err
	}
	cli, err := s.getClient(ctx, envID)
	if err != nil {
		return PruneOutcome{}, err
	}

	listCtx, cancel := context.WithTimeout(ctx, s.timeout())
	// Not All: intermediate layers are not images of their own; PruneChildren removes them with their parent.
	imagesRes, err := cli.ImageList(listCtx, client.ImageListOptions{All: false})
	cancel()
	if err != nil {
		return PruneOutcome{}, fmt.Errorf("listing images for prune: %w", err)
	}
	// Without the container cross-reference an image in use cannot be told from a free one.
	ctrCtx, ctrCancel := context.WithTimeout(ctx, s.timeout())
	ctrRes, err := cli.ContainerList(ctrCtx, client.ContainerListOptions{All: true})
	ctrCancel()
	if err != nil {
		return PruneOutcome{}, fmt.Errorf("listing containers for prune: %w", err)
	}
	inUse := make(map[string]bool, len(ctrRes.Items))
	for _, c := range ctrRes.Items {
		inUse[c.ImageID] = true
	}

	now := s.now()
	out := PruneOutcome{DryRun: o.DryRun, Candidates: []PruneCandidate{}}
	for _, img := range imagesRes.Items {
		reason, ok := o.allows(img, inUse[img.ID], now)
		if !ok {
			continue
		}
		cand := PruneCandidate{ID: img.ID, Name: imageDisplayName(img), Size: img.Size, AgeDays: ageDays(img.Created, now), Reason: reason}
		if o.DryRun {
			out.Candidates = append(out.Candidates, cand)
			out.SpaceReclaimed += sizeOf(img)
			continue
		}
		deleted, rmErr := s.removeImage(ctx, cli, img)
		out.ImagesDeleted = append(out.ImagesDeleted, deleted...)
		if rmErr != nil {
			if errors.Is(rmErr, errTagsNotRestored) {
				out.RestoreFailures++
			}
			if len(out.Errors) < maxPruneErrors {
				out.Errors = append(out.Errors, redact.ErrorDetail(fmt.Sprintf("%s: %s", cand.Name, rmErr.Error())))
			}
			continue
		}
		out.SpaceReclaimed += sizeOf(img)
		out.Candidates = append(out.Candidates, cand)
	}
	return out, nil
}

// removeImage removes img without force. An image with several tags is untagged one
// reference at a time (the last untag deletes it), because removing it by ID is refused
// while more than one repository points at it. If an untag is refused, the earlier ones are undone.
func (s *Service) removeImage(ctx context.Context, cli *client.Client, img image.Summary) ([]image.DeleteResponse, error) {
	refs := []string{img.ID}
	if tags := realTags(img); len(tags) > 1 {
		refs = tags
	}
	var deleted []image.DeleteResponse
	for i, ref := range refs {
		rmCtx, cancel := context.WithTimeout(ctx, s.timeout())
		res, err := cli.ImageRemove(rmCtx, ref, client.ImageRemoveOptions{PruneChildren: true})
		cancel()
		if err != nil {
			// The refusal usually comes on the last untag (a child image needs the layers), after
			// the other tags are gone; put them back so a refused image keeps every tag.
			if rerr := s.restoreTags(ctx, cli, refs[:i], img.ID); rerr != nil {
				return nil, fmt.Errorf("%w; %w", err, rerr)
			}
			return nil, err
		}
		deleted = append(deleted, res.Items...)
	}
	return deleted, nil
}

// restoreNote is the audit-detail suffix naming images that lost tags a refused prune could not restore.
func restoreNote(failures int) string {
	if failures == 0 {
		return ""
	}
	return fmt.Sprintf(", %d with tags not restored", failures)
}

// errTagsNotRestored marks a refusal after which some removed tags could not be put back.
var errTagsNotRestored = errors.New("tags not restored")

// restoreTags re-creates the removed tags on the image with ID imageID, never through a tag
// name the daemon just refused. Tags that cannot be restored are logged and returned, so the
// refusal detail and the audit entry say the image lost them.
func (s *Service) restoreTags(ctx context.Context, cli *client.Client, removed []string, imageID string) error {
	var failed []string
	for _, tag := range removed {
		tagCtx, cancel := context.WithTimeout(ctx, s.timeout())
		_, err := cli.ImageTag(tagCtx, client.ImageTagOptions{Source: imageID, Target: tag})
		cancel()
		if err != nil {
			slog.Error("restoring an image tag after a refused prune", "tag", tag, "error", err)
			failed = append(failed, tag)
		}
	}
	if len(failed) > 0 {
		return fmt.Errorf("%w: %s", errTagsNotRestored, strings.Join(failed, ", "))
	}
	return nil
}

// realTags lists the tags of img that name a repository.
func realTags(img image.Summary) []string {
	var tags []string
	for _, t := range img.RepoTags {
		if t != danglingRepoTag {
			tags = append(tags, t)
		}
	}
	return tags
}

// allows reports whether a prune with these options may remove img, and why.
func (o PruneOptions) allows(img image.Summary, used bool, now time.Time) (string, bool) {
	if used || img.Containers > 0 {
		return "", false
	}
	dangling := isDangling(img)
	if o.DanglingOnly && !dangling {
		return "", false
	}
	if o.OlderThanDays > 0 {
		cutoff := now.Add(-time.Duration(o.OlderThanDays) * hoursPerDay * time.Hour)
		if time.Unix(img.Created, 0).After(cutoff) {
			return "", false
		}
	}
	for _, keep := range o.KeepLabels {
		if hasLabel(img.Labels, keep) {
			return "", false
		}
	}
	switch {
	case dangling:
		return reasonDangling, true
	case o.OlderThanDays > 0:
		return reasonOlderThan, true
	}
	return reasonUnused, true
}

// hasLabel matches a "key" or "key=value" keep rule against an image's labels.
func hasLabel(labels map[string]string, rule string) bool {
	key, want, hasValue := strings.Cut(strings.TrimSpace(rule), "=")
	got, ok := labels[strings.TrimSpace(key)]
	if !ok {
		return false
	}
	return !hasValue || got == want
}

// isDangling is true for an image no tag points at.
func isDangling(img image.Summary) bool {
	for _, t := range img.RepoTags {
		if t != danglingRepoTag {
			return false
		}
	}
	return true
}

func imageDisplayName(img image.Summary) string {
	for _, t := range img.RepoTags {
		if t != danglingRepoTag {
			return t
		}
	}
	return strings.TrimPrefix(img.ID, "sha256:")[:min(shortIDLength, len(strings.TrimPrefix(img.ID, "sha256:")))]
}

func ageDays(created int64, now time.Time) int {
	d := int(now.Sub(time.Unix(created, 0)).Hours() / hoursPerDay)
	return max(d, 0)
}

func sizeOf(img image.Summary) uint64 {
	if img.Size > 0 {
		return uint64(img.Size)
	}
	return 0
}
