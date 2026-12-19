package invite_test

import (
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"altalune.id/oagent/internal/kernel/limits"
	"altalune.id/oagent/internal/org/invite"
	"altalune.id/oagent/internal/org/member"
	"altalune.id/oagent/internal/testutil/fakes"
)

func (f *fixture) seats(n int) *fakes.Limits {
	f.t.Helper()
	have, err := f.members.CountMembers(f.ctx, f.org)
	require.NoError(f.t, err)
	for range int64(n) - have {
		_, err := f.members.Add(f.ctx, f.org, uuid.New(), member.RoleMember)
		require.NoError(f.t, err)
	}
	lim := &fakes.Limits{Max: map[limits.Key]int64{limits.OrgMembers: 5}}
	f.svc.WithLimits(lim)
	return lim
}

func orgMembersRefusal(t *testing.T, err error) {
	t.Helper()
	re, ok := errors.AsType[*limits.ReachedError](err)
	require.True(t, ok, "want LIM001, got %v", err)
	assert.Equal(t, limits.OrgMembers, re.Key)
	assert.Equal(t, int64(5), re.Max)
}

func TestCreate_CountsPendingInvites(t *testing.T) {
	f := newFixture(t)
	lim := f.seats(4)
	f.create("first@example.com", member.RoleMember)
	_, err := f.svc.Create(f.ctx, f.owner, f.org, "second@example.com", member.RoleMember)
	orgMembersRefusal(t, err)
	assert.Contains(t, lim.Locked, limits.Subject{Kind: limits.SubjectOrg, ID: f.org})
	assert.Equal(t, 1, f.mail.count(), "the refused invite sends nothing")
}

func TestCreate_ReplacingSameEmailNotCounted(t *testing.T) {
	f := newFixture(t)
	f.seats(4)
	f.create("first@example.com", member.RoleMember)
	_, err := f.svc.Create(f.ctx, f.owner, f.org, "first@example.com", member.RoleAdmin)
	require.NoError(t, err)
}

func TestConfirmDraft_Checks(t *testing.T) {
	f := newFixture(t)
	f.seats(4)
	draft, err := f.svc.Draft(f.ctx, f.owner, f.org, "draft@example.com")
	require.NoError(t, err)
	f.create("first@example.com", member.RoleMember)
	_, err = f.svc.ConfirmDraft(f.ctx, f.owner, f.org, draft.ID)
	orgMembersRefusal(t, err)
}

func TestResend_NotChecked(t *testing.T) {
	f := newFixture(t)
	lim := f.seats(4)
	c := f.create("first@example.com", member.RoleMember)
	lim.Max[limits.OrgMembers] = 0
	_, err := f.svc.Resend(f.ctx, f.owner, f.org, c.Invite.ID)
	require.NoError(t, err)
}

func TestResend_ExpiredInviteChecksSeats(t *testing.T) {
	f := newFixture(t)
	f.seats(4)
	old := f.create("old@example.com", member.RoleMember)
	f.clock = f.clock.Add(invite.TTL + time.Hour)
	f.create("new@example.com", member.RoleMember)

	_, err := f.svc.Resend(f.ctx, f.owner, f.org, old.Invite.ID)
	orgMembersRefusal(t, err)
}
