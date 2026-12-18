package admin_test

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"connectrpc.com/connect"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/protobuf/types/known/emptypb"

	"altalune.id/oagent/apperror"
	adminv1 "altalune.id/oagent/gen/go/admin/v1"
	adminv1connect "altalune.id/oagent/gen/go/admin/v1/adminv1connect"
	apperrorv1 "altalune.id/oagent/gen/go/apperror/v1"
	"altalune.id/oagent/internal/admin"
	"altalune.id/oagent/internal/controlplane"
	"altalune.id/oagent/internal/kernel/audit"
	"altalune.id/oagent/internal/kernel/authn"
	"altalune.id/oagent/internal/kernel/limits"
	"altalune.id/oagent/internal/kernel/session"
	"altalune.id/oagent/internal/permission"
)

type authnFunc func() session.Principal

func (f authnFunc) Authenticate(context.Context, authn.Credential) (session.Principal, error) {
	return f(), nil
}

type sidInterceptor string

func (s sidInterceptor) WrapUnary(next connect.UnaryFunc) connect.UnaryFunc {
	return func(ctx context.Context, req connect.AnyRequest) (connect.AnyResponse, error) {
		return next(session.SIDInto(ctx, string(s)), req)
	}
}

func (sidInterceptor) WrapStreamingClient(next connect.StreamingClientFunc) connect.StreamingClientFunc {
	return next
}

func (sidInterceptor) WrapStreamingHandler(next connect.StreamingHandlerFunc) connect.StreamingHandlerFunc {
	return next
}

func serveAdmin(t *testing.T, svc *admin.Service, p func() session.Principal) (*httptest.Server, adminv1connect.AdminServiceClient) {
	t.Helper()
	gate := authn.Interceptor(authn.InterceptorOptions{Chain: authn.Chain{authnFunc(p)}, Permissions: permission.Table(), Required: true})
	_, handler := adminv1connect.NewAdminServiceHandler(admin.NewControlPlane(svc),
		connect.WithInterceptors(controlplane.Wrap(nil), gate, sidInterceptor(sid)))
	ts := httptest.NewServer(handler)
	t.Cleanup(ts.Close)
	return ts, adminv1connect.NewAdminServiceClient(http.DefaultClient, ts.URL)
}

func bearer[T any](m *T) *connect.Request[T] {
	req := connect.NewRequest(m)
	req.Header().Set("Authorization", "Bearer x")
	return req
}

func detailCode(t *testing.T, err error) apperror.Code {
	t.Helper()
	ce, ok := errors.AsType[*connect.Error](err)
	require.True(t, ok, "not a connect error: %v", err)
	require.NotEmpty(t, ce.Details(), "no detail: %v", err)
	v, err := ce.Details()[0].Value()
	require.NoError(t, err)
	det, ok := v.(*apperrorv1.ErrorDetail)
	require.True(t, ok)
	return apperror.Code(det.GetCode())
}

func TestAdminService_StaffOnly(t *testing.T) {
	methods := adminv1.File_admin_v1_admin_proto.Services().ByName("AdminService").Methods()
	require.Equal(t, 12, methods.Len())
	for name, p := range map[string]session.Principal{
		"member":         {Source: session.SourceOIDC, UserID: uuid.New(), Scopes: []string{"*"}},
		"basic operator": {Source: session.SourceBasic, Operator: true, Scopes: []string{"*"}},
		"staff token":    {Source: session.SourceToken, UserID: uuid.New(), Staff: true, Scopes: []string{"*"}},
	} {
		ts, _ := serveAdmin(t, newAdmin(), func() session.Principal { return p })
		for i := range methods.Len() {
			proc := "/" + string(methods.Get(i).Parent().FullName()) + "/" + string(methods.Get(i).Name())
			client := connect.NewClient[emptypb.Empty, emptypb.Empty](http.DefaultClient, ts.URL+proc)
			_, err := client.CallUnary(context.Background(), bearer(&emptypb.Empty{}))
			assert.Equal(t, connect.CodePermissionDenied, connect.CodeOf(err), "%s %s", name, proc)
			assert.Equal(t, apperror.CodeSupportStaffOnly, detailCode(t, err), "%s %s", name, proc)
		}
	}
}

func staffPrincipal(f *supportFixture) func() session.Principal {
	return func() session.Principal {
		p, ok, err := f.sessions.Load(context.Background(), sid)
		if err != nil || !ok {
			return session.Principal{}
		}
		p.Staff = true
		return p
	}
}

func TestAdminService_SupportRoundTrip(t *testing.T) {
	f := newSupportFixture(t)
	_, c := serveAdmin(t, f.svc, staffPrincipal(f))
	ctx := context.Background()

	resp, err := c.StartSupport(ctx, bearer(&adminv1.StartSupportRequest{OrgId: f.target.PublicID, Reason: "ticket 42"}))
	require.NoError(t, err)
	got := resp.Msg.GetSupport()
	assert.Equal(t, f.target.PublicID, got.GetOrgId())
	assert.Equal(t, "acme", got.GetOrgSlug())
	assert.Equal(t, "Acme  Inc", got.GetOrgName())
	assert.Equal(t, "ticket 42", got.GetReason())
	assert.Equal(t, "read", got.GetMode())
	assert.WithinDuration(t, time.Now().Add(session.SupportTTL), got.GetExpiresAt().AsTime(), 5*time.Second)

	renewed, err := c.RenewSupport(ctx, bearer(&adminv1.RenewSupportRequest{Reason: "more"}))
	require.NoError(t, err)
	assert.Equal(t, "more", renewed.Msg.GetSupport().GetReason())

	_, err = c.ExitSupport(ctx, bearer(&adminv1.ExitSupportRequest{}))
	require.NoError(t, err)
	assert.Equal(t, []ended{{sid, f.target.ID, "exit"}}, f.ender.calls)

	_, err = c.RenewSupport(ctx, bearer(&adminv1.RenewSupportRequest{Reason: "again"}))
	assert.Equal(t, apperror.CodeSupportExpired, detailCode(t, err))

	_, err = c.StartSupport(ctx, bearer(&adminv1.StartSupportRequest{OrgId: "V9StGXR8Z5jdHi6BmyT2a", Reason: "x"}))
	assert.Equal(t, connect.CodeNotFound, connect.CodeOf(err))
}

func TestAdminService_NoSessionIsUnauthenticated(t *testing.T) {
	f := newSupportFixture(t)
	staff := f.staff
	gate := authn.Interceptor(authn.InterceptorOptions{Chain: authn.Chain{authnFunc(func() session.Principal { return staff })}, Permissions: permission.Table(), Required: true})
	_, handler := adminv1connect.NewAdminServiceHandler(admin.NewControlPlane(f.svc), connect.WithInterceptors(controlplane.Wrap(nil), gate))
	ts := httptest.NewServer(handler)
	t.Cleanup(ts.Close)
	c := adminv1connect.NewAdminServiceClient(http.DefaultClient, ts.URL)
	_, err := c.StartSupport(context.Background(), bearer(&adminv1.StartSupportRequest{OrgId: f.target.PublicID, Reason: "x"}))
	assert.Equal(t, connect.CodeUnauthenticated, connect.CodeOf(err), "support needs a browser session")
}

func TestAdminService_OrgsAndUsers(t *testing.T) {
	f := newPlatformFixture(t)
	_, c := serveAdmin(t, f.svc, func() session.Principal {
		return session.Principal{Source: session.SourceOIDC, UserID: f.staffID, Staff: true}
	})
	ctx := context.Background()
	orgs, err := c.ListOrgs(ctx, bearer(&adminv1.ListOrgsRequest{}))
	require.NoError(t, err)
	require.Len(t, orgs.Msg.GetOrgs(), 2)
	assert.Equal(t, orgPublic, orgs.Msg.GetOrgs()[0].GetId())
	assert.Equal(t, int64(2), orgs.Msg.GetOrgs()[0].GetMemberCount())
	assert.Nil(t, orgs.Msg.GetOrgs()[0].GetLastActiveAt())

	one, err := c.GetOrg(ctx, bearer(&adminv1.GetOrgRequest{OrgId: orgPublic}))
	require.NoError(t, err)
	assert.Equal(t, "acme", one.Msg.GetOrg().GetSlug())
	require.Len(t, one.Msg.GetProjects(), 1)
	assert.Equal(t, "p1", one.Msg.GetProjects()[0].GetId())
	assert.Equal(t, []string{"olga@example.com", "otto@example.com"}, one.Msg.GetOwnerEmails())

	users, err := c.ListUsers(ctx, bearer(&adminv1.ListUsersRequest{}))
	require.NoError(t, err)
	require.Len(t, users.Msg.GetUsers(), 2)
	assert.True(t, users.Msg.GetUsers()[1].GetStaff())

	suspended, err := c.SuspendUser(ctx, bearer(&adminv1.SuspendUserRequest{UserId: userPublic, Reason: "spam"}))
	require.NoError(t, err)
	assert.Equal(t, userPublic, suspended.Msg.GetUser().GetId())
	assert.Equal(t, "spam", f.audit.Last().Reason)
	_, err = c.SuspendUser(ctx, bearer(&adminv1.SuspendUserRequest{UserId: staffPublic}))
	assert.Equal(t, apperror.CodeUserCannotSuspendStaff, detailCode(t, err))
	_, err = c.UnsuspendUser(ctx, bearer(&adminv1.UnsuspendUserRequest{UserId: userPublic}))
	require.NoError(t, err)
}

func TestListLimits_EffectiveValues(t *testing.T) {
	f := newPlatformFixture(t)
	_, c := serveAdmin(t, f.svc, func() session.Principal {
		return session.Principal{Source: session.SourceOIDC, UserID: f.staffID, Staff: true}
	})
	ctx := context.Background()
	_, err := c.SetLimit(ctx, bearer(&adminv1.SetLimitRequest{
		Target: &adminv1.LimitTarget{Target: &adminv1.LimitTarget_Plan{Plan: limits.DefaultPlan}}, Key: string(limits.OrgProjects), Value: 9,
	}))
	require.NoError(t, err)
	set, err := c.SetLimit(ctx, bearer(&adminv1.SetLimitRequest{
		Target: &adminv1.LimitTarget{Target: &adminv1.LimitTarget_OrgId{OrgId: orgPublic}}, Key: string(limits.OrgProjects), Value: -1,
	}))
	require.NoError(t, err)
	assert.Equal(t, limits.Unlimited, set.Msg.GetLimit().GetEffective())

	list, err := c.ListLimits(ctx, bearer(&adminv1.ListLimitsRequest{Plan: limits.DefaultPlan}))
	require.NoError(t, err)
	assert.Equal(t, limits.Plans(), list.Msg.GetPlans())
	rows := map[string]*adminv1.LimitRow{}
	for _, r := range list.Msg.GetLimits() {
		rows[r.GetKey()] = r
	}
	row := rows[string(limits.OrgProjects)]
	require.NotNil(t, row)
	assert.Equal(t, int64(4), row.GetDefaultValue())
	assert.Equal(t, int64(9), row.GetPlanValue())
	assert.Equal(t, int64(9), row.GetEffective())
	assert.Equal(t, "org", row.GetSubjectKind())
	assert.Nil(t, rows[string(limits.ProjectAgents)].PlanValue)
	require.Len(t, list.Msg.GetOverrides(), 1)
	assert.Equal(t, orgPublic, list.Msg.GetOverrides()[0].GetSubjectId())
	assert.Equal(t, limits.Unlimited, list.Msg.GetOverrides()[0].GetValue())
	assert.Equal(t, "name of "+orgPublic, list.Msg.GetOverrides()[0].GetSubjectName())

	cleared, err := c.ClearLimit(ctx, bearer(&adminv1.ClearLimitRequest{
		Target: &adminv1.LimitTarget{Target: &adminv1.LimitTarget_OrgId{OrgId: orgPublic}}, Key: string(limits.OrgProjects),
	}))
	require.NoError(t, err)
	assert.Equal(t, int64(9), cleared.Msg.GetLimit().GetEffective())
}

func TestSetLimit_TargetRules(t *testing.T) {
	f := newPlatformFixture(t)
	_, c := serveAdmin(t, f.svc, func() session.Principal {
		return session.Principal{Source: session.SourceOIDC, UserID: f.staffID, Staff: true}
	})
	ctx := context.Background()
	for name, req := range map[string]*adminv1.SetLimitRequest{
		"unknown key":  {Target: &adminv1.LimitTarget{Target: &adminv1.LimitTarget_Plan{Plan: limits.DefaultPlan}}, Key: "org.nope", Value: 1},
		"unknown plan": {Target: &adminv1.LimitTarget{Target: &adminv1.LimitTarget_Plan{Plan: "pro"}}, Key: string(limits.OrgProjects), Value: 1},
		"subject":      {Target: &adminv1.LimitTarget{Target: &adminv1.LimitTarget_UserId{UserId: userPublic}}, Key: string(limits.OrgProjects), Value: 1},
	} {
		_, err := c.SetLimit(ctx, bearer(req))
		assert.Equal(t, apperror.CodeLimitInvalidTarget, detailCode(t, err), name)
	}
	_, err := c.ListLimits(ctx, bearer(&adminv1.ListLimitsRequest{Plan: "pro"}))
	assert.Equal(t, apperror.CodeLimitInvalidTarget, detailCode(t, err))
}

func TestListPlatformActivity_SystemOrg(t *testing.T) {
	f := newPlatformFixture(t)
	f.audit.Entries = []audit.Entry{
		{Event: audit.Event{OrgID: f.sys, Action: "limit.set"}, PublicID: "e1"},
		{Event: audit.Event{OrgID: uuid.New(), Action: "member.added"}, PublicID: "e2"},
	}
	f.audit.Next = audit.Cursor{At: time.Now(), PublicID: "e1"}
	_, c := serveAdmin(t, f.svc, func() session.Principal {
		return session.Principal{Source: session.SourceOIDC, UserID: f.staffID, Staff: true}
	})
	resp, err := c.ListPlatformActivity(context.Background(), bearer(&adminv1.ListPlatformActivityRequest{}))
	require.NoError(t, err)
	require.Len(t, resp.Msg.GetEvents(), 1)
	assert.Equal(t, "e1", resp.Msg.GetEvents()[0].GetId())
	assert.NotEmpty(t, resp.Msg.GetNextPageToken())
	assert.Equal(t, []uuid.UUID{f.sys}, f.audit.Listed)

	_, err = c.ListPlatformActivity(context.Background(), bearer(&adminv1.ListPlatformActivityRequest{PageToken: "not-a-token"}))
	assert.Equal(t, connect.CodeInvalidArgument, connect.CodeOf(err))
}
