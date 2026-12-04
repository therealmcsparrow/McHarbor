// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package environments

import (
	"context"
	"errors"
	"fmt"
	"net/netip"
	"strconv"
	"strings"
)

// maxHostNameLen is the DNS limit on a whole host name.
const maxHostNameLen = 253

// ErrInvalidPublicHost is returned when a public host is not a host name or IP with an optional port.
var ErrInvalidPublicHost = errors.New("invalid environment public host")

// ValidatePublicHost returns the normalised public host (lower case, IPv6 bracketed), or "" to clear it.
// It exists because the value is substituted into service-link URLs, so a scheme, path or credential must never get through.
func ValidatePublicHost(raw string) (string, error) {
	v := strings.TrimSpace(raw)
	if v == "" {
		return "", nil
	}
	if strings.ContainsAny(v, `/\@?#% `+"\t\r\n") || strings.Contains(v, "{{") {
		return "", ErrInvalidPublicHost
	}
	host, port := v, ""
	switch {
	case strings.HasPrefix(v, "["):
		end := strings.Index(v, "]")
		if end < 0 {
			return "", ErrInvalidPublicHost
		}
		host, port = v[1:end], v[end+1:]
		if port != "" && !strings.HasPrefix(port, ":") {
			return "", ErrInvalidPublicHost
		}
		addr, err := netip.ParseAddr(host)
		if err != nil || !addr.Is6() || addr.Zone() != "" {
			return "", ErrInvalidPublicHost
		}
		host = "[" + addr.String() + "]"
	case strings.Count(v, ":") > 1:
		addr, err := netip.ParseAddr(v)
		if err != nil || !addr.Is6() || addr.Zone() != "" {
			return "", ErrInvalidPublicHost
		}
		return "[" + addr.String() + "]", nil
	default:
		if i := strings.LastIndex(v, ":"); i >= 0 {
			host, port = v[:i], v[i:]
		}
		if !validHostName(host) {
			return "", ErrInvalidPublicHost
		}
		host = strings.ToLower(host)
	}
	if port == "" {
		return host, nil
	}
	n, err := strconv.Atoi(port[1:])
	if err != nil || n < 1 || n > 65535 || port[1:] != strconv.Itoa(n) {
		return "", ErrInvalidPublicHost
	}
	return host + port, nil
}

// validHostName reports whether s is an RFC 1123 host name or a dotted IPv4 address.
func validHostName(s string) bool {
	if s == "" || len(s) > maxHostNameLen {
		return false
	}
	for _, label := range strings.Split(s, ".") {
		if label == "" || len(label) > 63 || label[0] == '-' || label[len(label)-1] == '-' {
			return false
		}
		for _, r := range label {
			if (r < 'a' || r > 'z') && (r < 'A' || r > 'Z') && (r < '0' || r > '9') && r != '-' {
				return false
			}
		}
	}
	return true
}

// publicHostsByEnv loads every stored public host in one query so a list does not run one per row.
func (s *Service) publicHostsByEnv(ctx context.Context) (map[string]string, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id, public_host FROM environments WHERE public_host != '' LIMIT 1000`)
	if err != nil {
		return nil, fmt.Errorf("querying environment public hosts: %w", err)
	}
	defer func() { logCloseErr(rows.Close()) }()
	out := map[string]string{}
	for rows.Next() {
		var id, host string
		if err := rows.Scan(&id, &host); err != nil {
			return nil, fmt.Errorf("scanning environment public host: %w", err)
		}
		out[id] = host
	}
	return out, rows.Err()
}

// publicHostFor returns one environment's public host, or "" when none is set.
func (s *Service) publicHostFor(ctx context.Context, id string) (string, error) {
	var host string
	if err := s.db.QueryRowContext(ctx, `SELECT public_host FROM environments WHERE id = ?`, id).Scan(&host); err != nil {
		return "", fmt.Errorf("querying environment public host %s: %w", id, err)
	}
	return host, nil
}

// setPublicHost stores an already validated public host; "" clears it.
func (s *Service) setPublicHost(ctx context.Context, id, host string) error {
	if _, err := s.db.ExecContext(ctx, `UPDATE environments SET public_host = ? WHERE id = ?`, host, id); err != nil {
		return fmt.Errorf("updating environment public host: %w", err)
	}
	return nil
}
