package session

import (
	"slices"

	"github.com/google/uuid"
)

// InOrg returns a token's copy acting in orgID with that org's grant, and false for an org the token is not in or a non-token.
func (p Principal) InOrg(orgID uuid.UUID) (Principal, bool) {
	grant, ok := p.Orgs[orgID]
	if p.Source != SourceToken || !ok {
		return p, false
	}
	if orgID != p.ActiveOrgID {
		p.ActiveProjectID = uuid.Nil
	}
	p.ActiveOrgID, p.Scopes = orgID, grant
	return p, true
}

// ReachesProject reports whether p may act in projectID of orgID. SECURITY: never across orgs; a key only reaches granted projects.
func (p Principal) ReachesProject(orgID, projectID uuid.UUID) bool {
	if orgID == uuid.Nil || orgID != p.ActiveOrgID {
		return false
	}
	if p.Source != SourceAPIKey || p.AllProjects {
		return true
	}
	return slices.Contains(p.ProjectIDs, projectID)
}

// ReachesWholeProject reports whether p may act across every resource of projectID, as a list or a create does.
func (p Principal) ReachesWholeProject(orgID, projectID uuid.UUID) bool {
	return p.ReachesProject(orgID, projectID) && len(p.ResourceIDs) == 0
}

// ReachesResource reports whether p may act on resourceID inside projectID of orgID.
func (p Principal) ReachesResource(orgID, projectID, resourceID uuid.UUID) bool {
	if !p.ReachesProject(orgID, projectID) {
		return false
	}
	return len(p.ResourceIDs) == 0 || slices.Contains(p.ResourceIDs, resourceID)
}
