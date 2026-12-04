// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package composegen

import (
	"net/netip"
	"sort"
	"strconv"
	"strings"

	"github.com/moby/moby/api/types/container"
)

func (g *gen) applyHost(name string, svc *Service, host *container.HostConfig) {
	switch host.RestartPolicy.Name {
	case "", container.RestartPolicyDisabled:
	case container.RestartPolicyOnFailure:
		svc.Restart = string(host.RestartPolicy.Name)
		if host.RestartPolicy.MaximumRetryCount > 0 {
			svc.Restart += ":" + strconv.Itoa(host.RestartPolicy.MaximumRetryCount)
		}
	default:
		svc.Restart = string(host.RestartPolicy.Name)
	}
	if host.AutoRemove {
		g.note(NoteAutoRemove, SeverityWarning, name, "")
	}
	if host.PublishAllPorts {
		g.note(NotePublishAllPorts, SeverityWarning, name, "")
	}
	svc.Privileged, svc.ReadOnly = host.Privileged, host.ReadonlyRootfs
	svc.Init = host.Init
	svc.CapAdd, svc.CapDrop = sorted(host.CapAdd), sorted(host.CapDrop)
	svc.SecurityOpt = host.SecurityOpt
	svc.Sysctls = nonEmptyMap(host.Sysctls)
	svc.ExtraHosts = host.ExtraHosts
	svc.GroupAdd = host.GroupAdd
	for _, a := range host.DNS {
		svc.DNS = append(svc.DNS, a.String())
	}
	svc.DNSSearch, svc.DNSOpt = host.DNSSearch, host.DNSOptions
	if t := host.LogConfig.Type; t != "" && (t != "json-file" || len(host.LogConfig.Config) > 0) {
		svc.Logging = &Logging{Driver: t, Options: nonEmptyMap(host.LogConfig.Config)}
	}
	svc.IPC = modeValue(string(host.IpcMode), "private", "shareable", "none")
	svc.PID = modeValue(string(host.PidMode), "")
	svc.UTS = modeValue(string(host.UTSMode), "")
	svc.UsernsMode = modeValue(string(host.UsernsMode), "")
	svc.CgroupParent = host.CgroupParent
	svc.Runtime = modeValue(host.Runtime, "runc")
	svc.ShmSize = host.ShmSize
	if host.ShmSize == 67108864 {
		svc.ShmSize = 0
	}
	svc.OomScoreAdj = host.OomScoreAdj
	svc.StorageOpt = nonEmptyMap(host.StorageOpt)
	svc.Annotations = nonEmptyMap(host.Annotations)
}

func (g *gen) applyResources(name string, svc *Service, host *container.HostConfig) {
	r := host.Resources
	svc.CPUs = float64(r.NanoCPUs) / 1e9
	svc.CPUShares, svc.CPUPeriod, svc.CPUQuota = r.CPUShares, r.CPUPeriod, r.CPUQuota
	svc.CPUSet = r.CpusetCpus
	svc.MemLimit, svc.MemReserve, svc.MemSwap = r.Memory, r.MemoryReservation, r.MemorySwap
	svc.MemSwappiness = r.MemorySwappiness
	svc.OomKillDis = r.OomKillDisable != nil && *r.OomKillDisable
	svc.PidsLimit = r.PidsLimit
	if len(r.Ulimits) > 0 {
		svc.Ulimits = map[string]*Ulimit{}
		for _, u := range r.Ulimits {
			svc.Ulimits[u.Name] = &Ulimit{Soft: u.Soft, Hard: u.Hard}
		}
	}
	for _, d := range r.Devices {
		spec := d.PathOnHost + ":" + d.PathInContainer
		if p := d.CgroupPermissions; p != "" && p != "rwm" {
			spec += ":" + p
		}
		svc.Devices = append(svc.Devices, spec)
	}
	svc.DeviceCgroups = r.DeviceCgroupRules
	for _, req := range r.DeviceRequests {
		d := DeviceReservation{Driver: req.Driver, DeviceIDs: req.DeviceIDs, Options: nonEmptyMap(req.Options)}
		if len(req.DeviceIDs) == 0 {
			d.Count = req.Count
			if req.Count < 0 {
				d.Count = "all"
			}
		}
		for _, group := range req.Capabilities {
			d.Capabilities = append(d.Capabilities, group...)
		}
		if svc.Deploy == nil {
			svc.Deploy = &Deploy{}
		}
		svc.Deploy.Resources.Reservations.Devices = append(svc.Deploy.Resources.Reservations.Devices, d)
	}
	var lost []string
	if len(r.BlkioWeightDevice)+len(r.BlkioDeviceReadBps)+len(r.BlkioDeviceWriteBps)+len(r.BlkioDeviceReadIOps)+len(r.BlkioDeviceWriteIOps) > 0 || r.BlkioWeight > 0 {
		lost = append(lost, "blkio")
	}
	if r.CPURealtimePeriod > 0 || r.CPURealtimeRuntime > 0 {
		lost = append(lost, "cpu_realtime")
	}
	if r.CpusetMems != "" {
		lost = append(lost, "cpuset_mems")
	}
	if len(lost) > 0 {
		g.note(NoteUnsupportedResource, SeverityWarning, name, strings.Join(lost, ", "))
	}
}

func healthcheck(h *container.HealthConfig, img *ImageDefaults) *Healthcheck {
	if h == nil || len(h.Test) == 0 {
		return nil
	}
	if img.Healthcheck != nil && equalStrings(h.Test, img.Healthcheck.Test) && h.Interval == img.Healthcheck.Interval &&
		h.Timeout == img.Healthcheck.Timeout && h.Retries == img.Healthcheck.Retries && h.StartPeriod == img.Healthcheck.StartPeriod {
		return nil
	}
	if h.Test[0] == "NONE" {
		return &Healthcheck{Disable: true}
	}
	out := &Healthcheck{Test: h.Test, Retries: h.Retries}
	if h.Interval > 0 {
		out.Interval = h.Interval.String()
	}
	if h.Timeout > 0 {
		out.Timeout = h.Timeout.String()
	}
	if h.StartPeriod > 0 {
		out.StartPeriod = h.StartPeriod.String()
	}
	if h.StartInterval > 0 {
		out.StartInterval = h.StartInterval.String()
	}
	return out
}

// portSpecs renders bindings as short-syntax port strings and reports the container ports that
// are exposed without being published.
func portSpecs(host *container.HostConfig, cfg *container.Config, img *ImageDefaults) (ports, expose []string) {
	if host == nil {
		return nil, nil
	}
	bound := map[string]bool{}
	for p, bindings := range host.PortBindings {
		spec := strconv.Itoa(int(p.Num()))
		if proto := string(p.Proto()); proto != "" && proto != "tcp" {
			spec += "/" + proto
		}
		bound[p.String()] = true
		if len(bindings) == 0 {
			ports = append(ports, spec)
			continue
		}
		for _, b := range bindings {
			one := spec
			if b.HostPort != "" {
				one = b.HostPort + ":" + one
				if b.HostIP.IsValid() && !b.HostIP.IsUnspecified() {
					one = hostIP(b.HostIP) + ":" + one
				}
			}
			ports = append(ports, one)
		}
	}
	sort.Strings(ports)
	imageExposed := map[string]bool{}
	for _, e := range img.Exposed {
		imageExposed[e] = true
	}
	if cfg != nil {
		for p := range cfg.ExposedPorts {
			if bound[p.String()] || imageExposed[p.String()] {
				continue
			}
			spec := strconv.Itoa(int(p.Num()))
			if proto := string(p.Proto()); proto != "" && proto != "tcp" {
				spec += "/" + proto
			}
			expose = append(expose, spec)
		}
		sort.Strings(expose)
	}
	return ports, expose
}

func hostIP(a netip.Addr) string {
	if a.Is6() {
		return "[" + a.String() + "]"
	}
	return a.String()
}

func modeValue(v string, defaults ...string) string {
	for _, d := range defaults {
		if v == d {
			return ""
		}
	}
	return v
}

func nonEmptyMap(m map[string]string) map[string]string {
	if len(m) == 0 {
		return nil
	}
	return m
}

func sorted(in []string) []string {
	if len(in) == 0 {
		return nil
	}
	out := append([]string(nil), in...)
	sort.Strings(out)
	return out
}
