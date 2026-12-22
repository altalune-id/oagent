package authz

import (
	"context"
	"slices"

	"github.com/google/uuid"

	"altalune.id/oagent/internal/kernel/session"
	"altalune.id/oagent/scope"
)

type requiredKey struct{}

// WithRequired returns ctx carrying the permissions a call needs, which a token's reach checks per org; markers add nothing.
func WithRequired(ctx context.Context, perms []string) context.Context {
	markers := []string{AnyAuthenticated, PersonOnly, StaffOnly, NoToken}
	need := slices.DeleteFunc(slices.Clone(perms), func(p string) bool { return slices.Contains(markers, p) })
	if len(need) == 0 {
		return ctx
	}
	return context.WithValue(ctx, requiredKey{}, need)
}

// SECURITY: a token reaches orgID only when that org's grant covers every permission on ctx; with none on ctx, only its active org.
func acting(ctx context.Context, orgID uuid.UUID) session.Principal {
	p := session.PrincipalFrom(ctx)
	need, ok := ctx.Value(requiredKey{}).([]string)
	if p.Source != session.SourceToken || !ok {
		return p
	}
	inOrg, ok := p.InOrg(orgID)
	if !ok || slices.ContainsFunc(need, func(perm string) bool { return !scope.Grants(inOrg.Scopes, perm) }) {
		return session.Principal{}
	}
	return inOrg
}

// ReachOrg reports whether the caller in ctx may read inside orgID. SECURITY: no Principal reaches nothing.
func ReachOrg(ctx context.Context, orgID uuid.UUID) bool {
	p := acting(ctx, orgID)
	return trusted(p) || (orgID != uuid.Nil && orgID == p.ActiveOrgID)
}

// ReachWholeOrg reports whether the caller in ctx may act across all of orgID, as an org-level write does.
func ReachWholeOrg(ctx context.Context, orgID uuid.UUID) bool {
	p := acting(ctx, orgID)
	if trusted(p) {
		return true
	}
	if !ReachOrg(ctx, orgID) {
		return false
	}
	return p.Source != session.SourceAPIKey || (p.AllProjects && len(p.ResourceIDs) == 0)
}

// ReachProject reports whether the caller in ctx may act in projectID of orgID.
func ReachProject(ctx context.Context, orgID, projectID uuid.UUID) bool {
	p := acting(ctx, orgID)
	return trusted(p) || p.ReachesProject(orgID, projectID)
}

// ReachWholeProject reports whether the caller in ctx may act across every resource of projectID, as a create does.
func ReachWholeProject(ctx context.Context, orgID, projectID uuid.UUID) bool {
	p := acting(ctx, orgID)
	return trusted(p) || p.ReachesWholeProject(orgID, projectID)
}

// ReachResource reports whether the caller in ctx may act on resourceID inside projectID of orgID.
func ReachResource(ctx context.Context, orgID, projectID, resourceID uuid.UUID) bool {
	p := acting(ctx, orgID)
	return trusted(p) || p.ReachesResource(orgID, projectID, resourceID)
}

// SECURITY: a person reaches only their active org; operators reach every org and keys are never operators.
func trusted(p session.Principal) bool {
	return p.Operator
}
