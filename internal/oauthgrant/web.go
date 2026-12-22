package oauthgrant

import (
	"errors"
	"net/http"
	"net/url"

	"github.com/google/uuid"

	"altalune.id/oagent/internal/kernel/session"
	"altalune.id/oagent/internal/web/layout"
)

// Web serves the OAuth connect callback; it implements web.Registrar.
type Web struct {
	kit layout.Kit
	svc *Service
}

// Register mounts the callback route.
func (h *Web) Register(mux *http.ServeMux) {
	mux.HandleFunc("GET "+h.kit.Path(CallbackPath), h.callback)
}

func (h *Web) callback(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Referrer-Policy", "no-referrer")
	ctx := r.Context()
	p := session.PrincipalFrom(ctx)
	sid, ok := session.SIDFrom(ctx)
	if !ok || p.UserID == uuid.Nil || (p.Source != session.SourceLocal && p.Source != session.SourceOIDC) || p.Support != nil {
		http.Redirect(w, r, h.kit.Path("/login"), http.StatusSeeOther)
		return
	}
	returnPath, err := h.svc.Complete(ctx, sid, p.UserID, r.URL.Query())
	outcome := "ok"
	if err != nil {
		outcome = string(RefusedFailed)
		if refused, isRefusal := errors.AsType[*ConnectRefusedError](err); isRefusal {
			outcome = string(refused.Reason)
		} else if h.svc.unexpected != nil {
			_ = h.svc.unexpected(ctx, "oauthgrant: connect callback", err)
		}
	}
	if returnPath == "" {
		http.Redirect(w, r, h.kit.Path("/console/"), http.StatusSeeOther)
		return
	}
	u, err := url.Parse(returnPath)
	if err != nil || u.Scheme != "" || u.Host != "" {
		http.Redirect(w, r, h.kit.Path("/console/"), http.StatusSeeOther)
		return
	}
	q := u.Query()
	q.Set("connect", outcome)
	u.RawQuery = q.Encode()
	http.Redirect(w, r, u.String(), http.StatusSeeOther) //nolint:gosec // G710: a local path from the pending row, never a host
}
