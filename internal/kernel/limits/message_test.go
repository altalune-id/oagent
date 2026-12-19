package limits_test

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"altalune.id/oagent/internal/kernel/limits"
)

func TestMessage_EveryKeyEveryMode(t *testing.T) {
	for _, d := range limits.Catalogue() {
		e := &limits.ReachedError{Key: d.Key, Max: 3, Reason: limits.ReasonLimit}
		cloud := limits.Message(e, true, "help@example.com")
		self := limits.Message(e, false, "help@example.com")
		for _, m := range []string{cloud, self} {
			assert.Contains(t, m, "3", d.Key)
			assert.NotContains(t, m, string(d.Key), "%s: the message names the limit in words", d.Key)
		}
		assert.Contains(t, cloud, "help@example.com", d.Key)
		assert.Contains(t, self, "administrator", d.Key)
		assert.NotContains(t, self, "help@example.com", d.Key)
		assert.NotContains(t, cloud, "You ", "%s: the text reads right for an invitee and an operator too", d.Key)
	}
}

func TestMessage_CloudWithoutContact(t *testing.T) {
	m := limits.Message(&limits.ReachedError{Key: limits.OrgProjects, Max: 1}, true, "")
	assert.Contains(t, m, "1")
	assert.NotContains(t, m, "administrator")
}

func TestMessage_UnknownKeyStillReads(t *testing.T) {
	m := limits.Message(&limits.ReachedError{Key: "org.nope", Max: 2}, false, "")
	assert.Contains(t, m, "2")
	assert.Contains(t, m, "administrator")
}

func TestMessage_OneIsSingular(t *testing.T) {
	for key, want := range map[limits.Key]string{
		limits.UserOrgsCreated: "This account has reached its limit of 1 organization created.",
		limits.UserOrgsJoined:  "This account has reached its limit of 1 organization joined.",
		limits.OrgMembers:      "This organization has reached its limit of 1 member or pending invite.",
		limits.OrgProjects:     "This organization has reached its limit of 1 project.",
		limits.OrgCustomRoles:  "This organization has reached its limit of 1 custom role.",
		limits.ProjectAgents:   "This project has reached its limit of 1 agent.",
		"org.nope":             "The limit of 1 was reached.",
	} {
		assert.Equal(t, want, limits.Message(&limits.ReachedError{Key: key, Max: 1}, true, ""), key)
	}
}

func TestMessage_NamesTheSubject(t *testing.T) {
	m := limits.Message(&limits.ReachedError{Key: limits.OrgMembers, Max: 5}, true, "")
	assert.Equal(t, "This organization has reached its limit of 5 members and pending invites.", m)
	m = limits.Message(&limits.ReachedError{Key: limits.UserOrgsJoined, Max: 5}, true, "")
	assert.Equal(t, "This account has reached its limit of 5 organizations joined.", m)
}
