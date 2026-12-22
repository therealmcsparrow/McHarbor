// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package cli

import (
	"context"
	"errors"
	"net"
	"net/http"
	"net/http/httputil"
	"net/url"
	"os"
	"os/signal"
	"strings"
	"time"

	"github.com/spf13/cobra"
)

// mcpPath is the one server path the signing proxy forwards.
const mcpPath = "/api/mcp"

// mcpProxyCommand serves a loopback HTTP proxy that adds the Bearer key and a per-request
// signature to MCP traffic. An MCP client configured with fixed headers cannot sign each
// request, so for a key that requires signed requests the client points here instead.
func mcpProxyCommand(g *globals) *cobra.Command {
	var listen string
	c := &cobra.Command{
		Use:   "proxy",
		Short: "Serve a local signing proxy to /api/mcp for MCP clients with a signed key",
		Long: "proxy listens on a loopback address and forwards /api/mcp to the server, adding the API key\n" +
			"and an HMAC signature to every request with MCHARBOR_SIGNING_SECRET. Point the MCP client at\n" +
			"the proxy with no Authorization header: claude mcp add --transport http mcharbor http://127.0.0.1:8765/api/mcp\n\n" +
			"Any process on this machine that can reach the port acts with the key, exactly as one that can\n" +
			"read the two environment variables could, so it only listens on loopback.",
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			if err := requireLoopback(listen); err != nil {
				return err
			}
			a, err := g.api()
			if err != nil {
				return err
			}
			if a.target.APIKey == "" || a.target.SigningSecret == "" {
				return usageError("the proxy is for a key that requires signed requests: set MCHARBOR_API_KEY and MCHARBOR_SIGNING_SECRET")
			}
			handler, err := newMCPProxy(a)
			if err != nil {
				return err
			}
			ctx, stop := signal.NotifyContext(cmd.Context(), os.Interrupt)
			defer stop()
			srv := &http.Server{Addr: listen, Handler: handler, ReadHeaderTimeout: 10 * time.Second}
			done := make(chan struct{})
			// goroutine lifecycle: ends when ctx is cancelled (Ctrl-C or the command's context).
			go func() {
				defer close(done)
				<-ctx.Done()
				shutdownCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
				defer cancel()
				warnErr(srv.Shutdown(shutdownCtx))
			}()
			emitf(g.stderr, "Signing proxy for %s on http://%s%s; add it with: claude mcp add --transport http mcharbor http://%s%s\n",
				a.target.URL, listen, mcpPath, listen, mcpPath)
			err = srv.ListenAndServe()
			stop()
			<-done
			if errors.Is(err, http.ErrServerClosed) {
				return nil
			}
			return err
		},
	}
	c.Flags().StringVar(&listen, "listen", "127.0.0.1:8765", "loopback address and port to listen on")
	return c
}

// newMCPProxy forwards /api/mcp (and below) to the server through the API's signing transport
// with the key set; every other path, and any cookie a browser might add, is dropped.
func newMCPProxy(a *API) (http.Handler, error) {
	target, err := url.Parse(strings.TrimRight(a.target.URL, "/"))
	if err != nil {
		return nil, usageError("invalid server URL %q: %v", a.target.URL, err)
	}
	rp := &httputil.ReverseProxy{
		Rewrite: func(pr *httputil.ProxyRequest) {
			pr.SetURL(target)
			pr.Out.Header.Del("Cookie")
			pr.Out.Header.Set("Authorization", "Bearer "+a.target.APIKey)
		},
		Transport:     a.http.Transport,
		FlushInterval: -1,
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != mcpPath && !strings.HasPrefix(r.URL.Path, mcpPath+"/") {
			http.NotFound(w, r)
			return
		}
		rp.ServeHTTP(w, r)
	}), nil
}

// requireLoopback refuses a listen address that is not on a loopback interface.
func requireLoopback(addr string) error {
	host, _, err := net.SplitHostPort(addr)
	if err != nil {
		return usageError("--listen must be host:port, such as 127.0.0.1:8765")
	}
	if host == "localhost" {
		return nil
	}
	ip := net.ParseIP(host)
	if ip == nil || !ip.IsLoopback() {
		return usageError("--listen must be a loopback address (127.0.0.1, ::1 or localhost): anyone who can reach the proxy acts with the key")
	}
	return nil
}
