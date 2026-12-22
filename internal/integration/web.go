package integration

import (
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
)

// WebOpts are the dependencies of the connect start handler.
type WebOpts struct {
	Kit     layout.Kit
	Service *Service
	Refs    Refs
}

// Web serves the connect start route; it implements web.Registrar.
type Web struct {
	kit  layout.Kit
	svc  *Service
	refs Refs
}

// NewWeb builds the handler from o.
func NewWeb(o WebOpts) *Web {
	return &Web{kit: o.Kit, svc: o.Service, refs: o.Refs}
}

// Register mounts the connect start route.
func (h *Web) Register(mux *http.ServeMux) {
	mux.HandleFunc("POST "+h.kit.Path("/integrations/{catalog}/connect"), h.start)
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
	id, orgID, found, err := h.refs.ProjectID(ctx, r.PostForm.Get("project_id"))
	if err != nil {
		h.kit.Fail(w, r, "integration: resolve project", err)
		return
	}
	if !found || orgID != p.ActiveOrgID || !authz.ReachWholeProject(ctx, orgID, id) {
		h.redirectOutcome(w, r, returnTo, string(oauthgrant.RefusedForbidden))
		return
	}
	ctx = tenant.Into(ctx, tenant.Context{OrgID: orgID, ProjectID: id, UserID: p.UserID})
	target, err := h.svc.Start(ctx, StartInput{
		OrgID: orgID, ProjectID: id, UserID: p.UserID, SessionID: sid, LoginHint: p.Email,
		CatalogID: r.PathValue("catalog"), ReturnPath: returnTo,
	})
	if refused, isRefusal := errors.AsType[*oauthgrant.ConnectRefusedError](err); isRefusal {
		h.redirectOutcome(w, r, returnTo, string(refused.Reason))
		return
	}
	if IsNotFoundError(err) {
		http.NotFound(w, r)
		return
	}
	if err != nil {
		h.kit.Fail(w, r, "integration: start connect", err)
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
