// Package authz answers whether a Principal may perform a permission.
package authz

import (
	"context"

	"altalune.id/oagent/internal/kernel/session"
	"altalune.id/oagent/internal/kernel/tenant"
	"altalune.id/oagent/scope"
)

// AnyAuthenticated marks a procedure every signed-in credential may call.
const AnyAuthenticated = "@authenticated"

// PersonOnly marks a procedure only a signed-in person may call: never a key, basic auth or the system.
const PersonOnly = "@person"

// Admits reports whether p holds permission in any org it acts in. SECURITY: an empty permission is an unmapped procedure and is denied.
func Admits(p session.Principal, permission string) bool {
	return holds(p, permission, func() bool {
		if scope.Grants(p.Scopes, permission) {
			return true
		}
		for _, grant := range p.Orgs {
			if scope.Grants(grant, permission) {
				return true
			}
		}
		return false
	})
}

// Allowed reports whether the Principal in ctx holds permission; a token holds only what the tenant org on ctx grants it.
func Allowed(ctx context.Context, permission string) bool {
	p := session.PrincipalFrom(ctx)
	return holds(p, permission, func() bool {
		if p.Source != session.SourceToken {
			return scope.Grants(p.Scopes, permission)
		}
		inOrg, ok := p.InOrg(tenant.Peek(ctx).OrgID)
		return ok && scope.Grants(inOrg.Scopes, permission)
	})
}

func holds(p session.Principal, permission string, grants func() bool) bool {
	if p.Source == "" || permission == "" {
		return false
	}
	if permission == AnyAuthenticated {
		return true
	}
	if permission == PersonOnly {
		return p.IsPerson()
	}
	if !scope.Holds(permission, heldBy(p.Source)) {
		return false
	}
	if p.Operator {
		return true
	}
	return grants()
}

// Require returns a *ForbiddenError unless the Principal in ctx holds permission.
func Require(ctx context.Context, permission string) error {
	if !Allowed(ctx, permission) {
		return &ForbiddenError{Permission: permission}
	}
	return nil
}

func heldBy(source session.Source) scope.Holder {
	switch source {
	case session.SourceAPIKey, session.SourceSystem:
		return scope.HolderAny
	case session.SourceToken:
		return scope.HolderPerson
	}
	return scope.HolderConsole
}
