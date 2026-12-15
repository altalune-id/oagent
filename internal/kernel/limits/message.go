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
	switch key {
	case UserOrgsCreated:
		return "This account has reached its limit of " + n + " organizations created."
	case UserOrgsJoined:
		return "This account has reached its limit of " + n + " organizations joined."
	case OrgMembers:
		return "This organization has reached its limit of " + n + " members and pending invites."
	case OrgProjects:
		return "This organization has reached its limit of " + n + " projects."
	}
	if s, ok := appSentence(key, n); ok {
		return s
	}
	return "The limit of " + n + " was reached."
}
