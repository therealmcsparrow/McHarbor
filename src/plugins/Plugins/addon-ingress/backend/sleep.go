// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package main

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"github.com/therealmcsparrow/mcharbor-addons/plugins/addon-ingress/backend/internal/i18n"
	"github.com/therealmcsparrow/mcharbor-addons/plugins/addon-ingress/backend/internal/response"
)

// ErrInvalidWake is returned for a wake URL or token that could not be written into a Caddyfile safely.
var ErrInvalidWake = errors.New("ingress: invalid wake address or token")

// ErrNoSleepRoutes is returned when no route of the environment fronts a container of the project.
var ErrNoSleepRoutes = errors.New("ingress: no route fronts that compose project")

// ErrSleepUnsupported is returned when the engine cannot tell which compose project a container belongs to.
var ErrSleepUnsupported = errors.New("ingress: this engine cannot read compose projects")

var (
	wakeTokenRe    = regexp.MustCompile(`^[A-Za-z0-9_-]{32,128}$`)
	wakeFileNameRe = regexp.MustCompile(`^[A-Za-z0-9_-]{1,64}$`)
	wakeHostRe     = regexp.MustCompile(`^[A-Za-z0-9]([A-Za-z0-9_.-]{0,252})$`)
	wakePathRe     = regexp.MustCompile(`^/[A-Za-z0-9._~/-]{0,199}$`)
)

// projectEngine is the optional engine surface that maps every container name of an environment to
// the compose project it belongs to, stopped containers included: a sleeping stack's containers are stopped.
type projectEngine interface {
	ContainerProjects(ctx context.Context, envID string) (map[string]string, error)
}

// SleepRequest parks the routes of a compose project behind the host's wake handler, or gives them back
// with Release. WakeURL is where the proxy asks the host to wake the project and Token the bearer value
// it sends there; the host chooses both and rotates the token every time the project goes to sleep.
type SleepRequest struct {
	Project string `json:"project"`
	WakeURL string `json:"wakeUrl"`
	Token   string `json:"token"`
	Release bool   `json:"release"`
	// Probe changes nothing: it asks whether every parked route of the project answers on its target.
	Probe bool `json:"probe"`
	// Members changes nothing and needs no project: it lists who is on the wake network now.
	Members bool `json:"members"`
}

// ErrWakeNetworkJoined refuses to park a project one of whose containers sits on the wake network, which
// it can only have joined by declaring that network itself: the network is for the proxy and the wake host.
var ErrWakeNetworkJoined = errors.New("ingress: a container of that compose project is on the wake network")

// members answers the wake network's current members, so the host judges its own address there from
// what Docker reports now and never from an address it remembered.
func (s *Service) members(ctx context.Context, envID string) (SleepResult, error) {
	res := SleepResult{Hosts: []string{}, Wake: []WakeEndpoint{}}
	eng, ok := s.eng.(wakeNetEngine)
	if !ok {
		return res, nil
	}
	m, err := eng.WakeMembers(ctx, envID)
	if err != nil {
		return res, err
	}
	res.Wake = m
	return res, nil
}

func (s *Service) refuseJoinedProject(ctx context.Context, envID, project string) error {
	eng, ok := s.eng.(wakeNetEngine)
	if !ok {
		return nil
	}
	m, err := eng.WakeMembers(ctx, envID)
	if err != nil {
		return err
	}
	for _, w := range m {
		if w.Project == project {
			return ErrWakeNetworkJoined
		}
	}
	return nil
}

// SleepResult says how many routes were parked or given back and the hostnames they serve. A park also
// names where the wake host sits on the wake network; a probe says whether the targets answer yet.
type SleepResult struct {
	Routes  int            `json:"routes"`
	Hosts   []string       `json:"hosts"`
	Wake    []WakeEndpoint `json:"wake,omitempty"`
	Ready   bool           `json:"ready"`
	Pending []string       `json:"pending,omitempty"`
	// Unsupported says the controller cannot probe (no nc), so Ready on a probe says nothing.
	Unsupported bool `json:"unsupported,omitempty"`
}

// splitWakeURL validates a wake URL and splits it into the proxy upstream (scheme://host[:port]) and the
// path the proxy asks. Everything outside a strict shape is refused, because both halves are written
// into the Caddyfile verbatim.
func splitWakeURL(raw string) (upstream, path string, err error) {
	if raw == "" || strings.ContainsAny(raw, " \t\r\n{}\"'\\#?@") {
		return "", "", ErrInvalidWake
	}
	u, perr := url.Parse(raw)
	if perr != nil || (u.Scheme != "http" && u.Scheme != "https") || u.User != nil || u.RawQuery != "" || u.Fragment != "" || u.Opaque != "" {
		return "", "", ErrInvalidWake
	}
	host := u.Hostname()
	if !wakeHostRe.MatchString(host) {
		return "", "", ErrInvalidWake
	}
	if p := u.Port(); p != "" {
		n, aerr := strconv.Atoi(p)
		if aerr != nil || n < 1 || n > 65535 {
			return "", "", ErrInvalidWake
		}
	}
	if !wakePathRe.MatchString(u.Path) || strings.Contains(u.Path, "..") || strings.Contains(u.Path, "//") {
		return "", "", ErrInvalidWake
	}
	return u.Scheme + "://" + u.Host, u.Path, nil
}

// ValidWake accepts a wake URL and token that can be rendered into a forward_auth block.
func ValidWake(wakeURL, token string) error {
	if !wakeTokenRe.MatchString(token) {
		return ErrInvalidWake
	}
	_, _, err := splitWakeURL(wakeURL)
	return err
}

// routeProject returns the compose project a route's target belongs to: the project a service alias
// names, or the project label of the container it names.
func routeProject(target string, projects map[string]string) string {
	if isServiceAlias(target) {
		if p, _, ok := splitAlias(target); ok {
			return p
		}
		return ""
	}
	return projects[target]
}

func (s *Service) containerProjects(ctx context.Context, envID string) (map[string]string, error) {
	eng, ok := s.eng.(projectEngine)
	if !ok {
		return nil, ErrSleepUnsupported
	}
	return eng.ContainerProjects(ctx, envID)
}

// Sleep parks or releases the routes of one compose project. Parking keeps each route's upstream and
// puts a forward_auth to the wake handler in front of it, so a request the handler lets through goes
// straight to the started stack. A config the proxy rejects restores the routes it changed.
func (s *Service) Sleep(ctx context.Context, envID string, in SleepRequest) (SleepResult, error) {
	res := SleepResult{Hosts: []string{}}
	if in.Members {
		return s.members(ctx, envID)
	}
	if !composeNameRe.MatchString(in.Project) {
		return res, ErrInvalidService
	}
	if !in.Release && !in.Probe {
		if err := ValidWake(in.WakeURL, in.Token); err != nil {
			return res, err
		}
	}
	c, err := s.st.controller(ctx, envID)
	if err != nil {
		return res, err
	}
	if c == nil {
		return res, ErrNotInstalled
	}
	routes, err := s.st.routes(ctx, envID)
	if err != nil {
		return res, err
	}
	if in.Probe {
		return s.probe(ctx, envID, in.Project, routes)
	}
	var projects map[string]string
	if !in.Release {
		if projects, err = s.containerProjects(ctx, envID); err != nil {
			return res, err
		}
		if err := s.refuseJoinedProject(ctx, envID, in.Project); err != nil {
			return res, err
		}
	}
	var changed []Route
	for _, r := range routes {
		prev := r
		switch {
		case in.Release && r.SleepProject == in.Project:
			r.SleepProject, r.WakeURL, r.WakeToken = "", "", ""
		case !in.Release && routeProject(r.Target, projects) == in.Project:
			r.SleepProject, r.WakeURL, r.WakeToken = in.Project, in.WakeURL, in.Token
		default:
			continue
		}
		r.UpdatedAt = now()
		if err := s.st.updateRoute(ctx, r); err != nil {
			return res, errors.Join(err, s.restoreRoutes(ctx, changed))
		}
		changed = append(changed, prev)
		if !containsString(res.Hosts, r.Host) {
			res.Hosts = append(res.Hosts, r.Host)
		}
	}
	res.Routes = len(changed)
	sort.Strings(res.Hosts)
	if len(changed) == 0 {
		if in.Release {
			return res, nil
		}
		return res, ErrNoSleepRoutes
	}
	if err := s.reapply(ctx, envID); err != nil {
		return SleepResult{Hosts: []string{}}, errors.Join(err, s.restoreRoutes(ctx, changed))
	}
	if !in.Release {
		// reapply joined the wake host already; asking again (idempotent) returns where it sits.
		parked, err := s.st.routes(ctx, envID)
		if err == nil {
			eps, _ := s.joinWake(ctx, envID, parked)
			for _, ep := range eps {
				res.Wake = append(res.Wake, ep)
			}
		}
	}
	return res, nil
}

// joinWake puts the controller and the wake host of every parked route on the wake network when the
// host names a container of the environment. It never joins the wake host to the ingress network: that
// network carries every routed workload, and they must not reach McHarbor. A wake host that is a DNS name
// or an address outside Docker is left alone. A failure is returned keyed by the target of each route that
// needs the host, so the route shows the reason.
func (s *Service) joinWake(ctx context.Context, envID string, routes []Route) (map[string]WakeEndpoint, map[string]string) {
	eps, failed := map[string]WakeEndpoint{}, map[string]string{}
	byHost := map[string][]string{}
	for _, r := range routes {
		if r.SleepProject == "" {
			continue
		}
		u, err := url.Parse(r.WakeURL)
		if err != nil || u.Hostname() == "" {
			continue
		}
		byHost[u.Hostname()] = append(byHost[u.Hostname()], r.Target)
	}
	if len(byHost) == 0 {
		return eps, failed
	}
	eng, ok := s.eng.(wakeNetEngine)
	if !ok {
		return eps, failed
	}
	ids, err := s.eng.ContainerIDs(ctx, envID)
	if err != nil {
		return eps, failed
	}
	for host, targets := range byHost {
		if ids[host] == "" {
			continue
		}
		ep, err := eng.JoinWakeNetwork(ctx, envID, host)
		if err != nil {
			for _, t := range targets {
				failed[t] = err.Error()
			}
			continue
		}
		eps[host] = ep
	}
	return eps, failed
}

// probe reports whether every parked route of a project answers on its target, as the proxy sees it. A
// controller that cannot probe leaves readiness to the host, which reads the containers' health itself.
func (s *Service) probe(ctx context.Context, envID, project string, routes []Route) (SleepResult, error) {
	res := SleepResult{Hosts: []string{}, Pending: []string{}, Ready: true}
	eng, ok := s.eng.(probeEngine)
	if !ok {
		return res, nil
	}
	seen := map[string]bool{}
	for _, r := range routes {
		if r.SleepProject != project {
			continue
		}
		addr := r.Target + ":" + strconv.Itoa(r.Port)
		if seen[addr] {
			continue
		}
		seen[addr] = true
		if !containsString(res.Hosts, r.Host) {
			res.Hosts = append(res.Hosts, r.Host)
		}
		up, err := eng.ProbeTarget(ctx, envID, r.Target, r.Port)
		switch {
		case errors.Is(err, ErrProbeUnsupported):
			return SleepResult{Hosts: res.Hosts, Pending: []string{}, Ready: true, Unsupported: true}, nil
		case err != nil:
			return res, err
		case !up:
			res.Ready = false
			res.Pending = append(res.Pending, addr)
		}
	}
	sort.Strings(res.Hosts)
	return res, nil
}

// hostProjects fills in the compose projects each host's targets belong to. Without a project map the
// hosts are returned as they are, so the request counts still reach the autoscaler.
func (s *Service) hostProjects(ctx context.Context, envID string, hosts []HostMetric) ([]HostMetric, error) {
	projects, err := s.containerProjects(ctx, envID)
	if errors.Is(err, ErrSleepUnsupported) {
		return hosts, nil
	}
	if err != nil {
		return hosts, err
	}
	for i := range hosts {
		hosts[i].Projects = []string{}
		for _, t := range hosts[i].Targets {
			if p := routeProject(t, projects); p != "" && !containsString(hosts[i].Projects, p) {
				hosts[i].Projects = append(hosts[i].Projects, p)
			}
		}
		sort.Strings(hosts[i].Projects)
	}
	return hosts, nil
}

// wakeDir is where the controller keeps one 0600 file per parked route, named by route id and holding only
// that route's wake token, so the rendered Caddyfile can reference the token without containing it.
const wakeDir = "/etc/caddy/wake"

// wakeEngine is the optional engine surface that writes the wake token files into the controller and
// removes the ones no parked route needs any more.
type wakeEngine interface {
	WriteWakeFiles(ctx context.Context, envID string, files map[string]string) error
}

// wakeFiles maps route id to wake token for every parked route that has one.
func wakeFiles(routes []Route) map[string]string {
	files := map[string]string{}
	for _, r := range routes {
		if r.SleepProject != "" && r.WakeToken != "" && wakeFileNameRe.MatchString(r.ID) {
			files[r.ID] = r.WakeToken
		}
	}
	return files
}

// syncWakeFiles writes the token files before the proxy loads a config that references them.
func (s *Service) syncWakeFiles(ctx context.Context, envID string, routes []Route) error {
	eng, ok := s.eng.(wakeEngine)
	if !ok {
		return nil
	}
	return eng.WriteWakeFiles(ctx, envID, wakeFiles(routes))
}

// renderWake writes the forward_auth block of a parked route. The client's credentials are stripped:
// the wake handler needs none, and a session cookie of the app has no business reaching McHarbor.
func renderWake(b *strings.Builder, r Route) {
	upstream, path, err := splitWakeURL(r.WakeURL)
	if err != nil {
		return
	}
	fmt.Fprintf(b, "\t\tforward_auth %s {\n", upstream)
	fmt.Fprintf(b, "\t\t\turi %s\n", path)
	b.WriteString("\t\t\theader_up Host {upstream_hostport}\n")
	if r.WakeToken == "" {
		// The stored token could not be opened. Send none, and strip what a client may have sent, so the
		// wake handler refuses the request until the stack is parked again.
		b.WriteString("\t\t\theader_up -X-McHarbor-Wake\n")
	} else {
		// The proxy reads the token from a 0600 file at request time, so the Caddyfile (and its stored
		// copies) never hold it.
		fmt.Fprintf(b, "\t\t\theader_up X-McHarbor-Wake {file.%s/%s}\n", wakeDir, r.ID)
	}
	b.WriteString("\t\t\theader_up -Cookie\n")
	b.WriteString("\t\t\theader_up -Authorization\n")
	b.WriteString("\t\t}\n")
}

// HandleSleep answers the ingress-sleep route. POST /api/ingress/sleep?env=
func (h *Handler) HandleSleep(w http.ResponseWriter, r *http.Request) {
	envID, ok := h.guard(w, r)
	if !ok {
		return
	}
	var in SleepRequest
	if err := response.Decode(r, &in); err != nil {
		response.ErrCause(w, r, http.StatusBadRequest, i18n.ErrInvalidBody, err)
		return
	}
	res, err := h.svc.Sleep(r.Context(), envID, in)
	switch {
	case errors.Is(err, ErrInvalidService):
		response.Err(w, r, http.StatusBadRequest, i18n.ErrInvalidTarget)
		return
	case errors.Is(err, ErrInvalidWake):
		response.Err(w, r, http.StatusBadRequest, i18n.ErrInvalidWake)
		return
	case errors.Is(err, ErrNoSleepRoutes):
		response.Err(w, r, http.StatusConflict, i18n.ErrNoSleepRoutes)
		return
	case errors.Is(err, ErrWakeNetworkJoined):
		response.Err(w, r, http.StatusConflict, i18n.ErrWakeNetworkJoined)
		return
	case err != nil:
		h.fail(w, r, err, i18n.ErrSaveFailed, "ingress sleep failed", "env", envID, "project", in.Project, "release", in.Release)
		return
	}
	if in.Probe || in.Members {
		// A probe or a member list changes nothing and runs every second while a stack wakes; it is not worth an audit row.
		response.OK(w, res)
		return
	}
	action := "parked"
	if in.Release {
		action = "released"
	}
	h.audit(r, "sleep", action, in.Project, in.Project, envID, "info")
	response.OK(w, res)
}
