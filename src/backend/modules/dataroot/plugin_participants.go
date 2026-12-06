// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package dataroot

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
	dr "github.com/therealmcsparrow/mcharbor/core/contracts/dataroot"
	"github.com/therealmcsparrow/mcharbor/core/plugincaps"
)

// PluginKindPrefix starts the workload kind of every plugin participant, followed by the slug the
// plugin's manifest declares; the host never names a slug itself, it only reads the registry.
const PluginKindPrefix = "plugin:"

// States a delegate participant's status route answers with. Pending means it has no record of
// the apply (it never arrived, or the plugin restarted before keeping it), so the host applies again.
const (
	DelegatePending = "pending"
	DelegateRunning = "running"
	DelegateDone    = "done"
	DelegateFailed  = "failed"
)

// ItemReasonDelegateFailed ends a delegate participant's item whose own mover refused or failed.
const ItemReasonDelegateFailed = "delegate_failed"

// Reasons a plugin participant is listed as unavailable on a plan.
const (
	ReasonParticipantForbidden   = "participant_forbidden"
	ReasonParticipantUnavailable = "participant_unavailable"
)

// maxPluginResponse bounds what one participant route may answer with.
const maxPluginResponse = 4 << 20

// Deadlines of one in-process participant call: a read (list, health, status) and an action (stop,
// start, repoint, apply). Variables so a test can shorten them.
var (
	pluginReadTimeout   = 30 * time.Second
	pluginActionTimeout = 5 * time.Minute
)

// pluginListWindow is how long past its delete time an old copy may wait for a plugin that cannot
// be listed (G5) before it is kept, so a requester without the plugin's key cannot hold it forever.
const pluginListWindow = 24 * time.Hour

// Retries of a delegate route that answers 404, 503 or not at all, which is what a plugin being
// updated mid-move looks like: backoff from the first to the second delay, given up after the window.
const (
	delegateRetryMin     = 5 * time.Second
	delegateRetryMax     = time.Minute
	delegateTransientFor = 10 * time.Minute
)

// reMessageKey is a delegate status message the sheet may translate: a plain dotted key, which can
// only resolve in the plugin's own namespace because it carries no "ns:" part.
var reMessageKey = regexp.MustCompile(`^[A-Za-z0-9_]+(\.[A-Za-z0-9_]+)*$`)

// pluginRouteServer is the live plugin router, which serves only plugin routes and names the
// plugin each one belongs to.
type pluginRouteServer interface {
	ServeHTTP(w http.ResponseWriter, r *http.Request)
	OriginOf(method, path string) (string, bool)
}

// pluginParticipants reaches every loaded plugin that declares a data-root-participant. It reads
// the registry on every call, so a plugin installed or removed mid-session is seen at once.
type pluginParticipants struct {
	routes pluginRouteServer
	decls  func() []plugincaps.Capability
}

func newPluginParticipants(routes pluginRouteServer, decls func() []plugincaps.Capability) *pluginParticipants {
	return &pluginParticipants{routes: routes, decls: decls}
}

func (pp *pluginParticipants) of(mode string) []plugincaps.Capability {
	if pp == nil || pp.decls == nil {
		return nil
	}
	var out []plugincaps.Capability
	for _, d := range pp.decls() {
		if d.Mode == mode && d.Plugin != "" {
			out = append(out, d)
		}
	}
	return out
}

// lifecycle returns one dr.Participant per lifecycle plugin; the engine drives them like stacks.
func (pp *pluginParticipants) lifecycle() []dr.Participant {
	var out []dr.Participant
	for _, d := range pp.of(plugincaps.DataRootModeLifecycle) {
		out = append(out, &pluginParticipant{decl: d, routes: pp.routes})
	}
	return out
}

// delegate returns the delegate plugin whose workload kind is kind.
func (pp *pluginParticipants) delegate(kind string) (*pluginDelegate, bool) {
	for _, d := range pp.of(plugincaps.DataRootModeDelegate) {
		if PluginKindPrefix+d.Plugin == kind {
			return &pluginDelegate{decl: d, routes: pp.routes}, true
		}
	}
	return nil, false
}

// decl returns the declaration behind a plugin workload kind, in either mode.
func (pp *pluginParticipants) decl(kind string) (plugincaps.Capability, bool) {
	if pp == nil || pp.decls == nil {
		return plugincaps.Capability{}, false
	}
	for _, d := range pp.decls() {
		if PluginKindPrefix+d.Plugin == kind {
			return d, true
		}
	}
	return plugincaps.Capability{}, false
}

// errNoRequester refuses a participant call that carries nobody: the plugin's gate must judge a
// person, and the host never calls a plugin as itself.
var errNoRequester = errors.New("a data-root participant call needs the move's requester")

// errRouteNotOwned refuses a declared participant route another plugin serves: the host would
// otherwise drive that plugin's handler under this plugin's declaration.
var errRouteNotOwned = errors.New("the declared data-root route is served by another plugin")

// errPluginTimeout is a participant route that did not answer within its deadline.
var errPluginTimeout = errors.New("the data-root route did not answer in time")

// errRequesterInactive pauses a move whose requester is gone, disabled or no longer holds
// data_root.move: nothing is done in their name until an admin restores or ends it.
var errRequesterInactive = errors.New("the move's requester is no longer active or no longer holds data_root.move")

// pluginRefusal is a plugin route that answered with a failure; Status is its HTTP status.
type pluginRefusal struct {
	Plugin string
	Status int
	Detail string
}

func (e *pluginRefusal) Error() string {
	return fmt.Sprintf("%s refused its data-root route (%d): %s", e.Plugin, e.Status, e.Detail)
}

// pluginEnvelope is the envelope every plugin route answers with.
type pluginEnvelope struct {
	Success bool            `json:"success"`
	Data    json.RawMessage `json:"data"`
	Code    string          `json:"code"`
	Error   string          `json:"error"`
}

// boundedResponse is an in-memory response that stops keeping bytes past maxPluginResponse.
type boundedResponse struct {
	header   http.Header
	status   int
	body     bytes.Buffer
	overflow bool
}

func (b *boundedResponse) Header() http.Header { return b.header }

func (b *boundedResponse) WriteHeader(status int) {
	if b.status == 0 {
		b.status = status
	}
}

func (b *boundedResponse) Write(p []byte) (int, error) {
	if b.status == 0 {
		b.status = http.StatusOK
	}
	if b.body.Len()+len(p) > maxPluginResponse {
		b.overflow = true
		return len(p), nil
	}
	return b.body.Write(p)
}

// pluginCallTimeout is the deadline of one participant call by its method.
func pluginCallTimeout(method string) time.Duration {
	if method == http.MethodGet {
		return pluginReadTimeout
	}
	return pluginActionTimeout
}

// transientPluginError is a failure a plugin being reloaded answers with for a moment: its route
// is not mounted (404), it is unavailable (503), or it did not answer in time.
func transientPluginError(err error) bool {
	if errors.Is(err, errPluginTimeout) {
		return true
	}
	var refused *pluginRefusal
	return errors.As(err, &refused) && (refused.Status == http.StatusNotFound || refused.Status == http.StatusServiceUnavailable)
}

// serveBounded runs the route on its own goroutine so a handler that ignores its context cannot
// hold the move: the call returns at the deadline and whatever the handler writes later is dropped.
func serveBounded(ctx context.Context, routes pluginRouteServer, rec *boundedResponse, req *http.Request) error {
	done := make(chan struct{})
	go func() { // goroutine lifecycle: ends when the plugin's handler returns; nothing reads rec after a timeout
		defer close(done)
		defer func() {
			if p := recover(); p != nil {
				rec.status, rec.overflow = http.StatusInternalServerError, false
				rec.body.Reset()
			}
		}()
		routes.ServeHTTP(rec, req)
	}()
	select {
	case <-done:
		return nil
	case <-req.Context().Done():
		if err := ctx.Err(); err != nil {
			return err
		}
		return errPluginTimeout
	}
}

// callPlugin serves one participant route the way the /api mount hands it to the plugin router:
// route path relative to /api, the environment as ?env=, and the requester from ctx as the
// authenticated user, so the plugin's own permission middleware judges the call. The route must
// be served by the declaring plugin and answer within its deadline.
func callPlugin(ctx context.Context, routes pluginRouteServer, decl plugincaps.Capability, method, path, envID string, query url.Values, body, into any) error {
	if routes == nil {
		return fmt.Errorf("%s: the plugin router is not wired", decl.Plugin)
	}
	if path == "" {
		return fmt.Errorf("%s: no %s route declared", decl.Plugin, method)
	}
	user := auth.UserFromContext(ctx)
	if user == nil || user.ID == "" {
		return fmt.Errorf("%s: %w", decl.Plugin, errNoRequester)
	}
	rel := strings.TrimPrefix(path, "/api")
	switch origin, ok := routes.OriginOf(method, rel); {
	case !ok:
		return &pluginRefusal{Plugin: decl.Plugin, Status: http.StatusNotFound, Detail: method + " " + path + " is not mounted"}
	case origin != decl.Plugin:
		return fmt.Errorf("%s: %w (%s %s)", decl.Plugin, errRouteNotOwned, method, path)
	}
	q := url.Values{}
	for k, v := range query {
		q[k] = v
	}
	q.Set("env", envID)
	var raw []byte
	if body != nil {
		var err error
		if raw, err = json.Marshal(body); err != nil {
			return fmt.Errorf("encoding the %s request: %w", decl.Plugin, err)
		}
	}
	rctx := chi.NewRouteContext()
	rctx.RoutePath = rel
	cctx, cancel := context.WithTimeout(ctx, pluginCallTimeout(method))
	defer cancel()
	req, err := http.NewRequestWithContext(context.WithValue(cctx, chi.RouteCtxKey, rctx), method, path+"?"+q.Encode(), bytes.NewReader(raw))
	if err != nil {
		return fmt.Errorf("building the %s request: %w", decl.Plugin, err)
	}
	req.Header.Set("Accept", "application/json")
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	rec := &boundedResponse{header: http.Header{}}
	if err := serveBounded(ctx, routes, rec, req); err != nil {
		return fmt.Errorf("%s %s %s: %w", decl.Plugin, method, path, err)
	}
	if rec.status == 0 {
		rec.status = http.StatusOK
	}
	if rec.overflow {
		return fmt.Errorf("%s answered its data-root route with more than %d bytes", decl.Plugin, maxPluginResponse)
	}
	var env pluginEnvelope
	if jerr := json.Unmarshal(rec.body.Bytes(), &env); jerr != nil || rec.status >= http.StatusBadRequest || !env.Success {
		detail := strings.TrimSpace(env.Code + " " + env.Error)
		if detail == "" {
			detail = strings.TrimSpace(rec.body.String())
		}
		return &pluginRefusal{Plugin: decl.Plugin, Status: rec.status, Detail: detail}
	}
	if into == nil || len(env.Data) == 0 || string(env.Data) == "null" {
		return nil
	}
	if err := json.Unmarshal(env.Data, into); err != nil {
		return fmt.Errorf("%s answered its data-root route with an unreadable body: %w", decl.Plugin, err)
	}
	return nil
}

// pluginWorkload is one entry of a lifecycle plugin's list route.
type pluginWorkload struct {
	Ref     string   `json:"ref"`
	Name    string   `json:"name"`
	Paths   []string `json:"paths"`
	Movable bool     `json:"movable"`
	Reason  string   `json:"reason,omitempty"`
}

// pluginWorkloadBody is the body of stop, start and repoint; the prefixes are set on repoint only.
type pluginWorkloadBody struct {
	Ref       string   `json:"ref"`
	Name      string   `json:"name"`
	Paths     []string `json:"paths"`
	OldPrefix string   `json:"oldPrefix,omitempty"`
	NewPrefix string   `json:"newPrefix,omitempty"`
}

// pluginParticipant is a lifecycle plugin as a dr.Participant: the engine stops, copies, repoints
// and restarts its workloads exactly as it does a stack's, through the plugin's own routes.
type pluginParticipant struct {
	decl   plugincaps.Capability
	routes pluginRouteServer
}

func (p *pluginParticipant) Kind() string { return PluginKindPrefix + p.decl.Plugin }

func (p *pluginParticipant) route(name string) string { return p.decl.Routes[name] }

// List stamps every workload with this participant's kind, whatever the plugin said, so the engine
// always finds its way back to the plugin that listed it.
func (p *pluginParticipant) List(ctx context.Context, envID, root string) ([]dr.Workload, error) {
	var listed []pluginWorkload
	if err := callPlugin(ctx, p.routes, p.decl, http.MethodGet, p.route("list"), envID, url.Values{"root": {root}}, nil, &listed); err != nil {
		return nil, err
	}
	out := make([]dr.Workload, 0, len(listed))
	for _, w := range listed {
		if w.Ref == "" {
			continue
		}
		out = append(out, dr.Workload{Kind: p.Kind(), Ref: w.Ref, Name: w.Name, Paths: w.Paths, Movable: w.Movable, Reason: w.Reason})
	}
	return out, nil
}

func bodyOf(w dr.Workload) pluginWorkloadBody {
	return pluginWorkloadBody{Ref: w.Ref, Name: w.Name, Paths: w.Paths}
}

func (p *pluginParticipant) Stop(ctx context.Context, envID string, w dr.Workload) error {
	return callPlugin(ctx, p.routes, p.decl, http.MethodPost, p.route("stop"), envID, nil, bodyOf(w), nil)
}

func (p *pluginParticipant) Start(ctx context.Context, envID string, w dr.Workload) error {
	return callPlugin(ctx, p.routes, p.decl, http.MethodPost, p.route("start"), envID, nil, bodyOf(w), nil)
}

func (p *pluginParticipant) Repoint(ctx context.Context, envID string, w dr.Workload, oldPrefix, newPrefix string) error {
	b := bodyOf(w)
	b.OldPrefix, b.NewPrefix = oldPrefix, newPrefix
	return callPlugin(ctx, p.routes, p.decl, http.MethodPost, p.route("repoint"), envID, nil, b, nil)
}

func (p *pluginParticipant) Healthy(ctx context.Context, envID string, w dr.Workload) (bool, error) {
	var answer struct {
		Healthy bool `json:"healthy"`
	}
	err := callPlugin(ctx, p.routes, p.decl, http.MethodGet, p.route("health"), envID, url.Values{"ref": {w.Ref}}, nil, &answer)
	return answer.Healthy, err
}

// delegateApply is the body of a delegate participant's apply route.
type delegateApply struct {
	MoveID   string `json:"moveId"`
	ItemID   string `json:"itemId"`
	FromRoot string `json:"fromRoot"`
	ToRoot   string `json:"toRoot"`
}

// DelegateStatus is a delegate participant's status answer, kept on the move item for the sheet.
// Message is kept only when it is a plain key, so it resolves in the plugin's own namespace alone.
type DelegateStatus struct {
	State    string `json:"state"`
	Message  string `json:"message,omitempty"`
	Progress int    `json:"progress,omitempty"`
	// said is the message as the plugin sent it, the redacted cause of a failed item; never shown as a key.
	said string
}

// pluginDelegate is a delegate plugin: it moves its own data, and the host only starts it and
// reads how it is going.
type pluginDelegate struct {
	decl   plugincaps.Capability
	routes pluginRouteServer
}

func (d *pluginDelegate) apply(ctx context.Context, envID string, body delegateApply) error {
	return callPlugin(ctx, d.routes, d.decl, http.MethodPost, d.decl.Routes["apply"], envID, nil, body, nil)
}

func (d *pluginDelegate) status(ctx context.Context, envID, moveID, itemID string) (DelegateStatus, error) {
	var st DelegateStatus
	err := callPlugin(ctx, d.routes, d.decl, http.MethodGet, d.decl.Routes["status"], envID, url.Values{"moveId": {moveID}, "itemId": {itemID}}, nil, &st)
	st.said = st.Message
	if !reMessageKey.MatchString(st.Message) {
		st.Message = ""
	}
	return st, err
}

// allParticipants is the host's own participants followed by every lifecycle plugin's.
func (s *Service) allParticipants() []dr.Participant {
	return append(append([]dr.Participant{}, s.participants...), s.plugins.lifecycle()...)
}

// isDelegateItem reports whether it is a delegate plugin's item: a plugin kind with no folder,
// which stays recognisable after the plugin is gone.
func isDelegateItem(it MoveItem) bool {
	return strings.HasPrefix(it.Kind, PluginKindPrefix) && it.OldPath == "" && it.NewPath == ""
}

// delegateItems lists one movable plan item per usable delegate plugin; the host copies nothing for
// it. A delegate that declares no apply or status route cannot move anything and is returned as unavailable.
func (s *Service) delegateItems() ([]PlannedWorkload, []UnavailableParticipant) {
	var out []PlannedWorkload
	var missing []UnavailableParticipant
	for _, d := range s.plugins.of(plugincaps.DataRootModeDelegate) {
		if d.Routes["apply"] == "" || d.Routes["status"] == "" {
			missing = append(missing, UnavailableParticipant{Kind: PluginKindPrefix + d.Plugin, Reason: ReasonParticipantUnavailable, LabelNS: d.LabelNS, LabelKey: d.LabelKey})
			continue
		}
		out = append(out, PlannedWorkload{
			Kind: PluginKindPrefix + d.Plugin, Ref: d.Plugin, Name: d.Plugin, Paths: []string{}, Skipped: []string{},
			Warnings: []Check{}, Movable: true, Delegate: true, LabelNS: d.LabelNS, LabelKey: d.LabelKey,
		})
	}
	return out, missing
}

// listPlugins lists every lifecycle plugin's workloads. A plugin that cannot answer (the requester
// lacks its key, it errors or times out) is returned as unavailable instead of failing the plan,
// because one broken plugin must not stop the operator moving everything else.
func (s *Service) listPlugins(ctx context.Context, envID, root string) ([]dr.Workload, []UnavailableParticipant) {
	out := []dr.Workload{}
	unavailable := []UnavailableParticipant{}
	for _, p := range s.plugins.lifecycle() {
		ws, err := p.List(ctx, envID, root)
		if err != nil {
			s.logger.Warn("dataroot: a plugin participant could not list its workloads", "env", envID, "kind", p.Kind(), "error", err)
			u := UnavailableParticipant{Kind: p.Kind(), Reason: unavailableReason(err)}
			if d, ok := s.plugins.decl(p.Kind()); ok {
				u.LabelNS, u.LabelKey = d.LabelNS, d.LabelKey
			}
			unavailable = append(unavailable, u)
			continue
		}
		out = append(out, ws...)
	}
	return out, unavailable
}

// unavailableReason is participant_forbidden when the plugin's own gate refused the requester, and
// participant_unavailable for every other failure.
func unavailableReason(err error) string {
	var refused *pluginRefusal
	if errors.As(err, &refused) && (refused.Status == http.StatusForbidden || refused.Status == http.StatusUnauthorized) {
		return ReasonParticipantForbidden
	}
	return ReasonParticipantUnavailable
}

// labelPluginItems gives every plugin workload in items its plugin's label, for the sheet.
func (s *Service) labelPluginItems(items []PlannedWorkload) {
	for i := range items {
		if !strings.HasPrefix(items[i].Kind, PluginKindPrefix) {
			continue
		}
		if d, ok := s.plugins.decl(items[i].Kind); ok {
			items[i].LabelNS, items[i].LabelKey = d.LabelNS, d.LabelKey
		}
	}
}

// delegatedSlugs names the delegate plugins among the ticked plan items, for Changed.Delegated.
func delegatedSlugs(items []PlannedWorkload) []string {
	var out []string
	for _, it := range items {
		if it.Ticked && it.Delegate {
			out = append(out, strings.TrimPrefix(it.Kind, PluginKindPrefix))
		}
	}
	return out
}

// asRequester makes ctx carry the move's requester, whoever triggered this drive or sweep: a
// plugin participant is always judged as the person who started the move. It refuses with
// errRequesterInactive when that account is gone, disabled or lost data_root.move.
func (s *Service) asRequester(ctx context.Context, m Move) (context.Context, error) {
	if err := s.requesterActive(ctx, m); err != nil {
		return ctx, err
	}
	return context.WithValue(ctx, auth.UserContextKey, &auth.User{ID: m.RequestedBy}), nil
}

// requesterActive re-checks the move's requester; an unwired check fails closed, and a check that
// could not run is returned as is so the move is retried rather than marked paused.
func (s *Service) requesterActive(ctx context.Context, m Move) error {
	if s.requesterOK == nil || m.RequestedBy == "" {
		return errRequesterInactive
	}
	ok, err := s.requesterOK(ctx, m.RequestedBy)
	if err != nil {
		return fmt.Errorf("checking the move's requester: %w", err)
	}
	if !ok {
		return errRequesterInactive
	}
	return nil
}

// pluginInUse is G5 for plugin workloads: Docker cannot see them, so a lifecycle plugin that
// still lists a path inside the old copy keeps it.
func (e *Engine) pluginInUse(ctx context.Context, m Move, it MoveItem) (string, error, error) {
	for _, p := range e.svc.plugins.lifecycle() {
		ws, err := p.List(ctx, m.EnvironmentID, m.FromRoot)
		if err != nil {
			if at, perr := time.Parse(time.RFC3339, it.DeleteAfter); perr == nil && !e.now().Before(at.Add(pluginListWindow)) {
				return unavailableReason(err), err, nil
			}
			return "", nil, err
		}
		for _, w := range ws {
			for _, path := range w.Paths {
				if path == it.OldPath || under(path, it.OldPath) {
					return ItemReasonInUse, fmt.Errorf("%s %s uses %s", w.Kind, w.Ref, it.OldPath), nil
				}
			}
		}
	}
	return "", nil, nil
}

// runDelegate drives a delegate plugin's item: pending applies, switching polls status until the
// plugin's own mover ends. A refusal ends the item failed; a 404, 503 or timeout (a plugin being
// reloaded) is retried with backoff and fails the item only after delegateTransientFor; any other
// status that cannot be read pauses the drive, because the plugin's mover may still be running.
func (e *Engine) runDelegate(ctx context.Context, m Move, it MoveItem) error {
	d, ok := e.svc.plugins.delegate(it.Kind)
	if !ok {
		if it.Phase == ItemPending {
			_, err := e.finish(ctx, it, ItemFailed, ItemReasonParticipantMissing, nil)
			return err
		}
		return fmt.Errorf("delegate %s is not loaded; its move waits for it", it.Kind)
	}
	body := delegateApply{MoveID: m.ID, ItemID: it.ID, FromRoot: m.FromRoot, ToRoot: m.ToRoot}
	var retry transientRun
	var err error
	if it.Phase == ItemPending {
		if it, err = e.svc.moves.SetItemPhase(ctx, it.ID, ItemPending, ItemSwitching, nil); err != nil {
			return err
		}
		for {
			aerr := d.apply(ctx, m.EnvironmentID, body)
			if aerr == nil {
				break
			}
			if done, rerr := e.retryOrFail(ctx, &retry, it, aerr); done {
				return rerr
			}
		}
		retry = transientRun{}
	}
	for {
		st, serr := d.status(ctx, m.EnvironmentID, m.ID, it.ID)
		var refused *pluginRefusal
		switch {
		case serr != nil && transientPluginError(serr):
			if done, rerr := e.retryOrFail(ctx, &retry, it, serr); done {
				return rerr
			}
			continue
		case errors.As(serr, &refused) && refused.Status >= http.StatusBadRequest && refused.Status < http.StatusInternalServerError:
			_, ferr := e.finish(ctx, it, ItemFailed, ItemReasonDelegateFailed, serr)
			return ferr
		case serr != nil:
			return fmt.Errorf("reading %s's move status: %w", it.Kind, serr)
		}
		retry = transientRun{}
		if it, err = e.recordDelegate(ctx, it, st); err != nil {
			return err
		}
		switch st.State {
		case DelegateDone:
			_, err := e.svc.moves.SetItemPhase(ctx, it.ID, ItemSwitching, ItemDone, nil)
			return err
		case DelegateFailed:
			_, ferr := e.finish(ctx, it, ItemFailed, ItemReasonDelegateFailed, errors.New(st.said))
			return ferr
		case DelegatePending, "":
			if aerr := d.apply(ctx, m.EnvironmentID, body); aerr != nil {
				if done, rerr := e.retryOrFail(ctx, &retry, it, aerr); done {
					return rerr
				}
				continue
			}
		}
		if err := e.sleep(ctx, e.sampleEvery); err != nil {
			return err
		}
	}
}

// transientRun tracks one unbroken run of transient delegate failures.
type transientRun struct {
	since   time.Time
	backoff time.Duration
}

// retryOrFail handles a failed delegate call: a transient one waits its backoff and reports
// done=false, unless the run outlasted delegateTransientFor; anything else, or an expired run,
// ends the item failed. done=true returns the error the drive should return.
func (e *Engine) retryOrFail(ctx context.Context, r *transientRun, it MoveItem, cause error) (bool, error) {
	if transientPluginError(cause) {
		now := e.now()
		if r.since.IsZero() {
			r.since, r.backoff = now, delegateRetryMin
		}
		if now.Sub(r.since) < delegateTransientFor {
			if err := e.sleep(ctx, r.backoff); err != nil {
				return true, err
			}
			r.backoff = min(r.backoff*2, delegateRetryMax)
			return false, nil
		}
	}
	_, ferr := e.finish(ctx, it, ItemFailed, ItemReasonDelegateFailed, cause)
	return true, ferr
}

// recordDelegate keeps the plugin's last status on the item, where the move sheet reads it.
func (e *Engine) recordDelegate(ctx context.Context, it MoveItem, st DelegateStatus) (MoveItem, error) {
	raw, err := json.Marshal(copyNotes{Delegate: &st})
	if err != nil {
		return it, fmt.Errorf("encoding a delegate status: %w", err)
	}
	if string(raw) == it.CopyNotes {
		return it, nil
	}
	return e.svc.moves.SetItemPhase(ctx, it.ID, it.Phase, it.Phase, func(x *MoveItem) { x.CopyNotes = string(raw) })
}
