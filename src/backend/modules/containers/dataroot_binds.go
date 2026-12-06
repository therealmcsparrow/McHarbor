// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package containers

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"path"
	"regexp"
	"strings"
	"time"

	"github.com/moby/moby/api/types/container"

	dr "github.com/therealmcsparrow/mcharbor/core/contracts/dataroot"
	"github.com/therealmcsparrow/mcharbor/core/i18n"
	"github.com/therealmcsparrow/mcharbor/core/response"
)

// dataRootLabel records which data root a container's default binds were resolved under.
const dataRootLabel = "com.mcharbor.data-root"

// dataRootNameLabel records the folder name the container claimed, so removal releases that
// name even after the container was renamed.
const dataRootNameLabel = "com.mcharbor.data-root.name"

// Codes the dataroot module registers translations for; this module only answers with them.
const (
	ErrDataRootNameTaken   i18n.MsgCode = "err.data_root.name_taken"
	ErrDataRootNotSet      i18n.MsgCode = "err.data_root.missing"
	ErrDataRootInvalidBind i18n.MsgCode = "err.data_root.invalid_path"
)

var (
	errDataRootNotSet     = errors.New("no data root is set for this environment")
	errDefaultBindInvalid = errors.New("invalid default bind")
	containerFolderName   = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9_.-]*$`)
	// defaultBindSub admits plain path segments only: a ':' or ',' would end the bind's source
	// field in the Docker spec, and anything else outside this set has no business in a folder name.
	defaultBindSub = regexp.MustCompile(`^[a-zA-Z0-9_.-]+(/[a-zA-Z0-9_.-]+)*$`)
)

// releaseTimeout bounds a release that runs after the request's own deadline may have passed.
const releaseTimeout = 10 * time.Second

// DefaultBind asks for the folder <root>/<container>/<Sub> mounted at Target; the server
// resolves the host side, so a client never composes a path under the root itself.
type DefaultBind struct {
	Sub      string `json:"sub"`
	Target   string `json:"target"`
	ReadOnly bool   `json:"readOnly,omitempty"`
}

// SetDataRoot wires the optional data-root resolver; nil makes defaultBinds a refused request
// rather than a silently unmounted container.
func (s *Service) SetDataRoot(r dr.Resolver) { s.dataRoot = r }

// applyDefaultBinds returns req with its default binds appended to HostConfig.Binds after the
// explicit ones, plus the data-root label. A request with none comes back unchanged and claims
// nothing. The caller's request is never mutated.
func applyDefaultBinds(ctx context.Context, res dr.Resolver, envID string, req CreateRequest) (CreateRequest, error) {
	if len(req.DefaultBinds) == 0 {
		return req, nil
	}
	if !containerFolderName.MatchString(req.Name) {
		return req, fmt.Errorf("%w: a container name is needed to name its folder", errDefaultBindInvalid)
	}
	targets := make(map[string]bool, len(req.DefaultBinds))
	subs := make([]string, len(req.DefaultBinds))
	for i, b := range req.DefaultBinds {
		sub := path.Clean(b.Sub)
		if !defaultBindSub.MatchString(b.Sub) || path.IsAbs(sub) || sub == "." || sub == ".." || strings.HasPrefix(sub, "../") {
			return req, fmt.Errorf("%w: sub %q", errDefaultBindInvalid, b.Sub)
		}
		if !strings.HasPrefix(b.Target, "/") || strings.Contains(b.Target, ":") || targets[b.Target] {
			return req, fmt.Errorf("%w: target %q", errDefaultBindInvalid, b.Target)
		}
		targets[b.Target] = true
		subs[i] = sub
	}
	root, err := dr.RootOf(ctx, res, envID)
	if err != nil {
		return req, fmt.Errorf("reading the data root: %w", err)
	}
	if !root.Set {
		return req, errDataRootNotSet
	}
	dir, err := res.Allocate(ctx, envID, dr.Allocation{Name: req.Name, Kind: "container", Ref: req.Name})
	if err != nil {
		return req, fmt.Errorf("allocating the data directory: %w", err)
	}
	hc := container.HostConfig{}
	if req.HostConfig != nil {
		hc = *req.HostConfig
	}
	hc.Binds = append([]string(nil), hc.Binds...)
	for i, b := range req.DefaultBinds {
		bind := path.Join(dir, subs[i]) + ":" + b.Target
		if b.ReadOnly {
			bind += ":ro"
		}
		hc.Binds = append(hc.Binds, bind)
	}
	labels := make(map[string]string, len(req.Labels)+1)
	for k, v := range req.Labels {
		labels[k] = v
	}
	labels[dataRootLabel] = root.Path
	labels[dataRootNameLabel] = req.Name
	req.HostConfig, req.Labels = &hc, labels
	return req, nil
}

// releaseDataDir frees a container's folder name after a failed create or a removal. It runs on
// a context detached from the request, so a create that failed on its deadline still releases;
// a failure is logged, because the caller's own outcome is already decided.
func (s *Service) releaseDataDir(ctx context.Context, envID, name string) {
	if name == "" {
		return
	}
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), releaseTimeout)
	defer cancel()
	if err := dr.ReleaseIn(ctx, s.dataRoot, envID, "container", name); err != nil {
		slog.Warn("containers: releasing the data-root folder name failed", "env", envID, "name", name, "error", err)
	}
}

// dataRootNameOf returns the folder name a container claimed, or "" when it has no data-root
// allocation; containers created before the name label fall back to their own name.
func dataRootNameOf(info container.InspectResponse) string {
	if info.Config == nil || info.Config.Labels[dataRootLabel] == "" {
		return ""
	}
	if name := info.Config.Labels[dataRootNameLabel]; name != "" {
		return name
	}
	return strings.TrimPrefix(info.Name, "/")
}

// writeDataRootError answers the failures applyDefaultBinds raises and reports whether it did.
func writeDataRootError(w http.ResponseWriter, r *http.Request, err error) bool {
	switch {
	case errors.Is(err, dr.ErrNameTaken):
		response.ConflictCode(w, r, ErrDataRootNameTaken)
	case errors.Is(err, errDataRootNotSet):
		response.BadRequestCode(w, r, ErrDataRootNotSet)
	case errors.Is(err, errDefaultBindInvalid):
		response.BadRequestCode(w, r, ErrDataRootInvalidBind)
	default:
		return false
	}
	return true
}
