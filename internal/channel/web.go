package channel

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"strings"

	"github.com/google/uuid"

	"altalune.id/oagent/internal/kernel/authz"
	"altalune.id/oagent/internal/kernel/session"
	"altalune.id/oagent/internal/kernel/tenant"
	"altalune.id/oagent/internal/oauthgrant"
	"altalune.id/oagent/internal/web/layout"
	"altalune.id/oagent/scope"
)

// ConnectScopes are what a token connection asks GOpenWA for.
//
//nolint:gochecknoglobals // a fixed list, read by the start handler and its tests.
var ConnectScopes = []string{
	"projects:read", "devices:read", "messages:read", "messages:write", "webhooks:read", "webhooks:write", "offline_access",
}

// Connector starts an OAuth connect; *oauthgrant.Service is one.
type Connector interface {
	Begin(ctx context.Context, in oauthgrant.BeginInput) (string, error)
}

// WebOpts are the dependencies of the connect start handler.
type WebOpts struct {
	Kit       layout.Kit
	Service   *Service
	Connector Connector
}

// Web serves the connect start route; it implements web.Registrar.
type Web struct {
	kit    layout.Kit
	svc    *Service
	grants Connector
}

// NewWeb builds the handler from o.
func NewWeb(o WebOpts) *Web {
	return &Web{kit: o.Kit, svc: o.Service, grants: o.Connector}
}

// Register mounts the connect start route.
func (h *Web) Register(mux *http.ServeMux) {
	mux.HandleFunc("POST "+h.kit.Path("/channels/{connection}/connect"), h.start)
}

func (h *Web) start(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Referrer-Policy", "no-referrer")
	ctx := r.Context()
	p := session.PrincipalFrom(ctx)
	sid, ok := session.SIDFrom(ctx)
	if !ok || p.UserID == uuid.Nil || (p.Source != session.SourceLocal && p.Source != session.SourceOIDC) || p.Support != nil {
		http.Redirect(w, r, h.kit.Path("/login"), http.StatusSeeOther)
		return
	}
	if err := r.ParseForm(); err != nil {
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}
	returnTo := layout.SanitizeReturnTo(h.kit.BasePath, r.PostForm.Get("return_to"))
	if returnTo == "" || !strings.HasPrefix(returnTo, h.kit.Path("/console/")) {
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}
	c, err := h.svc.Resolve(ctx, r.PathValue("connection"))
	if IsNotFoundError(err) || (err == nil && (c.OrgID != p.ActiveOrgID || !authz.ReachWholeProject(ctx, c.OrgID, c.ProjectID))) {
		h.redirectOutcome(w, r, returnTo, string(oauthgrant.RefusedForbidden))
		return
	}
	if err != nil {
		h.kit.Fail(w, r, "channel: resolve connection", err)
		return
	}
	ctx = tenant.Into(ctx, tenant.Context{OrgID: c.OrgID, ProjectID: c.ProjectID, UserID: p.UserID})
	target, err := h.grants.Begin(ctx, oauthgrant.BeginInput{
		OrgID: c.OrgID, ProjectID: c.ProjectID, UserID: p.UserID, SessionID: sid, LoginHint: p.Email,
		Target:   oauthgrant.PendingTarget{Kind: oauthgrant.TargetChannelConnection, Ref: c.PublicID},
		Resource: APIResource(c.BaseURL), Scopes: ConnectScopes, Permission: scope.ChannelWrite, ReturnPath: returnTo,
	})
	if refused, isRefusal := errors.AsType[*oauthgrant.ConnectRefusedError](err); isRefusal {
		h.redirectOutcome(w, r, returnTo, string(refused.Reason))
		return
	}
	if err != nil {
		h.kit.Fail(w, r, "channel: start connect", err)
		return
	}
	http.Redirect(w, r, target, http.StatusSeeOther) //nolint:gosec // G710: the authorize URL the grant service built from the issuer metadata
}

func (h *Web) redirectOutcome(w http.ResponseWriter, r *http.Request, returnTo, outcome string) {
	u, err := url.Parse(returnTo)
	if err != nil {
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}
	q := u.Query()
	q.Set("connect", outcome)
	u.RawQuery = q.Encode()
	http.Redirect(w, r, u.String(), http.StatusSeeOther) //nolint:gosec // G710: a console path that passed SanitizeReturnTo, never a host
}
