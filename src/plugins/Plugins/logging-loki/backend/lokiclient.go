// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package main

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"syscall"
	"time"
)

// maxLokiBody bounds what one Loki answer may be: a full page of long lines fits easily.
const maxLokiBody = 32 << 20

// lokiAuth is the credential a request to Loki carries.
type lokiAuth struct {
	Kind     string
	Username string
	Secret   string
}

// lokiTarget is one read: where, trusting which certificate, as whom and for which tenant. CAPEM
// is the gateway's pinned certificate; empty means the system roots (a connected Loki).
type lokiTarget struct {
	Base   string
	CAPEM  string
	Auth   lokiAuth
	Tenant string
}

// lokiClient talks to the store over HTTP(S). Its dialer refuses loopback, link-local (cloud
// metadata), multicast and unspecified addresses at connect time, after DNS, so a hostname that
// later resolves elsewhere cannot steer McHarbor's own requests. Private ranges stay allowed:
// a homelab Loki lives on one.
type lokiClient struct{}

func newLokiClient() *lokiClient { return &lokiClient{} }

// httpClient builds a client for one target, trusting only its pinned certificate when it has one.
func httpClient(t lokiTarget) (*http.Client, error) {
	tlsCfg, err := pinnedTLS(t.CAPEM)
	if err != nil {
		return nil, err
	}
	dialer := &net.Dialer{Timeout: 10 * time.Second, Control: guardDial}
	return &http.Client{
		Transport: &http.Transport{
			DialContext:           dialer.DialContext,
			TLSClientConfig:       tlsCfg,
			ResponseHeaderTimeout: queryTimeout,
			DisableKeepAlives:     true,
		},
		Timeout: queryTimeout + 5*time.Second,
		// A redirect could lead the read token to another host.
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}, nil
}

// guardDial is the dialer's Control hook: it sees the resolved address of every connection.
func guardDial(_, address string, _ syscall.RawConn) error {
	host, _, err := net.SplitHostPort(address)
	if err != nil {
		return fmt.Errorf("%w: %s", ErrDestination, address)
	}
	ip, err := netip.ParseAddr(host)
	if err != nil {
		return fmt.Errorf("%w: %s", ErrDestination, address)
	}
	if blockedAddr(ip.Unmap()) {
		return fmt.Errorf("%w: %s", ErrDestination, ip)
	}
	return nil
}

func blockedAddr(ip netip.Addr) bool {
	return ip.IsLoopback() || ip.IsLinkLocalUnicast() || ip.IsLinkLocalMulticast() || ip.IsMulticast() ||
		ip.IsUnspecified() || ip.IsInterfaceLocalMulticast()
}

// parseStoreURL refuses anything but http(s) without credentials, query or fragment, and a
// blocked literal address. Hostnames are checked again when dialled.
func parseStoreURL(raw string) (*url.URL, error) {
	u, err := url.Parse(strings.TrimRight(strings.TrimSpace(raw), "/"))
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || u.User != nil ||
		u.RawQuery != "" || u.Fragment != "" || len(raw) > 512 {
		return nil, fmt.Errorf("%w: %q", ErrDestination, raw)
	}
	if ip, err := netip.ParseAddr(u.Hostname()); err == nil && blockedAddr(ip.Unmap()) {
		return nil, fmt.Errorf("%w: %s", ErrDestination, ip)
	}
	return u, nil
}

// checkStoreURL is the gateway address shippers and McHarbor use. The gateway always terminates
// TLS with its pinned certificate, so the address must be https: a published port never carries
// tokens or logs in the clear.
func checkStoreURL(raw string) (string, error) {
	u, err := parseStoreURL(raw)
	if err != nil {
		return "", err
	}
	if u.Scheme != "https" || (u.Path != "" && u.Path != "/") {
		return "", fmt.Errorf("%w: the gateway address must be https://host[:port]", ErrDestination)
	}
	return u.Scheme + "://" + u.Host, nil
}

// checkUpstreamURL is a connected Loki. Plain http is allowed only to a private address literal,
// where the traffic stays on the operator's own network; anything else must be https.
func checkUpstreamURL(raw string) (string, error) {
	u, err := parseStoreURL(raw)
	if err != nil {
		return "", err
	}
	if u.Scheme == "http" {
		ip, perr := netip.ParseAddr(u.Hostname())
		if perr != nil || !ip.Unmap().IsPrivate() {
			return "", fmt.Errorf("%w: plain http is only allowed to a private IP address; use https", ErrDestination)
		}
	}
	if u.Path != "" && u.Path != "/" {
		return "", fmt.Errorf("%w: the Loki address must not carry a path", ErrDestination)
	}
	return u.Scheme + "://" + u.Host, nil
}

func (c *lokiClient) get(ctx context.Context, t lokiTarget, path string, query url.Values, into any) error {
	ctx, cancel := context.WithTimeout(ctx, queryTimeout)
	defer cancel()
	client, err := httpClient(t)
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, t.Base+path+"?"+query.Encode(), nil)
	if err != nil {
		return fmt.Errorf("%w: building request: %w", ErrUpstream, err)
	}
	switch t.Auth.Kind {
	case AuthBearer:
		req.Header.Set("Authorization", "Bearer "+t.Auth.Secret)
	case AuthBasic:
		req.Header.Set("Authorization", "Basic "+base64.StdEncoding.EncodeToString([]byte(t.Auth.Username+":"+t.Auth.Secret)))
	}
	if t.Tenant != "" {
		req.Header.Set("X-Scope-OrgID", t.Tenant)
	}
	res, err := client.Do(req)
	if err != nil {
		return fmt.Errorf("%w: %w", ErrUpstream, err)
	}
	defer func() {
		if cerr := res.Body.Close(); cerr != nil {
			return
		}
	}()
	body, err := io.ReadAll(io.LimitReader(res.Body, maxLokiBody+1))
	if err != nil {
		return fmt.Errorf("%w: reading the answer: %w", ErrUpstream, err)
	}
	if len(body) > maxLokiBody {
		return fmt.Errorf("%w: the answer is larger than %d bytes", ErrUpstream, maxLokiBody)
	}
	if res.StatusCode != http.StatusOK {
		snippet := string(body)
		if len(snippet) > 300 {
			snippet = snippet[:300]
		}
		return fmt.Errorf("%w: HTTP %d: %s", ErrUpstream, res.StatusCode, strings.TrimSpace(snippet))
	}
	if into == nil {
		return nil
	}
	if err := json.Unmarshal(body, into); err != nil {
		return fmt.Errorf("%w: unreadable answer: %w", ErrUpstream, err)
	}
	return nil
}

// logLine is one stored line as the host's StoredLine expects it.
type logLine struct {
	Time   time.Time         `json:"ts"`
	Line   string            `json:"line"`
	Labels map[string]string `json:"labels,omitempty"`
}

// queryRange runs a log query newest first. Loki answers streams; the lines are flattened and
// sorted so a page is one time-ordered list whatever stream each line came from.
func (c *lokiClient) queryRange(ctx context.Context, t lokiTarget, logql string, start, end time.Time, limit int) ([]logLine, error) {
	q := url.Values{
		"query":     {logql},
		"start":     {strconv.FormatInt(start.UnixNano(), 10)},
		"end":       {strconv.FormatInt(end.UnixNano(), 10)},
		"limit":     {strconv.Itoa(limit)},
		"direction": {"backward"},
	}
	var res struct {
		Data struct {
			Result []struct {
				Stream map[string]string `json:"stream"`
				Values [][2]string       `json:"values"`
			} `json:"result"`
		} `json:"data"`
	}
	if err := c.get(ctx, t, "/loki/api/v1/query_range", q, &res); err != nil {
		return nil, err
	}
	var out []logLine
	for _, s := range res.Data.Result {
		labels := map[string]string{}
		for _, k := range filterKeys {
			if v, ok := s.Stream[k]; ok {
				labels[k] = v
			}
		}
		for _, v := range s.Values {
			ns, err := strconv.ParseInt(v[0], 10, 64)
			if err != nil {
				continue
			}
			out = append(out, logLine{Time: time.Unix(0, ns).UTC(), Line: v[1], Labels: labels})
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Time.After(out[j].Time) })
	if len(out) > limit {
		out = out[:limit]
	}
	return out, nil
}

// labelValues lists one label's values among the streams the selector matches.
func (c *lokiClient) labelValues(ctx context.Context, t lokiTarget, name, selector string, start, end time.Time) ([]string, error) {
	q := url.Values{
		"query": {selector},
		"start": {strconv.FormatInt(start.UnixNano(), 10)},
		"end":   {strconv.FormatInt(end.UnixNano(), 10)},
	}
	var res struct {
		Data []string `json:"data"`
	}
	if err := c.get(ctx, t, "/loki/api/v1/label/"+url.PathEscape(name)+"/values", q, &res); err != nil {
		return nil, err
	}
	if len(res.Data) > maxQueryLimit {
		res.Data = res.Data[:maxQueryLimit]
	}
	return res.Data, nil
}

// probe checks that the store answers a read with the credential, for the connection test.
func (c *lokiClient) probe(ctx context.Context, t lokiTarget) error {
	end := time.Now()
	q := url.Values{"start": {strconv.FormatInt(end.Add(-time.Hour).UnixNano(), 10)}, "end": {strconv.FormatInt(end.UnixNano(), 10)}}
	return c.get(ctx, t, "/loki/api/v1/labels", q, nil)
}
