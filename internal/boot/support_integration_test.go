//go:build integration

package boot

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"testing"
	"time"

	"connectrpc.com/connect"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"golang.org/x/sync/errgroup"
	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/proto"

	"altalune.id/oagent/apperror"
	adminv1 "altalune.id/oagent/gen/go/admin/v1"
	adminv1connect "altalune.id/oagent/gen/go/admin/v1/adminv1connect"
	authv1connect "altalune.id/oagent/gen/go/auth/v1/authv1connect"
	"altalune.id/oagent/gen/go/knowledge/v1/knowledgev1connect"
	mcpserverv1connect "altalune.id/oagent/gen/go/mcpserver/v1/mcpserverv1connect"
	"altalune.id/oagent/internal/admin"
	"altalune.id/oagent/internal/kernel/authz"
	"altalune.id/oagent/internal/kernel/db"
	"altalune.id/oagent/internal/kernel/limits"
	"altalune.id/oagent/internal/kernel/session"
	"altalune.id/oagent/internal/org/member"
	"altalune.id/oagent/internal/permission"
	"altalune.id/oagent/mailer"
)

type staffSession struct {
	cookie string
	sid    string
	p      session.Principal
}

func (f *apiFixture) staffIn(t *testing.T, email string, role member.Role) staffSession {
	t.Helper()
	_, p, _ := f.personCookieIn(t, f.sysID, email, role)
	return f.sessionOf(t, p)
}

func (f *apiFixture) sessionOf(t *testing.T, p session.Principal) staffSession {
	t.Helper()
	sid, err := session.NewID()
	require.NoError(t, err)
	require.NoError(t, f.svcs.Sessions.Save(t.Context(), sid, p, time.Now().Add(time.Hour)))
	return staffSession{cookie: session.CookieName + "=" + session.Sign(f.svcs.StateSecret, sid), sid: sid, p: p}
}

func (f *apiFixture) enterSupport(t *testing.T, s staffSession, orgPublicID string) {
	t.Helper()
	_, err := adminv1connect.NewAdminServiceClient(http.DefaultClient, f.url).StartSupport(t.Context(),
		withCookie(connect.NewRequest(&adminv1.StartSupportRequest{OrgId: orgPublicID, Reason: "ticket 42"}), s.cookie))
	require.NoError(t, err)
}

func (f *apiFixture) auditCount(t *testing.T, orgID uuid.UUID, action string) int {
	t.Helper()
	var n int
	require.NoError(t, f.db.QueryRowContext(t.Context(), `SELECT count(*) FROM audit_events WHERE org_id = $1 AND action = $2`, orgID, action).Scan(&n))
	return n
}

func isReadOnly(perms []string) bool {
	return len(perms) == 1 && strings.HasSuffix(perms[0], ":read")
}

// SECURITY: staff outside a support session are a normal member: another org is not found.
func TestReach_StaffOutsideSupportIsAMember(t *testing.T) {
	f := newCloudAPIFixture(t)
	s := seedReach(t, f)
	staff := f.sessionOf(t, f.ownerPrincipal(t))
	require.True(t, staff.p.Staff)
	require.False(t, staff.p.Operator)
	assert.Equal(t, connect.CodeNotFound, connect.CodeOf(f.getOrg(staff.cookie, s.pub.org)))
}

func TestSupport_EveryReadRPCWorksReadOnly(t *testing.T) {
	f := newCloudAPIFixture(t)
	s := seedReach(t, f)
	staff := f.sessionOf(t, f.ownerPrincipal(t))
	f.enterSupport(t, staff, s.pub.org)
	before := s.snapshot(t, f)
	reads, answered := 0, 0
	for _, proc := range reachOrder() {
		if !isReadOnly(permission.For(proc)) {
			continue
		}
		reads++
		method, msg, _ := s.request(t, proc)
		err := f.callDynamic(t, proc, method, msg, "Cookie", staff.cookie)
		if proc == mcpserverv1connect.McpServerServiceListMcpServerToolsProcedure || proc == knowledgev1connect.KnowledgeServiceTestSearchProcedure {
			assert.Equal(t, string(apperror.CodeSupportReadOnly), connectCode(t, err), "%s spends or calls out", proc)
			continue
		}
		if err == nil {
			answered++
			continue
		}
		assert.NotContains(t, err.Error(), "read-only transaction", proc)
		assert.NotEqual(t, connect.CodeInternal, connect.CodeOf(err), "%s: %v", proc, err)
		assert.NotEqual(t, connect.CodePermissionDenied, connect.CodeOf(err), "%s: %v", proc, err)
	}
	assert.Positive(t, reads)
	assert.Greater(t, answered, reads/2, "most reads must succeed for the check to mean anything")
	assert.Equal(t, before, s.snapshot(t, f), "reading wrote nothing")
}

func TestSupport_WritesRefusedSUP001(t *testing.T) {
	f := newCloudAPIFixture(t)
	s := seedReach(t, f)
	staff := f.sessionOf(t, f.ownerPrincipal(t))
	f.enterSupport(t, staff, s.pub.org)
	before := s.snapshot(t, f)
	writes := 0
	for _, proc := range reachOrder() {
		perms := permission.For(proc)
		if isReadOnly(perms) || perms[0] == authz.StaffOnly || proc == authv1connect.AuthServiceWhoamiProcedure {
			continue
		}
		writes++
		method, msg, _ := s.request(t, proc)
		err := f.callDynamic(t, proc, method, msg, "Cookie", staff.cookie)
		require.Error(t, err, proc)
		assert.Equal(t, connect.CodePermissionDenied, connect.CodeOf(err), "%s: %v", proc, err)
		assert.Equal(t, string(apperror.CodeSupportReadOnly), connectCode(t, err), proc)
	}
	assert.Positive(t, writes)
	assert.Equal(t, before, s.snapshot(t, f), "org B is unchanged")
}

func TestSupport_AdminCallsWriteDuringSupport(t *testing.T) {
	f := newCloudAPIFixture(t)
	s := seedReach(t, f)
	staff := f.sessionOf(t, f.ownerPrincipal(t))
	f.enterSupport(t, staff, s.pub.org)
	_, _, victim := f.personCookieIn(t, s.orgB, "victim@example.com", member.RoleMember)
	c := adminv1connect.NewAdminServiceClient(http.DefaultClient, f.url)
	ctx := context.Background()

	_, err := c.SetLimit(ctx, withCookie(connect.NewRequest(&adminv1.SetLimitRequest{
		Target: &adminv1.LimitTarget{Target: &adminv1.LimitTarget_OrgId{OrgId: s.pub.org}}, Key: string(limits.OrgProjects), Value: 9,
	}), staff.cookie))
	require.NoError(t, err)
	_, err = c.SuspendUser(ctx, withCookie(connect.NewRequest(&adminv1.SuspendUserRequest{UserId: f.userPublicID(t, victim)}), staff.cookie))
	require.NoError(t, err)
	assert.Equal(t, 1, f.auditCount(t, f.sysID, "limit.set"))
	assert.Equal(t, 1, f.auditCount(t, f.sysID, "user.suspended"))
	assert.Equal(t, 1, f.auditCount(t, s.orgB, "support.entered"))
	u, err := f.svcs.Users.ByID(ctx, victim)
	require.NoError(t, err)
	assert.True(t, u.Suspended())
}

func TestRefreshSession_EndsSupportOnce(t *testing.T) {
	both := func(t *testing.T, f *apiFixture, s reachOrg, staff staffSession, cause string) {
		t.Helper()
		var g errgroup.Group
		orgs := make([]string, 2)
		for i := range orgs {
			g.Go(func() error {
				who, err := f.whoami(t, "Cookie", staff.cookie)
				if err != nil {
					return err
				}
				orgs[i] = who.GetActiveOrgId()
				return nil
			})
		}
		require.NoError(t, g.Wait())
		sys, err := f.svcs.Orgs.System(t.Context())
		require.NoError(t, err)
		assert.Equal(t, []string{sys.PublicID, sys.PublicID}, orgs, "both answer as the person's own org")
		assert.Equal(t, 1, f.auditCount(t, s.orgB, "support.exited"), "one exit, written once")
		var detail string
		require.NoError(t, f.db.QueryRowContext(t.Context(), `SELECT detail->>'cause' FROM audit_events WHERE org_id = $1 AND action = 'support.exited'`, s.orgB).Scan(&detail))
		assert.Equal(t, cause, detail)
		var kind, email string
		require.NoError(t, f.db.QueryRowContext(t.Context(), `SELECT actor_kind, actor_email FROM audit_events WHERE org_id = $1 AND action = 'support.exited'`, s.orgB).Scan(&kind, &email))
		assert.Equal(t, "staff", kind)
		assert.Equal(t, staff.p.Email, email)
		assert.Equal(t, connect.CodeNotFound, connect.CodeOf(f.getOrg(staff.cookie, s.pub.org)), "the target org is not found again")
	}

	t.Run("expired", func(t *testing.T) {
		f := newCloudAPIFixture(t)
		s := seedReach(t, f)
		staff := f.staffIn(t, "staff@example.com", member.RoleAdmin)
		f.enterSupport(t, staff, s.pub.org)
		stored, ok, err := f.svcs.Sessions.Load(t.Context(), staff.sid)
		require.NoError(t, err)
		require.True(t, ok)
		stored.Support.ExpiresAt = time.Now().Add(-time.Minute)
		require.NoError(t, f.svcs.Sessions.Update(t.Context(), staff.sid, stored))
		both(t, f, s, staff, "expired")
	})
	t.Run("staff revoked", func(t *testing.T) {
		f := newCloudAPIFixture(t)
		s := seedReach(t, f)
		staff := f.staffIn(t, "staff@example.com", member.RoleAdmin)
		f.enterSupport(t, staff, s.pub.org)
		stored, ok, err := f.svcs.Sessions.Load(t.Context(), staff.sid)
		require.NoError(t, err)
		require.True(t, ok)
		require.NotNil(t, stored.Support)
		_, err = f.svcs.Members.SetRole(t.Context(), member.Requester{Operator: true}, f.sysID, staff.p.UserID, member.RoleMember)
		require.NoError(t, err)
		require.NoError(t, f.svcs.Sessions.Save(t.Context(), staff.sid, stored, time.Now().Add(time.Hour)), "a demotion ends sessions; keep this one to show its visit still ends once")
		both(t, f, s, staff, "staff_revoked")
	})
}

func (f *apiFixture) ownerPrincipal(t *testing.T) session.Principal {
	t.Helper()
	p, err := f.svcs.Auth.LoginLocal(t.Context(), authCredentials("root@example.com", "genesis-password"))
	require.NoError(t, err)
	return p
}

type failingMail struct{}

func (failingMail) Enqueue(context.Context, mailer.Message) (uuid.UUID, error) {
	return uuid.Nil, errors.New("queue down")
}

func TestStartSupport_AuditsAndMailsInOneTx(t *testing.T) {
	f := newCloudAPIFixture(t)
	s := seedReach(t, f)
	_, _, _ = f.personCookieIn(t, s.orgB, "b-owner@example.com", member.RoleOwner)
	staff := f.sessionOf(t, f.ownerPrincipal(t))
	failing := admin.NewService(f.svcs.Limits, adminRefs{publicIDs: newPublicIDs(f.svcs)}).
		WithAuditor(f.svcs.Audit, db.NewTransactor(f.pool), systemOrgID{orgs: f.svcs.Orgs}).
		WithSupport(admin.SupportDeps{Sessions: f.svcs.Sessions, Ender: f.svcs.Auth, Members: f.svcs.Members, Orgs: f.svcs.Orgs, Mail: failingMail{}})
	_, err := failing.StartSupport(t.Context(), staff.sid, staff.p, s.orgB, "ticket 42")
	require.Error(t, err)
	assert.Zero(t, f.auditCount(t, s.orgB, "support.entered"), "no audit row")
	stored, ok, err := f.svcs.Sessions.Load(t.Context(), staff.sid)
	require.NoError(t, err)
	require.True(t, ok)
	assert.Nil(t, stored.Support, "no session change")

	f.enterSupport(t, staff, s.pub.org)
	assert.Equal(t, 1, f.auditCount(t, s.orgB, "support.entered"))
	var pending int
	require.NoError(t, f.db.QueryRowContext(t.Context(), `SELECT count(*) FROM mail_queue WHERE status = 'pending'`).Scan(&pending))
	assert.Positive(t, pending, "the owners' notice is queued with the entry")
}

// No AdminService call answers with a UUID, as staff who see every org, user and override.
func TestPublicIDs_AdminAnswersWithNoUUID(t *testing.T) {
	f := newCloudAPIFixture(t)
	s := seedReach(t, f)
	staff := f.sessionOf(t, f.ownerPrincipal(t))
	_, _, victim := f.personCookieIn(t, s.orgB, "victim@example.com", member.RoleMember)
	victimID := f.userPublicID(t, victim)
	c := adminv1connect.NewAdminServiceClient(http.DefaultClient, f.url)
	ctx := context.Background()
	call := func(name string, fn func() (proto.Message, error)) {
		t.Helper()
		resp, err := fn()
		require.NoError(t, err, name)
		raw, err := protojson.Marshal(resp)
		require.NoError(t, err)
		assert.Empty(t, uuidShaped.FindAllString(string(raw), -1), "%s answered with a UUID: %s", name, raw)
	}
	for _, target := range []*adminv1.LimitTarget{
		{Target: &adminv1.LimitTarget_OrgId{OrgId: s.pub.org}},
		{Target: &adminv1.LimitTarget_UserId{UserId: victimID}},
		{Target: &adminv1.LimitTarget_ProjectId{ProjectId: s.pub.project}},
		{Target: &adminv1.LimitTarget_Plan{Plan: limits.DefaultPlan}},
	} {
		call("SetLimit", func() (proto.Message, error) {
			key := string(limits.OrgProjects)
			switch target.GetTarget().(type) {
			case *adminv1.LimitTarget_UserId:
				key = string(limits.UserOrgsJoined)
			case *adminv1.LimitTarget_ProjectId:
				key = string(limits.ProjectAgents)
			}
			r, err := c.SetLimit(ctx, withCookie(connect.NewRequest(&adminv1.SetLimitRequest{Target: target, Key: key, Value: 9}), staff.cookie))
			if err != nil {
				return nil, err
			}
			return r.Msg, nil
		})
	}
	list, err := c.ListLimits(ctx, withCookie(connect.NewRequest(&adminv1.ListLimitsRequest{Plan: limits.DefaultPlan}), staff.cookie))
	require.NoError(t, err)
	require.Len(t, list.Msg.GetOverrides(), 3)
	for _, o := range list.Msg.GetOverrides() {
		assert.NotEmpty(t, o.GetSubjectName(), "%s %s names its subject", o.GetSubjectKind(), o.GetSubjectId())
	}
	call("ListLimits", func() (proto.Message, error) { return list.Msg, nil })
	call("ListOrgs", func() (proto.Message, error) {
		r, err := c.ListOrgs(ctx, withCookie(connect.NewRequest(&adminv1.ListOrgsRequest{}), staff.cookie))
		return msgOf(r, err)
	})
	call("GetOrg", func() (proto.Message, error) {
		r, err := c.GetOrg(ctx, withCookie(connect.NewRequest(&adminv1.GetOrgRequest{OrgId: s.pub.org}), staff.cookie))
		return msgOf(r, err)
	})
	call("ListUsers", func() (proto.Message, error) {
		r, err := c.ListUsers(ctx, withCookie(connect.NewRequest(&adminv1.ListUsersRequest{}), staff.cookie))
		return msgOf(r, err)
	})
	call("SuspendUser", func() (proto.Message, error) {
		r, err := c.SuspendUser(ctx, withCookie(connect.NewRequest(&adminv1.SuspendUserRequest{UserId: victimID}), staff.cookie))
		return msgOf(r, err)
	})
	call("UnsuspendUser", func() (proto.Message, error) {
		r, err := c.UnsuspendUser(ctx, withCookie(connect.NewRequest(&adminv1.UnsuspendUserRequest{UserId: victimID}), staff.cookie))
		return msgOf(r, err)
	})
	call("StartSupport", func() (proto.Message, error) {
		r, err := c.StartSupport(ctx, withCookie(connect.NewRequest(&adminv1.StartSupportRequest{OrgId: s.pub.org, Reason: "why"}), staff.cookie))
		return msgOf(r, err)
	})
	call("RenewSupport", func() (proto.Message, error) {
		r, err := c.RenewSupport(ctx, withCookie(connect.NewRequest(&adminv1.RenewSupportRequest{Reason: "more"}), staff.cookie))
		return msgOf(r, err)
	})
	call("ListPlatformActivity", func() (proto.Message, error) {
		r, err := c.ListPlatformActivity(ctx, withCookie(connect.NewRequest(&adminv1.ListPlatformActivityRequest{}), staff.cookie))
		return msgOf(r, err)
	})
	call("ExitSupport", func() (proto.Message, error) {
		r, err := c.ExitSupport(ctx, withCookie(connect.NewRequest(&adminv1.ExitSupportRequest{}), staff.cookie))
		return msgOf(r, err)
	})
}

func msgOf[T any, M interface {
	*T
	proto.Message
}](r *connect.Response[T], err error) (proto.Message, error) {
	if err != nil {
		return nil, err
	}
	return M(r.Msg), nil
}

// SECURITY: signing out during a read-only visit ends the visit and the session; the old cookie answers as no one.
func TestSupport_SignOutEndsTheVisitAndTheSession(t *testing.T) {
	for _, path := range []string{"/logout", "/invite/switch"} {
		t.Run(path, func(t *testing.T) {
			f := newCloudAPIFixture(t)
			s := seedReach(t, f)
			staff := f.sessionOf(t, f.ownerPrincipal(t))
			f.enterSupport(t, staff, s.pub.org)
			require.NoError(t, f.getOrg(staff.cookie, s.pub.org), "the visit is open")

			req, err := http.NewRequestWithContext(t.Context(), http.MethodPost, f.url[:len(f.url)-len("/api")]+path, nil)
			require.NoError(t, err)
			req.Header.Set("Cookie", staff.cookie)
			req.Header.Set("Sec-Fetch-Site", "same-origin")
			c := http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
			resp, err := c.Do(req)
			require.NoError(t, err)
			require.NoError(t, resp.Body.Close())
			require.Equal(t, http.StatusSeeOther, resp.StatusCode)

			assert.Equal(t, connect.CodeUnauthenticated, connect.CodeOf(f.getOrg(staff.cookie, s.pub.org)), "the old cookie is dead")
			assert.Equal(t, 1, f.auditCount(t, s.orgB, "support.exited"))
		})
	}
}
