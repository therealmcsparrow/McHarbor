// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package main

import (
	"fmt"
	"net/http"
	"os"
	"reflect"
	"runtime"
	"sort"
	"strings"

	"github.com/go-chi/chi/v5"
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
