// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package main

import (
	"fmt"
	"strings"
)

// parsePoolSpec reads "pool" or "pool|backend|target"; the short form works for a pool this
// plugin has already seen on the host.
func parsePoolSpec(spec string) (BalancePool, error) {
	parts := strings.Split(strings.TrimSpace(spec), "|")
	switch len(parts) {
	case 1:
		return BalancePool{ID: parts[0]}, nil
	case 3:
		return BalancePool{ID: parts[0], Backend: parts[1], Target: parts[2]}, nil
	}
	return BalancePool{}, fmt.Errorf("%w: %q is not pool or pool|backend|target", ErrBalanceInvalid, spec)
}

// parseGroupSpecs turns the CLI's flat specs into the structured fields of the input. A spec
// field that is present replaces the matching stored choice, exactly as the structured field does.
func parseGroupSpecs(in *BalanceGroupInput) error {
	if in.DefaultPoolSpec != "" {
		pool, err := parsePoolSpec(in.DefaultPoolSpec)
		if err != nil {
			return err
		}
		in.DefaultPool = &pool
	}
	if len(in.PoolSpecs) > 0 {
		in.HostPools = map[string]BalancePool{}
		for _, spec := range in.PoolSpecs {
			env, rest, ok := strings.Cut(spec, "=")
			if !ok || strings.TrimSpace(env) == "" {
				return fmt.Errorf("%w: %q is not host=pool", ErrBalanceInvalid, spec)
			}
			pool, err := parsePoolSpec(rest)
			if err != nil {
				return err
			}
			in.HostPools[strings.TrimSpace(env)] = pool
		}
	}
	if len(in.BridgeMapSpecs) > 0 {
		in.BridgeMap = map[string]string{}
		in.HostBridgeMaps = map[string]map[string]string{}
		for _, spec := range in.BridgeMapSpecs {
			scope, names := "", spec
			if env, rest, ok := strings.Cut(spec, ":"); ok {
				scope, names = strings.TrimSpace(env), rest
			}
			from, to, ok := strings.Cut(names, "=")
			if !ok {
				return fmt.Errorf("%w: %q is not [host:]source=target", ErrBalanceInvalid, spec)
			}
			from, to = strings.TrimSpace(from), strings.TrimSpace(to)
			if scope == "" {
				in.BridgeMap[from] = to
				continue
			}
			if in.HostBridgeMaps[scope] == nil {
				in.HostBridgeMaps[scope] = map[string]string{}
			}
			in.HostBridgeMaps[scope][from] = to
		}
	}
	return nil
}
