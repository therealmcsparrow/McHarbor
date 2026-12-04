// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package cli

import (
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"time"

	"github.com/spf13/cobra"
)

// hostRebootHost is the route prefix and operation-id stem for one reboot
// target: an environment's host, or McHarbor's own with --self.
type hostRebootHost struct {
	self  bool
	path  string
	query url.Values
	label string
}

// op returns the operation id for this target so runAction and fetch name the
// permission key the chosen route needs (host_updates.* or host_self.*).
func (t hostRebootHost) op(suffix string) string {
	if t.self {
		return "systemSelfHostReboot" + suffix
	}
	return "systemHostReboot" + suffix
}

// hostRebootTarget resolves the host a reboot command acts on. --self and --env
// name different hosts, so both together is refused rather than letting one win.
func hostRebootTarget(g *globals, cmd *cobra.Command, self bool) (hostRebootHost, error) {
	if self {
		if f := cmd.Flag("env"); f != nil && f.Changed {
			return hostRebootHost{}, usageError("--self and --env name different hosts; pass one")
		}
		return hostRebootHost{self: true, path: "/api/system/self/os-reboot", label: "McHarbor's own host"}, nil
	}
	env, err := hostEnv(g)
	if err != nil {
		return hostRebootHost{}, usageError("--env is required (or --self for McHarbor's own host)")
	}
	return hostRebootHost{path: "/api/system/os-reboot", query: url.Values{"env": {env}}, label: "environment " + env}, nil
}

// hostRebootCommand is `mcharbor host reboot`: the one-off reboot after OS
// updates. Reading needs host_updates.view and scheduling or cancelling needs
// host_updates.reboot; --self needs the global host_self.view / host_self.reboot.
func hostRebootCommand(g *globals) *cobra.Command {
	var self bool
	rb := &cobra.Command{
		Use:   "reboot",
		Short: "Reboot a host after OS updates: status, inventory, schedule, cancel",
		Long: "Drives the reboot of an environment's host through the same routes as the host's\n" +
			"Updates tab. Name the host with --env, or pass --self for the machine McHarbor\n" +
			"itself runs on (a global grant, which an environment-scoped grant does not reach).\n" +
			"\n" +
			"Known limits. Kubernetes is detection only: McHarbor has no cordon or drain hook,\n" +
			"so the reboot is refused unless you pass --drained to say the node is drained.\n" +
			"A Swarm worker cannot pause itself and is refused unless --drained is given.\n" +
			"Guests McHarbor shuts down are not restarted by McHarbor after the reboot; the\n" +
			"owning plugin's autostart decides.",
	}
	rb.PersistentFlags().BoolVar(&self, "self", false, "act on the machine McHarbor itself runs on instead of an environment")

	status := &cobra.Command{
		Use: "status", Short: "The host's reboot row, if any, and why a new one cannot be scheduled", Args: cobra.NoArgs,
		Example: "  mcharbor host reboot status --env prod-01\n  mcharbor host reboot status --self -o json",
		RunE: func(cmd *cobra.Command, _ []string) error {
			t, err := hostRebootTarget(g, cmd, self)
			if err != nil {
				return err
			}
			p, err := g.printer()
			if err != nil {
				return err
			}
			v, err := g.fetch(cmd, t.op("State"), func(ctx context.Context, a *API) (*http.Response, error) {
				return a.rawGet(ctx, t.path, t.query, map[string]string{"Accept": jsonContent})
			})
			if err != nil {
				return err
			}
			if p.format != "table" {
				return p.Object(v, nil)
			}
			m, _ := v.(map[string]any)
			rec, _ := m["reboot"].(map[string]any)
			if rec == nil {
				emitf(g.stdout, "No reboot scheduled for %s\n", t.label)
			} else {
				emitf(g.stdout, "Status:           %v\n", orDash(rec["status"]))
				emitf(g.stdout, "Phase:            %v\n", orDash(rec["phase"]))
				emitf(g.stdout, "Scheduled for:    %v\n", orDash(rec["scheduledAt"]))
				emitf(g.stdout, "Drained:          %v\n", rec["drainedExternally"])
				emitf(g.stdout, "Requested by:     %v\n", orDash(rec["requestedBy"]))
				emitf(g.stdout, "Reboot issued:    %v\n", orDash(rec["rebootIssuedAt"]))
				emitf(g.stdout, "Finished:         %v\n", orDash(rec["finishedAt"]))
				emitf(g.stdout, "Failure:          %v\n", orDash(rec["failureReason"]))
				emitf(g.stdout, "Last error:       %v\n", orDash(rec["lastError"]))
			}
			if reason, _ := m["blockedReason"].(string); reason != "" {
				emitf(g.stdout, "Blocked:          %s\n", reason)
			}
			return nil
		},
	}

	inventory := &cobra.Command{
		Use: "inventory", Short: "What a reboot would stop on the host, as far as McHarbor can see", Args: cobra.NoArgs,
		Example: "  mcharbor host reboot inventory --env prod-01",
		RunE: func(cmd *cobra.Command, _ []string) error {
			t, err := hostRebootTarget(g, cmd, self)
			if err != nil {
				return err
			}
			p, err := g.printer()
			if err != nil {
				return err
			}
			v, err := g.fetch(cmd, t.op("Inventory"), func(ctx context.Context, a *API) (*http.Response, error) {
				return a.rawGet(ctx, t.path+"/inventory", t.query, map[string]string{"Accept": jsonContent})
			})
			if err != nil {
				return err
			}
			if p.format != "table" {
				return p.Object(v, nil)
			}
			m, _ := v.(map[string]any)
			emitf(g.stdout, "McHarbor runs here:  %v\n", m["mcharborHost"])
			emitf(g.stdout, "Running containers:  %v (%v come back after boot)\n", countOrUnknown(m, "containersKnown", "containers"), m["containersReturning"])
			emitf(g.stdout, "Running guests:      %v\n", countOrUnknown(m, "guestsKnown", "guests"))
			emitf(g.stdout, "Swarm:               %v (%v tasks)\n", orDash(m["swarm"]), m["swarmTasks"])
			emitf(g.stdout, "Kubernetes:          %v\n", kubernetesSummary(m))
			for _, b := range stringList(m["guestBlockers"]) {
				emitf(g.stdout, "Guest blocker:       %s\n", b)
			}
			return nil
		},
	}

	var at string
	var drained bool
	schedule := &cobra.Command{
		Use: "schedule", Short: "Reboot the host now, or at a given time (disruptive)", Args: cobra.NoArgs,
		Long: "Without --at the reboot is queued to start now. --at takes an RFC3339 time up to\n" +
			"90 days ahead. The host's containers and guests are stopped first and the host\n" +
			"is unreachable until it is back; the command returns once the reboot is queued\n" +
			"and `host reboot status` follows it. --drained states that Kubernetes or a Swarm\n" +
			"worker on the host was drained elsewhere, without which the server refuses.",
		Example: "  mcharbor host reboot schedule --env prod-01 --yes\n" +
			"  mcharbor host reboot schedule --env prod-01 --at 2026-12-06T03:00:00Z --drained --yes\n" +
			"  mcharbor host reboot schedule --self --yes",
		RunE: func(cmd *cobra.Command, _ []string) error {
			t, err := hostRebootTarget(g, cmd, self)
			if err != nil {
				return err
			}
			body := map[string]any{"confirm": true, "drainedExternally": drained}
			if cmd.Flags().Changed("at") {
				when, perr := time.Parse(time.RFC3339, at)
				if perr != nil {
					return usageError("--at %q is not an RFC3339 time such as 2026-12-06T03:00:00Z", at)
				}
				body["now"] = false
				body["scheduledAt"] = when.UTC().Format(time.RFC3339)
			} else {
				body["now"] = true
			}
			raw, err := json.Marshal(body)
			if err != nil {
				return err
			}
			if err := g.confirm(Disruptive, "reboot", t.label); err != nil {
				return err
			}
			p, err := g.printer()
			if err != nil {
				return err
			}
			v, err := g.fetch(cmd, t.op("Schedule"), func(ctx context.Context, a *API) (*http.Response, error) {
				return a.rawRequest(ctx, http.MethodPost, t.path, t.query, raw)
			})
			if err != nil {
				return err
			}
			if p.format != "table" {
				return p.Object(v, nil)
			}
			m, _ := v.(map[string]any)
			p.Message("reboot of %s scheduled for %v; `mcharbor host reboot status` follows it", t.label, orDash(m["scheduledAt"]))
			return nil
		},
	}
	schedule.Flags().StringVar(&at, "at", "", "RFC3339 time to reboot at; omit to reboot now")
	schedule.Flags().BoolVar(&drained, "drained", false, "confirm that Kubernetes or a Swarm worker on the host is already drained")

	cancel := &cobra.Command{
		Use: "cancel", Short: "Cancel a reboot that is still only scheduled", Args: cobra.NoArgs,
		Long:    "A reboot that has started stopping workloads cannot be cancelled and the server says so.",
		Example: "  mcharbor host reboot cancel --env prod-01",
		RunE: func(cmd *cobra.Command, _ []string) error {
			t, err := hostRebootTarget(g, cmd, self)
			if err != nil {
				return err
			}
			return g.runAction(cmd, t.op("Cancel"), Reversible, "cancel", "the reboot of "+t.label, func(ctx context.Context, a *API) (*http.Response, error) {
				return a.rawRequest(ctx, http.MethodDelete, t.path, t.query, nil)
			})
		},
	}

	rb.AddCommand(status, inventory, schedule, cancel)
	return rb
}

func countOrUnknown(m map[string]any, knownKey, countKey string) any {
	if known, _ := m[knownKey].(bool); !known {
		return "unknown"
	}
	return m[countKey]
}

func kubernetesSummary(m map[string]any) any {
	if known, _ := m["kubernetesKnown"].(bool); !known {
		return "unknown"
	}
	if items := stringList(m["kubernetes"]); len(items) > 0 {
		return items
	}
	return "none detected"
}
