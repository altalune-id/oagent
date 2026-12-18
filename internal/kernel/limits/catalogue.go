package limits

import "slices"

const (
	// UserOrgsCreated limits the orgs one person creates.
	UserOrgsCreated Key = "user.orgs_created"
	// UserOrgsJoined limits the orgs one person belongs to, the system org aside.
	UserOrgsJoined Key = "user.orgs_joined"
	// OrgMembers limits an org's members plus its pending invites.
	OrgMembers Key = "org.members"
	// OrgProjects limits an org's projects.
	OrgProjects Key = "org.projects"
	// OrgCustomRoles limits an org's custom roles.
	OrgCustomRoles Key = "org.custom_roles"
)

// Catalogue returns every limit this deployment knows, generic and app-specific.
func Catalogue() []Def {
	return append([]Def{
		{Key: UserOrgsCreated, Kind: Count, Subject: SubjectUser, Cloud: 1, SelfHosted: Unlimited},
		{Key: UserOrgsJoined, Kind: Count, Subject: SubjectUser, Cloud: 5, SelfHosted: Unlimited},
		{Key: OrgMembers, Kind: Count, Subject: SubjectOrg, Cloud: 5, SelfHosted: Unlimited},
		{Key: OrgProjects, Kind: Count, Subject: SubjectOrg, Cloud: 4, SelfHosted: Unlimited},
		{Key: OrgCustomRoles, Kind: Count, Subject: SubjectOrg, Cloud: 10, SelfHosted: Unlimited},
	}, appCatalogue()...)
}

// Lookup returns the catalogue entry for key.
func Lookup(key Key) (Def, bool) {
	i := slices.IndexFunc(Catalogue(), func(d Def) bool { return d.Key == key })
	if i < 0 {
		return Def{}, false
	}
	return Catalogue()[i], true
}

// Plans returns the plan names limits resolve against.
func Plans() []string { return []string{DefaultPlan} }
