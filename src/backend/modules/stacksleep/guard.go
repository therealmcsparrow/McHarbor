// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package stacksleep

import (
	"net"
	"net/http"
	"os"
	"regexp"
	"strings"
	"sync"
)

// WakeGuard refuses every request but the wake route that reaches McHarbor on its address on a wake
// network. Only the proxy and McHarbor sit on that network, so this is defence in depth: anything else that
// lands on the network sees nothing of the API. It judges by the local address the connection arrived on,
// which a client cannot forge. The armed set is recomputed from what Docker reports now, never remembered:
// an address the network no longer gives McHarbor must not stay armed, or a reused subnet could lock
// operators out of McHarbor's own address.
type WakeGuard struct {
	mu  sync.RWMutex
	ips map[string]bool
}

// NewWakeGuard builds an unarmed guard.
func NewWakeGuard() *WakeGuard { return &WakeGuard{ips: map[string]bool{}} }

// Set replaces the armed addresses.
func (g *WakeGuard) Set(ips []string) {
	next := map[string]bool{}
	for _, ip := range ips {
		if parsed := net.ParseIP(ip); parsed != nil {
			next[parsed.String()] = true
		}
	}
	g.mu.Lock()
	g.ips = next
	g.mu.Unlock()
}

// Armed lists the guarded addresses.
func (g *WakeGuard) Armed() []string {
	g.mu.RLock()
	defer g.mu.RUnlock()
	out := make([]string, 0, len(g.ips))
	for ip := range g.ips {
		out = append(out, ip)
	}
	return out
}

func (g *WakeGuard) guarded(r *http.Request) bool {
	addr, ok := r.Context().Value(http.LocalAddrContextKey).(net.Addr)
	if !ok || addr == nil {
		return false
	}
	host, _, err := net.SplitHostPort(addr.String())
	if err != nil {
		return false
	}
	ip := net.ParseIP(host)
	if ip == nil {
		return false
	}
	g.mu.RLock()
	defer g.mu.RUnlock()
	return g.ips[ip.String()]
}

// Middleware answers a bare 404 to any path but the wake route on a guarded address.
func (g *WakeGuard) Middleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != WakePath && g.guarded(r) {
			http.Error(w, http.StatusText(http.StatusNotFound), http.StatusNotFound)
			return
		}
		next.ServeHTTP(w, r)
	})
}

// armFor picks McHarbor's own addresses out of a wake network's members: a member that is this process's
// container and whose address is one of this process's interface addresses right now.
func armFor(members []WakeEndpoint, selfIDs, localIPs []string) []string {
	local := map[string]bool{}
	for _, ip := range localIPs {
		if p := net.ParseIP(ip); p != nil {
			local[p.String()] = true
		}
	}
	var out []string
	for _, m := range members {
		p := net.ParseIP(m.IP)
		if p == nil || !local[p.String()] || !matchesSelf(m.ContainerID, selfIDs) {
			continue
		}
		out = append(out, p.String())
	}
	return out
}

func matchesSelf(containerID string, selfIDs []string) bool {
	if containerID == "" {
		return false
	}
	for _, id := range selfIDs {
		if id != "" && (containerID == id || (len(id) >= 12 && strings.HasPrefix(containerID, id))) {
			return true
		}
	}
	return false
}

var (
	containerIDRe = regexp.MustCompile(`[0-9a-f]{64}`)
	shortIDRe     = regexp.MustCompile(`^[0-9a-f]{12}$`)
)

// selfContainerIDs names the container this process runs in. The bind mounts Docker gives every container
// (/etc/hostname, /etc/hosts, /etc/resolv.conf) live under the container's own directory, so mountinfo
// names the full id whatever the hostname; the hostname is a second guess for a short id.
func selfContainerIDs() []string {
	var out []string
	for _, f := range []string{"/proc/self/mountinfo", "/proc/self/cgroup"} {
		raw, err := os.ReadFile(f)
		if err != nil {
			continue
		}
		for _, line := range strings.Split(string(raw), "\n") {
			if !strings.Contains(line, "containers/") && !strings.Contains(line, "docker") {
				continue
			}
			for _, id := range containerIDRe.FindAllString(line, -1) {
				out = appendUnique(out, id)
			}
		}
	}
	if host, err := os.Hostname(); err == nil && shortIDRe.MatchString(host) {
		out = appendUnique(out, host)
	}
	return out
}

// localIPs lists this process's interface addresses now.
func localIPs() []string {
	addrs, err := net.InterfaceAddrs()
	if err != nil {
		return nil
	}
	var out []string
	for _, a := range addrs {
		if n, ok := a.(*net.IPNet); ok {
			out = append(out, n.IP.String())
		}
	}
	return out
}

func appendUnique(list []string, s string) []string {
	for _, v := range list {
		if v == s {
			return list
		}
	}
	return append(list, s)
}
