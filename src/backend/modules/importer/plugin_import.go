// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package importer

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/therealmcsparrow/mcharbor/core/auth"
	"github.com/therealmcsparrow/mcharbor/core/i18n"
	"github.com/therealmcsparrow/mcharbor/core/plugincaps"
	"github.com/therealmcsparrow/mcharbor/core/rbac"
)

// StackImports lists the loaded stack-import declarations of one subject type; in production it is
// plugincaps.Default.StackImporters, so the importer asks the registry and never names a plugin.
type StackImports func(subject string) []plugincaps.Capability

// PluginRoutes is the live plugin router: it serves plugin routes and names the plugin that serves
// each, so a declared route another plugin answers is never called under this declaration.
type PluginRoutes interface {
	ServeHTTP(w http.ResponseWriter, r *http.Request)
	OriginOf(method, path string) (string, bool)
}

// pluginImportTimeout bounds one import call: the plugin only records the stack, it starts nothing.
const pluginImportTimeout = 60 * time.Second

// maxPluginReply bounds what an import route may answer with; the reply is a reference and a name.
const maxPluginReply = 1 << 20

// reNamespace is a Kubernetes namespace name (an RFC 1123 label).
var reNamespace = regexp.MustCompile(`^[a-z0-9]([-a-z0-9]{0,61}[a-z0-9])?$`)

// isPluginStack reports whether an item is a stack the host cannot create itself.
func isPluginStack(it *storedItem) bool {
	return it.Kind == KindStack && (it.Meta.StackType == StackSwarm || it.Meta.StackType == StackKubernetes)
}

// importers returns the loaded providers of a stack type; nil-safe when nothing is wired.
func (s *Service) importers(stackType string) []plugincaps.Capability {
	if s.d.StackImports == nil {
		return nil
	}
	return s.d.StackImports(stackType)
}

// importer returns the chosen provider of an item, and false when it is not loaded now.
func (s *Service) importer(it *storedItem) (plugincaps.Capability, bool) {
	for _, c := range s.importers(it.Meta.StackType) {
		if c.Plugin == it.Choices.Provider && it.Choices.Provider != "" {
			return c, true
		}
	}
	return plugincaps.Capability{}, false
}

// providerViews lists the item's providers as the review shows them, each with whether the caller
// holds its import key at the item's target.
func (s *Service) providerViews(ctx context.Context, userID string, it *storedItem) ([]ImportProvider, error) {
	out := []ImportProvider{}
	for _, c := range s.importers(it.Meta.StackType) {
		perm := c.RoutePermissions["import"]
		ok := false
		if perm != "" {
			var err error
			if ok, err = s.can(ctx, userID, it.TargetEnvironmentID, rbac.Permission(perm)); err != nil {
				return nil, err
			}
		}
		out = append(out, ImportProvider{Plugin: c.Plugin, LabelKey: c.LabelKey, LabelNS: c.LabelNS, Permission: perm, Allowed: ok,
			NeedsTarget: plugincaps.StackImportNeedsTarget(c.SubjectType), TargetsPath: c.Routes["targets"],
			TargetsPermission: c.RoutePermissions["targets"]})
	}
	return out, nil
}

// pluginFindings are the blockers of a Swarm or Kubernetes stack: no plugin records its type, none
// is chosen, the chosen one is gone, or a Kubernetes stack has no cluster or a bad namespace.
func (s *Service) pluginFindings(it *storedItem) []Finding {
	var out []Finding
	providers := s.importers(it.Meta.StackType)
	switch _, chosen := s.importer(it); {
	case len(providers) == 0:
		return append(out, Finding{Code: "stack_import_unavailable", Severity: SeverityBlocking, Detail: it.Meta.StackType})
	case it.Choices.Provider == "":
		out = append(out, Finding{Code: "stack_import_no_provider", Severity: SeverityBlocking})
	case !chosen:
		out = append(out, Finding{Code: "stack_import_provider_missing", Severity: SeverityBlocking, Detail: it.Choices.Provider})
	}
	if strings.TrimSpace(it.ComposeText) == "" {
		return out
	}
	if it.Meta.StackType == StackKubernetes {
		if it.Choices.Cluster == "" {
			out = append(out, Finding{Code: "no_target_cluster", Severity: SeverityBlocking})
		}
		if !reNamespace.MatchString(it.Choices.Namespace) {
			out = append(out, Finding{Code: "invalid_namespace", Severity: SeverityBlocking, Detail: it.Choices.Namespace})
		}
		if strings.TrimSpace(it.EnvText) != "" {
			out = append(out, Finding{Code: "env_not_carried", Severity: SeverityWarning})
		}
	}
	return out
}

// pluginImportRequest is the body the host sends a stack-import route. Content is the stack file as
// read: a compose file for Swarm, the manifests for Kubernetes. Env is the stack's KEY=VALUE text
// (Swarm only), which the plugin keeps encrypted. Target is the cluster a Kubernetes stack is for.
type pluginImportRequest struct {
	Name      string `json:"name"`
	Content   string `json:"content"`
	Env       string `json:"env,omitempty"`
	Namespace string `json:"namespace,omitempty"`
	Target    string `json:"target,omitempty"`
	Origin    string `json:"origin"`
}

// pluginImportReply is what a stack-import route answers with: the reference of the stored stack.
type pluginImportReply struct {
	Ref  string `json:"ref"`
	Name string `json:"name"`
}

// errPluginRouteNotOwned refuses a declared import route that another plugin serves.
var errPluginRouteNotOwned = errors.New("the declared import route is served by another plugin")

// pluginRefused is an import route answering with a failure; Status and Code are the plugin's own.
type pluginRefused struct {
	Plugin  string
	Status  int
	Code    string
	Message string
}

// Error names the plugin and its message for the log and the redacted detail.
func (e *pluginRefused) Error() string {
	return fmt.Sprintf("%s refused the stack import (%d %s): %s", e.Plugin, e.Status, e.Code, e.Message)
}

// applyPluginStack records a Swarm or Kubernetes stack in the chosen plugin, stopped: it re-checks
// the plugin's own import key at the target, then calls the import route as the operator, so the
// plugin's gate judges the same person. Nothing is deployed or applied.
func (s *Service) applyPluginStack(ctx context.Context, userID string, sess Session, it *storedItem) (i18n.MsgCode, error) {
	provider, ok := s.importer(it)
	if !ok {
		return ErrImporterNoStackImporter, nil
	}
	perm := provider.RoutePermissions["import"]
	if perm == "" {
		return ErrImporterNoStackImporter, errors.New("the provider's import route names no key")
	}
	allowed, err := s.can(ctx, userID, it.TargetEnvironmentID, rbac.Permission(perm))
	if err != nil {
		return ErrImporterApplyFailed, err
	}
	if !allowed {
		return ErrImporterItemForbidden, nil
	}
	body := pluginImportRequest{Name: it.Name, Content: it.ComposeText, Origin: describeOrigin(sess, *it)}
	if it.Meta.StackType == StackKubernetes {
		body.Namespace, body.Target = it.Choices.Namespace, it.Choices.Cluster
	} else {
		body.Env = it.EnvText
	}
	var reply pluginImportReply
	if err := s.callImport(ctx, provider, it.TargetEnvironmentID, body, &reply); err != nil {
		var refused *pluginRefused
		if errors.As(err, &refused) && refused.Status == http.StatusForbidden {
			return ErrImporterItemForbidden, nil
		}
		return ErrImporterStackImportFailed, err
	}
	it.ResultStack = reply.Ref
	if it.ResultStack == "" {
		it.ResultStack = it.Name
	}
	it.ResultSecrets = []string{}
	return "", nil
}

// limitedReply is a ResponseWriter keeping at most maxPluginReply bytes of an import route's answer.
type limitedReply struct {
	header http.Header
	status int
	body   bytes.Buffer
	over   bool
}

func (l *limitedReply) Header() http.Header { return l.header }

func (l *limitedReply) WriteHeader(status int) {
	if l.status == 0 {
		l.status = status
	}
}

func (l *limitedReply) Write(p []byte) (int, error) {
	if l.status == 0 {
		l.status = http.StatusOK
	}
	if l.body.Len()+len(p) > maxPluginReply {
		l.over = true
		return len(p), nil
	}
	return l.body.Write(p)
}

// callImport serves the provider's import route in-process as the /api mount would: path relative
// to /api, the target environment as ?env=, and the operator from ctx as the authenticated user.
func (s *Service) callImport(ctx context.Context, provider plugincaps.Capability, envID string, body pluginImportRequest, into *pluginImportReply) error {
	if s.d.Plugins == nil {
		return errors.New("the plugin router is not wired")
	}
	user := auth.UserFromContext(ctx)
	if user == nil || user.ID == "" {
		return fmt.Errorf("%s: a stack import needs the operator who applies it", provider.Plugin)
	}
	path := provider.Routes["import"]
	rel := strings.TrimPrefix(path, "/api")
	switch origin, ok := s.d.Plugins.OriginOf(http.MethodPost, rel); {
	case !ok:
		return &pluginRefused{Plugin: provider.Plugin, Status: http.StatusNotFound, Message: "POST " + path + " is not mounted"}
	case origin != provider.Plugin:
		return fmt.Errorf("%s: %w (POST %s)", provider.Plugin, errPluginRouteNotOwned, path)
	}
	raw, err := json.Marshal(body)
	if err != nil {
		return fmt.Errorf("encoding the %s import: %w", provider.Plugin, err)
	}
	rctx := chi.NewRouteContext()
	rctx.RoutePath = rel
	cctx, cancel := context.WithTimeout(context.WithValue(ctx, auth.UserContextKey, user), pluginImportTimeout)
	defer cancel()
	q := url.Values{}
	q.Set("env", envID)
	req, err := http.NewRequestWithContext(context.WithValue(cctx, chi.RouteCtxKey, rctx), http.MethodPost, path+"?"+q.Encode(), bytes.NewReader(raw))
	if err != nil {
		return fmt.Errorf("building the %s import: %w", provider.Plugin, err)
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("Content-Type", "application/json")
	rec := &limitedReply{header: http.Header{}}
	s.d.Plugins.ServeHTTP(rec, req)
	if rec.status == 0 {
		rec.status = http.StatusOK
	}
	if rec.over {
		return fmt.Errorf("%s answered its import route with more than %d bytes", provider.Plugin, maxPluginReply)
	}
	var env struct {
		Success bool            `json:"success"`
		Data    json.RawMessage `json:"data"`
		Code    string          `json:"code"`
		Error   string          `json:"error"`
	}
	if jerr := json.Unmarshal(rec.body.Bytes(), &env); jerr != nil || rec.status >= http.StatusBadRequest || !env.Success {
		status := rec.status
		if status < http.StatusBadRequest {
			status = http.StatusBadGateway
		}
		return &pluginRefused{Plugin: provider.Plugin, Status: status, Code: env.Code, Message: env.Error}
	}
	if len(env.Data) == 0 || string(env.Data) == "null" {
		return nil
	}
	if err := json.Unmarshal(env.Data, into); err != nil {
		return fmt.Errorf("%s answered its import route with an unreadable body: %w", provider.Plugin, err)
	}
	return nil
}

// isComposeType reports whether a stack type is the host's own; folder sources leave it empty.
func isComposeType(stackType string) bool {
	return stackType == "" || stackType == StackCompose
}

// stagePluginDefaults preselects the only provider of a Swarm or Kubernetes stack and keeps its
// Portainer namespace; with no provider loaded the stack starts skipped, so an apply of every
// approved item is not blocked by a stack nothing can take.
func (s *Service) stagePluginDefaults(it *storedItem, namespace string) {
	providers := s.importers(it.Meta.StackType)
	if len(providers) == 1 {
		it.Choices.Provider = providers[0].Plugin
	}
	if len(providers) == 0 && it.Decision == DecisionApproved {
		it.Decision = DecisionSkipped
	}
	if it.Meta.StackType == StackKubernetes {
		if namespace == "" {
			namespace = "default"
		}
		it.Meta.Namespace = namespace
		it.Choices.Namespace = namespace
	}
}

// maxChoiceLen bounds a provider, cluster or namespace choice before it is stored.
const maxChoiceLen = 253

// applyPluginChoices writes a Swarm or Kubernetes stack's provider, cluster and namespace. A
// provider must be one the registry lists now for the stack's type; a cluster and a namespace
// only apply to a Kubernetes stack.
func (s *Service) applyPluginChoices(it *storedItem, upd ItemUpdate) error {
	if upd.Provider == nil && upd.Cluster == nil && upd.Namespace == nil {
		return nil
	}
	if !isPluginStack(it) {
		return fmt.Errorf("%w: only a Swarm or Kubernetes stack has a provider", ErrInvalidChoice)
	}
	if upd.Provider != nil {
		p := strings.TrimSpace(*upd.Provider)
		known := p == ""
		for _, c := range s.importers(it.Meta.StackType) {
			known = known || c.Plugin == p
		}
		if !known {
			return fmt.Errorf("%w: provider", ErrInvalidChoice)
		}
		it.Choices.Provider = p
	}
	if (upd.Cluster != nil || upd.Namespace != nil) && it.Meta.StackType != StackKubernetes {
		return fmt.Errorf("%w: only a Kubernetes stack has a cluster and a namespace", ErrInvalidChoice)
	}
	if upd.Cluster != nil {
		c := strings.TrimSpace(*upd.Cluster)
		if len(c) > maxChoiceLen || strings.ContainsAny(c, "/?#\r\n") {
			return fmt.Errorf("%w: cluster", ErrInvalidChoice)
		}
		it.Choices.Cluster = c
	}
	if upd.Namespace != nil {
		n := strings.TrimSpace(*upd.Namespace)
		if len(n) > maxChoiceLen {
			return fmt.Errorf("%w: namespace", ErrInvalidChoice)
		}
		it.Choices.Namespace = n
	}
	return nil
}
