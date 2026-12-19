// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package main

import (
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"sort"
	"strings"

	"github.com/go-chi/chi/v5"

	"github.com/therealmcsparrow/mcharbor/core/apispec"
	appversion "github.com/therealmcsparrow/mcharbor/core/version"
)

// routeDumpEnv names the file the route table is written to before the process
// exits; the route-table golden test boots the real binary with it set.
const routeDumpEnv = "MCHARBOR_EMIT_ROUTES"

// routeTable walks the built router and returns one sorted line per route:
// method, pattern, the handler's function name and every middleware in order.
func routeTable(r chi.Routes) ([]string, error) {
	var lines []string
	err := chi.Walk(r, func(method, route string, h http.Handler, mws ...func(http.Handler) http.Handler) error {
		names := make([]string, 0, len(mws))
		for _, mw := range mws {
			names = append(names, funcName(mw))
		}
		for {
			ch, ok := h.(*chi.ChainHandler)
			if !ok {
				break
			}
			for _, mw := range ch.Middlewares {
				names = append(names, funcName(mw))
			}
			h = ch.Endpoint
		}
		lines = append(lines, fmt.Sprintf("%s %s -> %s [%s]", method, route, handlerName(h), strings.Join(names, ", ")))
		return nil
	})
	sort.Strings(lines)
	return lines, err
}

// writeRouteTable writes routeTable(r) to path, one route per line.
func writeRouteTable(path string, r chi.Routes) error {
	lines, err := routeTable(r)
	if err != nil {
		return err
	}
	return os.WriteFile(path, []byte(strings.Join(lines, "\n")+"\n"), 0o644)
}

func handlerName(h http.Handler) string {
	if f, ok := h.(http.HandlerFunc); ok {
		return funcName(f)
	}
	return fmt.Sprintf("%T", h)
}

func funcName(f any) string {
	v := reflect.ValueOf(f)
	if v.Kind() != reflect.Func || v.IsNil() {
		return fmt.Sprintf("%T", f)
	}
	if fn := runtime.FuncForPC(v.Pointer()); fn != nil {
		return fn.Name()
	}
	return "?"
}

// emit writes the route table or the OpenAPI document when asked to and reports that
// the process should exit instead of serving.
func (p *platform) emit(r chi.Router) (int, bool) {
	if path := os.Getenv(routeDumpEnv); path != "" {
		if err := writeRouteTable(path, r); err != nil {
			p.logger.Error("failed to write the route table", "path", path, "error", err)
			return 1, true
		}
		return 0, true
	}
	path := os.Getenv(apispec.EmitEnv)
	if path == "" {
		return 0, false
	}
	if err := apispec.WriteDocument(path, p.app.Spec, appversion.Current()); err != nil {
		p.logger.Error("failed to write OpenAPI document", "path", path, "error", err)
		return 1, true
	}
	unrecorded, err := apispec.Unrecorded(p.app.Spec, r)
	if err != nil {
		p.logger.Error("failed to walk the router for unrecorded routes", "error", err)
		return 1, true
	}
	driftPath := filepath.Join(filepath.Dir(path), "unrecorded-routes.txt")
	if err := os.WriteFile(driftPath, []byte(strings.Join(unrecorded, "\n")+"\n"), 0o644); err != nil {
		p.logger.Error("failed to write the unrecorded route list", "path", driftPath, "error", err)
		return 1, true
	}
	p.logger.Info("wrote OpenAPI document", "path", path, "operations", p.app.Spec.Len(), "unrecorded", len(unrecorded))
	return 0, true
}
