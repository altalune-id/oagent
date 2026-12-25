package widget

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"

	"altalune.id/oagent/apperror"
	"altalune.id/oagent/internal/kernel/ratelimit"
	"altalune.id/oagent/internal/web/layout"
	"altalune.id/oagent/internal/widget/views"
)

// Embed returns the widget with key and a fresh ticket for its iframe page; one that is off reads as not found.
func (s *Service) Embed(ctx context.Context, key string) (*Widget, string, error) {
	if !validPublicID(key) {
		return nil, "", &NotFoundError{}
	}
	ctx, w, err := s.byKey(ctx, key)
	if err != nil {
		return nil, "", err
	}
	if !w.Enabled || !s.usableSecret {
		return nil, "", &NotFoundError{}
	}
	ticket, err := s.EmbedTicket(ctx, w)
	return w, ticket, err
}

// WebOpts configures the iframe page.
type WebOpts struct {
	Service *Service
	// Limiter counts visits per client IP; nil counts nothing.
	Limiter          ratelimit.Limiter
	TrustedProxyHops int
	ClientIPHeader   string
	// EmbedHost is widget.embedHost; "" leaves the direct link off.
	EmbedHost string
	// Cloud refuses the page without an EmbedHost.
	Cloud bool
	// BasePath is where oagent is mounted and Script the URL of the widget's bundle.
	BasePath, Script string
	Unexpected       apperror.UnexpectedFunc
}

// Web serves the iframe page at /{widget}.
type Web struct{ o WebOpts }

// NewWeb binds the iframe page to its options.
func NewWeb(o WebOpts) *Web { return &Web{o: o} }

// ServeHTTP answers one iframe page, framed only by the widget's sites.
func (h *Web) ServeHTTP(rw http.ResponseWriter, r *http.Request) {
	rw.Header().Set("Cache-Control", "no-store")
	if !h.counted(rw, r) {
		return
	}
	if h.o.Cloud && h.o.EmbedHost == "" {
		http.Error(rw, "The iframe form is not available on this server.", http.StatusForbidden)
		return
	}
	w, ticket, err := h.o.Service.Embed(r.Context(), strings.TrimPrefix(r.URL.Path, "/"))
	if IsNotFoundError(err) {
		http.NotFound(rw, r)
		return
	}
	if err != nil {
		h.fail(rw, r, err)
		return
	}
	// SECURITY: frame-ancestors says nothing about a page opened on its own, which only the direct link allows.
	// NOTE: a browser that sends no Sec-Fetch-Dest, such as Safari before 16.4, is refused like a page on its own.
	if r.Header.Get("Sec-Fetch-Dest") != "iframe" && (!w.DirectLink || h.o.EmbedHost == "") {
		http.Error(rw, "This chat only opens inside the website it belongs to.", http.StatusForbidden)
		return
	}
	nonce := make([]byte, 16)
	if _, err := rand.Read(nonce); err != nil {
		h.fail(rw, r, err)
		return
	}
	data := views.EmbedData{
		Widget: w.PublicID, Ticket: ticket, Base: h.o.BasePath, Script: h.o.Script,
		Origins: strings.Join(framers(w), " "), TTL: strconv.Itoa(int(ticketLife.Seconds())), Nonce: base64.RawURLEncoding.EncodeToString(nonce),
	}
	rw.Header().Del("X-Frame-Options")
	rw.Header().Set("Content-Security-Policy", embedPolicy(w, data.Nonce))
	rw.Header().Set("Content-Type", "text/html; charset=utf-8")
	if err := views.Embed(data).Render(r.Context(), rw); err != nil {
		h.report(r.Context(), err)
	}
}

// SECURITY: a stored value is checked again here, so none can add a source or a directive.
func framers(w *Widget) []string {
	return slices.DeleteFunc(slices.Clone(w.AllowedOrigins), func(o string) bool { return checkOrigin(o) != nil })
}

func embedPolicy(w *Widget, nonce string) string {
	ancestors, images := "'none'", "'none'"
	if origins := framers(w); len(origins) > 0 {
		ancestors = strings.Join(origins, " ")
	}
	if u, err := url.Parse(w.Config.LogoURL); err == nil && u.Scheme == "https" && checkOrigin("https://"+u.Host) == nil {
		images = "https://" + u.Host
	}
	return "default-src 'none'; script-src 'self'; style-src 'nonce-" + nonce + "'; connect-src 'self'; img-src " + images +
		"; base-uri 'none'; form-action 'none'; object-src 'none'; frame-ancestors " + ancestors
}

func (h *Web) counted(rw http.ResponseWriter, r *http.Request) bool {
	if h.o.Limiter == nil {
		return true
	}
	rule := Limits().ConfigIP
	ip := layout.ClientIP(r, h.o.ClientIPHeader, h.o.TrustedProxyHops)
	res, err := h.o.Limiter.Allow(r.Context(), ratelimit.Key(rule, ratelimit.IPSubject(ip)), rule)
	if err != nil {
		h.fail(rw, r, err)
		return false
	}
	if res.Allowed {
		return true
	}
	rw.Header().Set("Retry-After", strconv.Itoa(res.RetryAfterSeconds()))
	http.Error(rw, "Too many requests. Try again shortly.", http.StatusTooManyRequests)
	return false
}

// SECURITY: the cause is reported and never written to the page.
func (h *Web) fail(rw http.ResponseWriter, r *http.Request, err error) {
	h.report(r.Context(), err)
	http.Error(rw, "Something went wrong.", http.StatusInternalServerError)
}

func (h *Web) report(ctx context.Context, err error) {
	if h.o.Unexpected != nil {
		_ = h.o.Unexpected(ctx, "widget: embed page", err)
	}
}
