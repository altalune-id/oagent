package limits

import "strconv"

// Message is the English refusal for e: the limit, then whom to ask for more (contact in cloud, the administrator self-hosted).
func Message(e *ReachedError, cloud bool, contact string) string {
	body := sentence(e.Key, strconv.FormatInt(e.Max, 10))
	switch {
	case !cloud:
		return body + " Ask your administrator to raise it."
	case contact != "":
		return body + " To raise it, write to " + contact + "."
	default:
		return body
	}
}

func sentence(key Key, n string) string {
	one := n == "1"
	switch key {
	case UserOrgsCreated:
		return "This account has reached its limit of " + n + plural(one, " organization", " organizations") + " created."
	case UserOrgsJoined:
		return "This account has reached its limit of " + n + plural(one, " organization", " organizations") + " joined."
	case OrgMembers:
		return "This organization has reached its limit of " + n + plural(one, " member or pending invite", " members and pending invites") + "."
	case OrgProjects:
		return "This organization has reached its limit of " + n + plural(one, " project", " projects") + "."
	case OrgCustomRoles:
		return "This organization has reached its limit of " + n + plural(one, " custom role", " custom roles") + "."
	}
	if s, ok := appSentence(key, n); ok {
		return s
	}
	return "The limit of " + n + " was reached."
}

func plural(one bool, single, many string) string {
	if one {
		return single
	}
	return many
}
