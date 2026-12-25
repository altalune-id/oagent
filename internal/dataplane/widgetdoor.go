package dataplane

import (
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"strings"

	"altalune.id/oagent/internal/kernel/tenant"
	"altalune.id/oagent/internal/run"
	"altalune.id/oagent/internal/widget"
	"altalune.id/oagent/scope"
)

// SECURITY: the session token is the only credential; it admits one visitor to its own widget's threads and nothing else.
type widgetDoor struct{ h *Handler }

// SECURITY: every route that takes a session token admits its visitor here.
func (d widgetDoor) visitor(r *http.Request) (widget.Admission, error) {
	rules := widget.Limits()
	if err := d.h.d.WidgetLimits.ip(r, rules.RunIP); err != nil {
		return widget.Admission{}, err
	}
	claims, err := d.h.d.Widgets.Verify(r.Context(), r.PathValue("widget"), bearer(r))
	if err != nil {
		return widget.Admission{}, err
	}
	// SECURITY: the visitor is charged first, so one token cannot spend the widget's count; hashed, so no limiter key holds an actor id.
	visitor := "visitor:" + digest(claims.Widget+"\x00"+string(claims.Kind)+"\x00"+claims.Value)
	if err := d.h.d.WidgetLimits.allow(r.Context(), rules.RunVisitor, visitor); err != nil {
		return widget.Admission{}, err
	}
	if err := d.h.d.WidgetLimits.allow(r.Context(), rules.RunWidget, widgetLimitKey(claims.Widget)); err != nil {
		return widget.Admission{}, err
	}
	return d.h.d.Widgets.Admit(r.Context(), claims)
}

func (d widgetDoor) admit(r *http.Request, permission string) (caller, error) {
	a, err := d.visitor(r)
	if err != nil {
		return caller{}, err
	}
	grants := widgetGrants(a.Kind)
	if !scope.Grants(grants, permission) {
		return caller{}, forbidden(permission)
	}
	ctx := tenant.Into(r.Context(), tenant.Context{OrgID: a.Widget.OrgID, ProjectID: a.Widget.ProjectID})
	published, err := d.h.d.Agents.Published(ctx, a.Widget.AgentID)
	if err != nil {
		return caller{}, err
	}
	identity := a.Kind.Identity(a.Value)
	c := caller{
		ctx: ctx, grants: grants,
		agent:   AgentRef{ID: a.Widget.AgentID, OrgID: a.Widget.OrgID, ProjectID: a.Widget.ProjectID, Draft: !published},
		actor:   Actor{Kind: string(identity.Kind), Value: identity.Value},
		threads: run.ThreadScope{Kind: run.ThreadKindWidget, WidgetID: a.Widget.ID, Visitor: string(a.Kind)},
	}
	if a.Kind == widget.VisitorAnonymous {
		c.quota = &run.RunQuota{WidgetID: a.Widget.ID}
		if limit := a.Widget.DailyRunCap; limit != nil {
			c.quota.Cap = int(*limit)
		}
	}
	return c, nil
}

// SECURITY: fixed per kind; only a signed-in user may decide an approval.
func widgetGrants(kind widget.VisitorKind) []string {
	grants := []string{scope.RunCreate, scope.RunRead}
	if kind == widget.VisitorSigned {
		grants = append(grants, scope.ApprovalDecide)
	}
	return grants
}

// SECURITY: the id comes off the path before any login, so the limiter keeps a digest and never the raw value.
func widgetLimitKey(id string) string { return "widget:" + digest(id) }

func bearer(r *http.Request) string {
	scheme, token, _ := strings.Cut(strings.TrimSpace(r.Header.Get("Authorization")), " ")
	if !strings.EqualFold(scheme, "Bearer") {
		return ""
	}
	return strings.TrimSpace(token)
}

func digest(s string) string {
	sum := sha256.Sum256([]byte(s))
	return hex.EncodeToString(sum[:])
}
