package dataplane

import (
	"context"
	"net/http"

	"github.com/google/uuid"

	"altalune.id/oagent/internal/enduser"
	"altalune.id/oagent/internal/kernel/authz"
	"altalune.id/oagent/internal/kernel/session"
	"altalune.id/oagent/internal/kernel/tenant"
	"altalune.id/oagent/internal/run"
	"altalune.id/oagent/scope"
)

type door interface {
	admit(r *http.Request, permission string) (caller, error)
}

// Actor is the end-user identity a door speaks as.
type Actor struct{ Kind, Value string }

func apiUser(value string) Actor { return Actor{Kind: string(enduser.KindAPIUser), Value: value} }

type caller struct {
	ctx     context.Context
	agent   AgentRef
	actor   Actor
	threads run.ThreadScope
	grants  []string
	draftBy uuid.UUID
	quota   *run.RunQuota
}

// SECURITY: the actor is checked before any body or lookup, so a bad header answers the same whether the run exists.
type keyDoor struct{ h *Handler }

func (d keyDoor) admit(r *http.Request, permission string) (caller, error) {
	p, err := d.h.authenticateKey(r)
	if err != nil {
		return caller{}, err
	}
	return d.as(r, p, permission, r.PathValue("agent"))
}

func (d keyDoor) as(r *http.Request, p session.Principal, permission, agent string) (caller, error) {
	c, err := d.h.reachAgent(session.PrincipalInto(r.Context(), p), p, permission, agent)
	if err != nil {
		return caller{}, err
	}
	actor, err := d.actorValue(c.ctx, r, p)
	if err != nil {
		return caller{}, err
	}
	c.actor, c.threads = apiUser(actor), run.ThreadScope{Kind: run.ThreadKindAPI}
	return c, nil
}

// SECURITY: the signed-in member acts as person:<their public id>; an unreached agent is not found, a missing permission forbidden.
type memberDoor struct{ h *Handler }

func (d memberDoor) admit(r *http.Request, permission string) (caller, error) {
	if err := d.h.d.Limits.ip(r, d.h.d.Limits.PerIP); err != nil {
		return caller{}, err
	}
	p := session.PrincipalFrom(r.Context())
	if !p.IsPerson() {
		return caller{}, errNoSession
	}
	if err := d.h.d.Limits.person(r.Context(), p.UserID.String()); err != nil {
		return caller{}, err
	}
	c, err := d.h.reachAgent(r.Context(), p, permission, r.PathValue("agent"))
	if err != nil {
		return caller{}, err
	}
	id, err := d.h.d.Names.UserPublicID(c.ctx, p.UserID)
	if err != nil {
		return caller{}, err
	}
	c.actor, c.threads, c.draftBy = apiUser("person:"+id), run.ThreadScope{Kind: run.ThreadKindTry}, p.UserID
	return c, nil
}

func (h *Handler) reachAgent(ctx context.Context, p session.Principal, permission, agent string) (caller, error) {
	ref, found, err := h.d.Agents.Resolve(ctx, agent)
	if err != nil {
		return caller{}, err
	}
	// SECURITY: an agent of another org or project, or one the key does not reach, is not found, never forbidden.
	if !found || ref.OrgID != p.ActiveOrgID || !authz.ReachResource(ctx, ref.OrgID, ref.ProjectID, ref.ID) {
		return caller{}, errAgentNotFound
	}
	if !scope.Grants(p.Scopes, permission) {
		return caller{}, forbidden(permission)
	}
	ctx = tenant.Into(ctx, tenant.Context{OrgID: ref.OrgID, ProjectID: ref.ProjectID})
	return caller{ctx: ctx, agent: ref, grants: p.Scopes}, nil
}
