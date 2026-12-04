// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package cli

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"regexp"
	"sort"
	"strings"

	"github.com/spf13/cobra"

	"github.com/therealmcsparrow/mcharbor-cli/internal/client"
)

const (
	maxServiceLinks    = 20
	maxServiceURLLen   = 2048
	maxServiceNameLen  = 64
	serviceHostToken   = "{{host}}"
	serviceNamedPrefix = "mcharbor.url."
)

var (
	serviceHostPattern  = regexp.MustCompile(`^[A-Za-z0-9.-]{1,253}(:\d{1,5})?$|^\[[0-9A-Fa-f:.]{2,45}\](:\d{1,5})?$`)
	serviceHostTemplate = regexp.MustCompile(`\{\{\s*host\s*\}\}`)
	serviceNamedEntry   = regexp.MustCompile(`^([^=:/?#\s][^=:/?#]*)=(.+)$`)
)

// serviceLink is one named URL a container advertises through its labels.
type serviceLink struct {
	Name string
	URL  string
}

// safeServiceURL returns the normalised URL, or false for anything that is not
// a plain http(s) link without credentials. host fills `{{host}}`; without it a
// templated link is dropped rather than printed broken.
func safeServiceURL(raw, host string) (string, bool) {
	candidate := strings.TrimSpace(raw)
	if strings.Contains(candidate, "{{") {
		if host == "" || !serviceHostPattern.MatchString(host) {
			return "", false
		}
		candidate = serviceHostTemplate.ReplaceAllLiteralString(candidate, host)
		if strings.Contains(candidate, "{{") {
			return "", false
		}
	}
	if candidate == "" || len(candidate) > maxServiceURLLen {
		return "", false
	}
	for _, r := range candidate {
		if r <= 0x20 || (r >= 0x7f && r <= 0x9f) {
			return "", false
		}
	}
	u, err := url.Parse(candidate)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Hostname() == "" || u.User != nil {
		return "", false
	}
	u.Host = strings.ToLower(u.Host)
	if u.Path == "" {
		u.Path = "/"
	}
	return u.String(), true
}

func cleanServiceName(raw string) string {
	var b strings.Builder
	for _, r := range raw {
		if r < 0x20 || (r >= 0x7f && r <= 0x9f) {
			continue
		}
		b.WriteRune(r)
	}
	name := strings.TrimSpace(b.String())
	if len([]rune(name)) > maxServiceNameLen {
		name = string([]rune(name)[:maxServiceNameLen])
	}
	return name
}

// parseServiceLinks mirrors resources/utils/service-links.ts: `mcharbor.url`,
// `mcharbor.urls` (comma or newline separated, optional `Name=url`),
// `mcharbor.url.<name>`, and read-only `homepage.href` and `x-arcane.urls`.
func parseServiceLinks(labels map[string]string, host string) []serviceLink {
	var out []serviceLink
	seen := map[string]bool{}
	add := func(name, value string) {
		if len(out) >= maxServiceLinks {
			return
		}
		u, ok := safeServiceURL(value, host)
		if !ok || seen[u] {
			return
		}
		seen[u] = true
		if name == "" {
			if parsed, err := url.Parse(u); err == nil {
				name = parsed.Hostname()
			}
		}
		out = append(out, serviceLink{Name: name, URL: u})
	}

	if v := labels["mcharbor.url"]; v != "" {
		add("", v)
	}
	for _, key := range []string{"mcharbor.urls", "x-arcane.urls"} {
		list := labels[key]
		if list == "" {
			continue
		}
		for _, part := range strings.FieldsFunc(list, func(r rune) bool { return r == ',' || r == '\n' }) {
			part = strings.TrimSpace(part)
			if part == "" {
				continue
			}
			if m := serviceNamedEntry.FindStringSubmatch(part); m != nil {
				add(cleanServiceName(m[1]), m[2])
			} else {
				add("", part)
			}
		}
	}
	keys := make([]string, 0, len(labels))
	for k := range labels {
		if strings.HasPrefix(k, serviceNamedPrefix) {
			keys = append(keys, k)
		}
	}
	sort.Strings(keys)
	for _, k := range keys {
		if name := cleanServiceName(strings.TrimPrefix(k, serviceNamedPrefix)); name != "" && labels[k] != "" {
			add(name, labels[k])
		}
	}
	if v := labels["homepage.href"]; v != "" {
		add(cleanServiceName(labels["homepage.name"]), v)
	}
	return out
}

// linkRows turns a container list into one row per advertised link.
func linkRows(containers []map[string]any, env, host string) []map[string]any {
	rows := []map[string]any{}
	for _, c := range containers {
		labels := map[string]string{}
		if raw, ok := c["Labels"].(map[string]any); ok {
			for k, v := range raw {
				if s, ok := v.(string); ok {
					labels[k] = s
				}
			}
		}
		name := ""
		if names, ok := c["Names"].([]any); ok && len(names) > 0 {
			if s, ok := names[0].(string); ok {
				name = strings.TrimPrefix(s, "/")
			}
		}
		state, _ := c["State"].(string)
		for _, l := range parseServiceLinks(labels, host) {
			rows = append(rows, map[string]any{
				"name": l.Name, "container": name, "state": state, "environment": env, "url": l.URL,
			})
		}
	}
	return rows
}

// serviceLinkSourceKind is the capability kind a plugin declares to contribute links; the CLI asks
// the loader for the declarations so it never names a plugin.
const serviceLinkSourceKind = "service-link-source"

// containerIndex maps a container id to its display name and state, for rows that name a container.
func containerIndex(containers []map[string]any) map[string][2]string {
	idx := map[string][2]string{}
	for _, c := range containers {
		id, _ := c["Id"].(string)
		if id == "" {
			continue
		}
		name := ""
		if names, ok := c["Names"].([]any); ok && len(names) > 0 {
			if s, ok := names[0].(string); ok {
				name = strings.TrimPrefix(s, "/")
			}
		}
		state, _ := c["State"].(string)
		idx[id] = [2]string{name, state}
	}
	return idx
}

// sourceLinkRows turns the rows a service-link-source route returned into table rows. It mirrors the
// frontend merge: an unsafe URL is dropped, a row for another environment is skipped, and a URL
// already in seen (a label) is not listed twice.
func sourceLinkRows(raw []map[string]any, containers []map[string]any, env, host string, seen map[string]bool) []map[string]any {
	idx := containerIndex(containers)
	rows := []map[string]any{}
	for _, item := range raw {
		rawURL, _ := item["url"].(string)
		u, ok := safeServiceURL(rawURL, host)
		if !ok || seen[u] {
			continue
		}
		if rowEnv, _ := item["environmentId"].(string); rowEnv != "" && env != "" && rowEnv != env {
			continue
		}
		seen[u] = true
		name, _ := item["name"].(string)
		if name = cleanServiceName(name); name == "" {
			if parsed, err := url.Parse(u); err == nil {
				name = parsed.Hostname()
			}
		}
		id, _ := item["containerId"].(string)
		rows = append(rows, map[string]any{"name": name, "container": idx[id][0], "state": idx[id][1], "environment": env, "url": u})
	}
	return rows
}

// publicHostOf returns the public host of the environment env from an environments list, or of the
// default environment when env is empty, so the CLI resolves {{host}} the way the web UI does.
func publicHostOf(envs []map[string]any, env string) string {
	for _, e := range envs {
		id, _ := e["id"].(string)
		isDefault, _ := e["isDefault"].(bool)
		if (env != "" && id == env) || (env == "" && isDefault) {
			host, _ := e["publicHost"].(string)
			return strings.TrimSpace(host)
		}
	}
	return ""
}

// fetchPublicHost reads the environment's configured public host; a failure is reported on warn and
// leaves {{host}} unresolved, exactly as if no host had been configured.
func fetchPublicHost(ctx context.Context, a *API, env string, warn func(string)) string {
	resp, err := a.rawGet(ctx, "/api/environments", nil, nil)
	data, err := a.do("environmentsList", resp, err)
	if err != nil {
		warn(fmt.Sprintf("environment public host not read: %v", err))
		return ""
	}
	var envs []map[string]any
	if err := json.Unmarshal(data, &envs); err != nil {
		warn(fmt.Sprintf("environment public host not read: %v", err))
		return ""
	}
	return publicHostOf(envs, env)
}

// pluginSourcePaths lists the GET routes active plugins declare as service-link-source.
func pluginSourcePaths(capabilities []map[string]any) []string {
	var paths []string
	for _, c := range capabilities {
		if kind, _ := c["kind"].(string); kind != serviceLinkSourceKind {
			continue
		}
		if p, _ := c["path"].(string); strings.HasPrefix(p, "/api/") {
			paths = append(paths, p)
		}
	}
	return paths
}

// fetchSourceLinks reads every declared service-link-source route as the signed-in operator.
// The routes are environment scoped, so env is passed as ?env=. A route the operator may not read is reported on warn and skipped, so labels still list.
func fetchSourceLinks(ctx context.Context, a *API, env string, warn func(string)) []map[string]any {
	resp, err := a.rawGet(ctx, "/api/plugins/loader/capabilities", nil, nil)
	data, err := a.do("pluginLoaderCapabilities", resp, err)
	if err != nil {
		warn(fmt.Sprintf("plugin link sources not read: %v", err))
		return nil
	}
	var caps []map[string]any
	if err := json.Unmarshal(data, &caps); err != nil {
		warn(fmt.Sprintf("plugin link sources not read: %v", err))
		return nil
	}
	var out []map[string]any
	for _, path := range pluginSourcePaths(caps) {
		resp, err := a.rawGet(ctx, path, url.Values{"env": {env}}, nil)
		body, err := a.do("serviceLinkSource", resp, err)
		if err != nil {
			warn(fmt.Sprintf("link source %s not read: %v", path, err))
			continue
		}
		var rows any
		if err := json.Unmarshal(body, &rows); err != nil {
			warn(fmt.Sprintf("link source %s not read: %v", path, err))
			continue
		}
		out = append(out, listItems(rows)...)
	}
	return out
}

// addLinksCommands registers `mcharbor links`: the service links containers
// advertise through labels. The name `app` already belongs to the App Store
// catalog, so this group is `links`. Reading needs containers.view.
func addLinksCommands(root *cobra.Command, g *globals) {
	links := &cobra.Command{Use: "links", Aliases: []string{"link"}, Short: "Service links declared by container labels"}
	var host string
	list := &cobra.Command{
		Use: "list", Aliases: []string{"ls"}, Short: "List the URLs containers advertise (mcharbor.url, mcharbor.urls, mcharbor.url.<name>) and the links plugins report", Args: cobra.NoArgs,
		Example: "  mcharbor links list\n  mcharbor links list --env <id> --host nas.lan -o json",
		RunE: func(cmd *cobra.Command, _ []string) error {
			p, err := g.printer()
			if err != nil {
				return err
			}
			v, err := g.fetch(cmd, "containersList", func(ctx context.Context, a *API) (*http.Response, error) {
				return a.c.ContainersList(ctx, &client.ContainersListParams{Env: a.env()})
			})
			if err != nil {
				return err
			}
			env := ""
			if a, err := g.api(); err == nil {
				env = a.target.Env
			}
			containers := listItems(v)
			if host == "" {
				if a, err := g.api(); err == nil {
					host = fetchPublicHost(cmd.Context(), a, env, func(msg string) { warnErr(fmt.Errorf("%s", msg)) })
				}
			}
			rows := linkRows(containers, env, host)
			seen := map[string]bool{}
			for _, row := range rows {
				if u, _ := row["url"].(string); u != "" {
					seen[u] = true
				}
			}
			if a, err := g.api(); err == nil {
				warn := func(msg string) { warnErr(fmt.Errorf("%s", msg)) }
				rows = append(rows, sourceLinkRows(fetchSourceLinks(cmd.Context(), a, env, warn), containers, env, host, seen)...)
			}
			return p.List(rows, []Column{
				{Header: "NAME", Path: "name"}, {Header: "CONTAINER", Path: "container"},
				{Header: "STATE", Path: "state"}, {Header: "ENVIRONMENT", Path: "environment"}, {Header: "URL", Path: "url"},
			})
		},
	}
	list.Flags().StringVar(&host, "host", "", "host name that replaces {{host}} in a label; defaults to the environment's public host")
	links.AddCommand(list)
	root.AddCommand(links)
}
