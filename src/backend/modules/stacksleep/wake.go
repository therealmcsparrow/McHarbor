// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package stacksleep

import (
	"bytes"
	"context"
	"html/template"
	"log/slog"
	"net"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"sync/atomic"
	"time"

	"github.com/therealmcsparrow/mcharbor/core/i18n"
	"github.com/therealmcsparrow/mcharbor/core/middleware"
	"github.com/therealmcsparrow/mcharbor/core/response"
)

// WakePath is the public route the proxy's forward_auth asks before it proxies a parked route. It is
// appended to the policy's wake address, so the proxy needs to know only how to reach McHarbor.
const WakePath = "/api/stack-wake"

// WakeHeader carries the route's wake token. The proxy sets it, replacing any value a visitor sent.
const WakeHeader = "X-McHarbor-Wake"

const (
	// DefaultHoldSeconds is how long a request that is not a page load waits for its stack.
	DefaultHoldSeconds = 60
	// pageGrace is how long a page load waits before it gets the starting page; a stack that comes up
	// that fast is served straight away.
	pageGrace = 2 * time.Second
	// pageRefreshSeconds is how often the starting page reloads itself.
	pageRefreshSeconds = 3
	// hitsPerMinute bounds the requests one parked stack's token may make; every visitor of the site
	// shares it, and the page reloads every few seconds.
	hitsPerMinute = 1200
	// missesPerMinute bounds the requests one client may make with no valid token.
	missesPerMinute = 30
	// maxHeld bounds the requests held open across every stack at once; beyond it a request is answered
	// 503 with Retry-After straight away, so a burst cannot tie up McHarbor's connections.
	maxHeld = 500
)

var tokenRe = regexp.MustCompile(`^[A-Za-z0-9_-]{32,128}$`)

// Waker is the part of the controller the wake handler drives.
type Waker interface {
	Wake(ctx context.Context, stack, userID, actor, detail string) *WakeCall
}

// WakeHandler answers the proxy's forward_auth for a parked route. It is public by nature (a visitor
// carries no McHarbor session) and is closed to everything but the stack the token was minted for:
// an unknown, malformed or retired token gets a bare 404 that names nothing, and both outcomes are
// rate-limited. A 2xx lets the proxy pass the request to the stack; anything else is what the visitor sees.
type WakeHandler struct {
	st        *store
	waker     Waker
	clientKey func(*http.Request) string
	hits      *middleware.Limiter
	misses    *middleware.Limiter
	held      atomic.Int64
	maxHeld   int64
}

// NewWakeHandler builds the handler. clientKey attributes a request to a client for the miss limit.
func NewWakeHandler(st *store, waker Waker, clientKey func(*http.Request) string) *WakeHandler {
	return &WakeHandler{st: st, waker: waker, clientKey: clientKey, maxHeld: maxHeld,
		hits: middleware.NewLimiter(hitsPerMinute), misses: middleware.NewLimiter(missesPerMinute)}
}

// wantsPage reports whether the request is a browser loading a page, the only kind shown the starting page.
func wantsPage(r *http.Request) bool {
	return strings.Contains(strings.ToLower(r.Header.Get("Accept")), "text/html")
}

func (h *WakeHandler) client(r *http.Request) string {
	if h.clientKey != nil {
		if k := h.clientKey(r); k != "" {
			return k
		}
	}
	host := r.RemoteAddr
	if i := strings.LastIndexByte(host, ':'); i > 0 {
		host = host[:i]
	}
	return host
}

func (h *WakeHandler) notFound(w http.ResponseWriter, r *http.Request) {
	response.NoStore(w)
	if !h.misses.Allow(h.client(r)) {
		w.Header().Set("Retry-After", "60")
		http.Error(w, http.StatusText(http.StatusTooManyRequests), http.StatusTooManyRequests)
		return
	}
	http.Error(w, http.StatusText(http.StatusNotFound), http.StatusNotFound)
}

// HandleWake is the forward_auth target. GET /api/stack-wake
func (h *WakeHandler) HandleWake(w http.ResponseWriter, r *http.Request) {
	token := r.Header.Get(WakeHeader)
	if !tokenRe.MatchString(token) {
		h.notFound(w, r)
		return
	}
	rec, err := h.st.byToken(r.Context(), hashToken(token))
	if err != nil {
		h.notFound(w, r)
		return
	}
	if !h.hits.Allow(rec.ID) {
		h.starting(w, r, rec, 10)
		return
	}
	if rec.State == StateAwake {
		// The routes are being given back; until the proxy reloads, let the request through.
		w.WriteHeader(http.StatusNoContent)
		return
	}
	call := h.waker.Wake(r.Context(), rec.StackName, "", actorSleep, wakeDetail(r, h.client(r)))
	hold := time.Duration(rec.HoldSeconds) * time.Second
	if hold <= 0 {
		hold = DefaultHoldSeconds * time.Second
	}
	page := wantsPage(r)
	if page {
		hold = pageGrace
	}
	if h.held.Add(1) > h.maxHeld {
		h.held.Add(-1)
		h.starting(w, r, rec, retryAfter(page))
		return
	}
	defer h.held.Add(-1)
	timer := time.NewTimer(hold)
	defer timer.Stop()
	select {
	case <-call.Done():
		if call.Err() == nil {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		h.starting(w, r, rec, 30)
	case <-timer.C:
		h.starting(w, r, rec, retryAfter(page))
	case <-r.Context().Done():
	}
}

// wakeDetail is the audit detail of a wake a request caused: the client McHarbor attributes it to (the
// proxy, unless the proxy is a trusted one) and, as claimedClientIp, the visitor address the proxy passes
// on, which nothing verifies. It is kept only when it parses as an address, so nothing a visitor typed
// reaches the audit log.
func wakeDetail(r *http.Request, client string) string {
	detail := "trigger=request client=" + client
	first, _, _ := strings.Cut(r.Header.Get("X-Forwarded-For"), ",")
	if ip := net.ParseIP(strings.TrimSpace(first)); ip != nil {
		detail += " claimedClientIp=" + ip.String()
	}
	return detail
}

func retryAfter(page bool) int {
	if page {
		return pageRefreshSeconds
	}
	return 5
}

// starting answers 503 with Retry-After: the starting page for a browser, the module's i18n envelope for
// anything else. Neither carries anything but the stack's name, which the visitor's own hostname leads to.
func (h *WakeHandler) starting(w http.ResponseWriter, r *http.Request, rec Record, retry int) {
	response.NoStore(w)
	w.Header().Set("Retry-After", strconv.Itoa(retry))
	if !wantsPage(r) {
		response.ServiceUnavailableCode(w, r, ErrSleepStarting)
		return
	}
	lang := i18n.ParseAcceptLanguage(r.Header.Get("Accept-Language"))
	body, err := renderPage(lang, rec.StackName)
	if err != nil {
		response.ServiceUnavailableCode(w, r, ErrSleepStarting)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Content-Security-Policy", "default-src 'none'; style-src 'unsafe-inline'")
	w.Header().Set("X-Robots-Tag", "noindex")
	w.WriteHeader(http.StatusServiceUnavailable)
	if _, err := w.Write(body); err != nil {
		slog.Debug("stacksleep: writing the starting page failed", "error", err)
	}
}

var pageTemplate = template.Must(template.New("starting").Parse(`<!doctype html>
<html lang="{{.Lang}}">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<meta http-equiv="refresh" content="{{.Refresh}}">
<title>{{.Title}}</title>
<style>
body{margin:0;min-height:100vh;display:flex;align-items:center;justify-content:center;font-family:system-ui,sans-serif;background:#0f1115;color:#e6e8eb}
main{max-width:32rem;padding:2rem;text-align:center}
h1{font-size:1.4rem;font-weight:600;margin:0 0 .75rem}
p{color:#a3a9b3;line-height:1.5;margin:0}
.dot{width:.6rem;height:.6rem;border-radius:50%;background:#7dd3a8;display:inline-block;margin-bottom:1.25rem;animation:p 1.2s ease-in-out infinite}
@keyframes p{50%{opacity:.25}}
@media (prefers-reduced-motion:reduce){.dot{animation:none}}
</style>
</head>
<body>
<main role="status" aria-live="polite">
<span class="dot" aria-hidden="true"></span>
<h1>{{.Title}}</h1>
<p>{{.Body}}</p>
</main>
</body>
</html>
`))

// renderPage writes the starting page in lang. The stack name is escaped by the template.
func renderPage(lang i18n.Lang, stack string) ([]byte, error) {
	var b bytes.Buffer
	err := pageTemplate.Execute(&b, map[string]any{
		"Lang": string(lang), "Refresh": pageRefreshSeconds,
		"Title": i18n.Tf(lang, MsgSleepPageTitle, stack), "Body": i18n.T(lang, MsgSleepPageBody),
	})
	return b.Bytes(), err
}
