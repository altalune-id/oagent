package dataplane

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"

	"github.com/google/uuid"

	"altalune.id/oagent/apperror"
	"altalune.id/oagent/internal/enduser"
	"altalune.id/oagent/internal/kernel/authn"
	"altalune.id/oagent/internal/kernel/authz"
	"altalune.id/oagent/internal/kernel/session"
	"altalune.id/oagent/internal/kernel/tenant"
	"altalune.id/oagent/internal/run"
	"altalune.id/oagent/internal/widget"
	"altalune.id/oagent/scope"
)

const maxWidgetBody = 4 << 10

func (h *Handler) registerWidgets(mux *http.ServeMux, basePath string) {
	door := widgetDoor{h}
	routes := http.NewServeMux()
	prefix := basePath + "/api/v1/widget/{widget}"
	routes.HandleFunc("GET "+prefix+"/config", h.getWidgetConfig)
	routes.HandleFunc("POST "+prefix+"/sessions", h.postWidgetSession)
	routes.HandleFunc("GET "+prefix+"/session", h.getWidgetSession)
	routes.HandleFunc("POST "+prefix+"/logout", h.postWidgetLogout)
	routes.HandleFunc("POST "+prefix+"/runs", h.postRuns(door))
	routes.HandleFunc("GET "+prefix+"/runs/{run}", h.getRun(door))
	routes.HandleFunc("POST "+prefix+"/runs/{run}/cancel", h.cancelRun(door))
	routes.HandleFunc("GET "+prefix+"/threads/{thread}/messages", h.getMessages(door))
	mux.Handle(basePath+"/api/v1/widget/", widgetCORS(routes))
	mux.HandleFunc("POST "+basePath+"/api/v1/widget-tokens", h.postWidgetToken)
}

// SECURITY: any origin, never credentials: the token is the credential, and the origin list is enforced at the session mint.
func widgetCORS(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("Access-Control-Allow-Origin", "*")
		h.Set("Access-Control-Expose-Headers", "Retry-After, X-Request-Id")
		if r.Method != http.MethodOptions {
			next.ServeHTTP(w, r)
			return
		}
		h.Set("Access-Control-Allow-Methods", "GET, POST")
		h.Set("Access-Control-Allow-Headers", "Authorization, Content-Type, "+IdempotencyHeader)
		h.Set("Access-Control-Max-Age", "600")
		w.WriteHeader(http.StatusNoContent)
	})
}

func (h *Handler) getWidgetConfig(w http.ResponseWriter, r *http.Request) {
	rules, key := widget.Limits(), r.PathValue("widget")
	err := h.d.WidgetLimits.ip(r, rules.ConfigIP)
	if err == nil {
		err = h.d.WidgetLimits.allow(r.Context(), rules.ConfigWidget, widgetLimitKey(key))
	}
	if err != nil {
		h.writeError(w, r, err)
		return
	}
	cfg, err := h.d.Widgets.Config(r.Context(), key)
	if err != nil {
		h.writeError(w, r, err)
		return
	}
	body, err := json.Marshal(cfg)
	if err != nil {
		h.writeError(w, r, err)
		return
	}
	etag := `"` + digest(string(body)) + `"`
	w.Header().Set("ETag", etag)
	w.Header().Set("Cache-Control", "public, max-age=60")
	if r.Header.Get("If-None-Match") == etag {
		w.WriteHeader(http.StatusNotModified)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_, _ = w.Write(body)
}

// NOTE: a strict object of at most 4 KiB; an empty body reads as {}.
func decodeSmall(r *http.Request, v any) error {
	dec := json.NewDecoder(http.MaxBytesReader(nil, r.Body, maxWidgetBody))
	dec.DisallowUnknownFields()
	err := dec.Decode(v)
	if errors.Is(err, io.EOF) {
		return nil
	}
	if err == nil && !errors.Is(dec.Decode(&struct{}{}), io.EOF) {
		err = errNotObject
	}
	if err == nil {
		return nil
	}
	if _, ok := errors.AsType[*http.MaxBytesError](err); ok {
		return withStatus(http.StatusRequestEntityTooLarge, errBodyTooLarge)
	}
	return invalid("body", apperror.FieldInvalid)
}

type widgetSessionView struct {
	Token     string `json:"token"`
	ExpiresIn int32  `json:"expires_in"`
	Visitor   string `json:"visitor,omitempty"`
	Epoch     int32  `json:"epoch"`
	Identity  string `json:"identity"`
}

type widgetTokenView struct {
	Token     string `json:"token"`
	ExpiresIn int32  `json:"expires_in"`
}

type widgetVisitorView struct {
	Epoch    int32  `json:"epoch"`
	Identity string `json:"identity"`
}

// SECURITY: names the visitor of a live token and nothing else: no token, no write.
func (h *Handler) getWidgetSession(w http.ResponseWriter, r *http.Request) {
	a, err := widgetDoor{h}.visitor(r)
	if err != nil {
		h.writeError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, widgetVisitorView{Epoch: a.Widget.TokenEpoch, Identity: a.Identity})
}

func (h *Handler) postWidgetSession(w http.ResponseWriter, r *http.Request) {
	g, err := h.startWidgetSession(r)
	if err != nil {
		h.writeError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, widgetSessionView(g))
}

func (h *Handler) startWidgetSession(r *http.Request) (widget.Grant, error) {
	rules, key := widget.Limits(), r.PathValue("widget")
	if err := h.d.WidgetLimits.ip(r, rules.SessionIP); err != nil {
		return widget.Grant{}, err
	}
	var in struct {
		Visitor string `json:"visitor"`
		Actor   string `json:"actor"`
		Ticket  string `json:"ticket"`
	}
	if err := decodeSmall(r, &in); err != nil {
		return widget.Grant{}, err
	}
	if err := h.d.WidgetLimits.allow(r.Context(), rules.SessionWidget, widgetLimitKey(key)); err != nil {
		return widget.Grant{}, err
	}
	if in.Visitor != "" {
		// SECURITY: hashed, so no limiter key holds a visitor secret.
		if err := h.d.WidgetLimits.allow(r.Context(), rules.SessionSecret, "secret:"+digest(in.Visitor)); err != nil {
			return widget.Grant{}, err
		}
	}
	origin := r.Header.Get("Origin")
	if len(r.Header.Values("Origin")) > 1 {
		origin = "null"
	}
	return h.d.Widgets.StartSession(r.Context(), key, widget.SessionRequest{
		Origin: origin, Ticket: in.Ticket, Visitor: in.Visitor, Actor: in.Actor,
	})
}

func (h *Handler) postWidgetLogout(w http.ResponseWriter, r *http.Request) {
	if err := h.logoutWidget(r); err != nil {
		h.writeError(w, r, err)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(http.StatusNoContent)
}

// SECURITY: revoked before the runs are cancelled; only a proven visitor or one with chats is stored.
func (h *Handler) logoutWidget(r *http.Request) error {
	if err := h.d.WidgetLimits.ip(r, widget.Limits().LogoutIP); err != nil {
		return err
	}
	var in struct {
		Visitor string `json:"visitor"`
	}
	if err := decodeSmall(r, &in); err != nil {
		return err
	}
	// NOTE: a browser that leaves must not leave the logout half done.
	ctx, cancel := context.WithTimeout(context.WithoutCancel(r.Context()), widget.LogoutTimeout)
	defer cancel()
	d, err := h.d.Widgets.Departing(ctx, r.PathValue("widget"), bearer(r), in.Visitor)
	if err != nil || d == nil {
		return err
	}
	l := newLeavingVisitor(ctx, *d)
	known, _, err := h.d.Store.VisitorRuns(l.ctx, d.Widget.ID, l.identity)
	// SECURITY: a proven visitor is revoked whatever the lookup says.
	if d.Proven || known {
		revoked := h.d.Widgets.Revoke(l.ctx, *d)
		l.revoked = revoked == nil
		err = errors.Join(err, revoked)
	}
	return errors.Join(err, h.cancelVisitorRuns(l))
}

type leavingVisitor struct {
	ctx      context.Context
	visitor  widget.Departing
	identity run.VisitorIdentity
	revoked  bool
}

func newLeavingVisitor(ctx context.Context, d widget.Departing) *leavingVisitor {
	identity := d.Kind.Identity(d.Value)
	return &leavingVisitor{
		ctx:      tenant.Into(ctx, tenant.Context{OrgID: d.Widget.OrgID, ProjectID: d.Widget.ProjectID}),
		visitor:  d,
		identity: run.VisitorIdentity{Kind: string(identity.Kind), Value: identity.Value, Prefix: d.Prefix},
	}
}

// NOTE: listed after the revocation; a chat that shows up only now is revoked and listed again. A POST already past the door may still run.
func (h *Handler) cancelVisitorRuns(l *leavingVisitor) error {
	id := l.visitor.Widget.ID
	known, open, err := h.d.Store.VisitorRuns(l.ctx, id, l.identity)
	if err != nil {
		return err
	}
	if known && !l.revoked {
		if err := h.d.Widgets.Revoke(l.ctx, l.visitor); err != nil {
			return err
		}
		if _, open, err = h.d.Store.VisitorRuns(l.ctx, id, l.identity); err != nil {
			return err
		}
	}
	var errs []error
	for _, runID := range open {
		errs = append(errs, h.d.Canceller.Cancel(l.ctx, runID))
	}
	return errors.Join(errs...)
}

func (h *Handler) postWidgetToken(w http.ResponseWriter, r *http.Request) {
	g, err := h.mintWidgetToken(r)
	if err != nil {
		h.writeError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, widgetTokenView{Token: g.Token, ExpiresIn: g.ExpiresIn})
}

// SECURITY: a project or org key holding widget:mint, and only for a widget whose agent it reaches; anything else is not found.
func (h *Handler) mintWidgetToken(r *http.Request) (widget.Grant, error) {
	p, err := h.authenticateKey(r)
	if err != nil {
		return widget.Grant{}, err
	}
	if p.OwnerID != uuid.Nil || !scope.Grants(p.Scopes, scope.WidgetMint) {
		return widget.Grant{}, forbidden(scope.WidgetMint)
	}
	var in struct {
		Widget string `json:"widget"`
		User   string `json:"user"`
	}
	if err := decodeSmall(r, &in); err != nil {
		return widget.Grant{}, err
	}
	if !enduser.ValidClaimedID(in.User) {
		return widget.Grant{}, invalid("user", apperror.FieldInvalidFormat)
	}
	ref, err := h.d.Widgets.Resolve(r.Context(), in.Widget)
	if widget.IsNotFoundError(err) {
		return widget.Grant{}, h.d.Widgets.RefuseMint(r.Context(), in.Widget, widget.RefusedUnknown)
	}
	if err != nil {
		return widget.Grant{}, err
	}
	ctx := session.PrincipalInto(r.Context(), p)
	if ref.OrgID != p.ActiveOrgID || !authz.ReachResource(ctx, ref.OrgID, ref.ProjectID, ref.AgentID) {
		return widget.Grant{}, h.d.Widgets.RefuseMint(r.Context(), in.Widget, widget.RefusedUnreachable)
	}
	return h.d.Widgets.IssueSigned(ctx, ref, in.User)
}

func (h *Handler) authenticateKey(r *http.Request) (session.Principal, error) {
	if err := h.d.Limits.ip(r, h.d.Limits.PerIP); err != nil {
		return session.Principal{}, err
	}
	cred, present := authn.FromHeader(r.Header, h.d.KeyPrefix, nil)
	if !present || cred.Kind != authn.KindAPIKey {
		return session.Principal{}, errNoKey
	}
	p, err := h.d.Keys.Authenticate(r.Context(), cred)
	if err != nil {
		return session.Principal{}, err
	}
	if err := h.d.Limits.key(r.Context(), p.KeyID.String()); err != nil {
		return session.Principal{}, err
	}
	return p, nil
}
