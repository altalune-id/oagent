package admin

import (
	"context"
	"time"

	"connectrpc.com/connect"
	"google.golang.org/protobuf/types/known/timestamppb"

	adminv1 "altalune.id/oagent/gen/go/admin/v1"
	authv1 "altalune.id/oagent/gen/go/auth/v1"
	orgv1 "altalune.id/oagent/gen/go/org/v1"
	"altalune.id/oagent/internal/auth"
	"altalune.id/oagent/internal/kernel/audit"
	"altalune.id/oagent/internal/kernel/authn"
	"altalune.id/oagent/internal/kernel/limits"
	"altalune.id/oagent/internal/kernel/session"
	"altalune.id/oagent/internal/org"
	"altalune.id/oagent/internal/project"
)

// ControlPlane serves AdminService; the permission table admits only staff.
type ControlPlane struct{ svc *Service }

// NewControlPlane builds the AdminService handler over svc.
func NewControlPlane(svc *Service) *ControlPlane { return &ControlPlane{svc: svc} }

// StartSupport opens a read-only support session in an org on the caller's browser session.
func (c *ControlPlane) StartSupport(
	ctx context.Context,
	req *connect.Request[adminv1.StartSupportRequest],
) (*connect.Response[adminv1.StartSupportResponse], error) {
	sid, p, err := supportCaller(ctx)
	if err != nil {
		return nil, err
	}
	orgID, ok, err := c.svc.refs.OrgID(ctx, req.Msg.GetOrgId())
	if err != nil || !ok {
		return nil, notFound("organization", err)
	}
	sup, err := c.svc.StartSupport(ctx, sid, p, orgID, req.Msg.GetReason())
	if err != nil {
		return nil, err
	}
	out, err := c.supportProto(ctx, sup)
	if err != nil {
		return nil, err
	}
	return connect.NewResponse(&adminv1.StartSupportResponse{Support: out}), nil
}

// RenewSupport gives the caller's open support session a new reason and a full hour.
func (c *ControlPlane) RenewSupport(
	ctx context.Context,
	req *connect.Request[adminv1.RenewSupportRequest],
) (*connect.Response[adminv1.RenewSupportResponse], error) {
	sid, p, err := supportCaller(ctx)
	if err != nil {
		return nil, err
	}
	sup, err := c.svc.RenewSupport(ctx, sid, p, req.Msg.GetReason())
	if err != nil {
		return nil, err
	}
	out, err := c.supportProto(ctx, sup)
	if err != nil {
		return nil, err
	}
	return connect.NewResponse(&adminv1.RenewSupportResponse{Support: out}), nil
}

// ExitSupport ends the caller's open support session, if any.
func (c *ControlPlane) ExitSupport(
	ctx context.Context,
	_ *connect.Request[adminv1.ExitSupportRequest],
) (*connect.Response[adminv1.ExitSupportResponse], error) {
	sid, p, err := supportCaller(ctx)
	if err != nil {
		return nil, err
	}
	if err := c.svc.ExitSupport(ctx, sid, p); err != nil {
		return nil, err
	}
	return connect.NewResponse(&adminv1.ExitSupportResponse{}), nil
}

// ListOrgs lists every org.
func (c *ControlPlane) ListOrgs(
	ctx context.Context,
	_ *connect.Request[adminv1.ListOrgsRequest],
) (*connect.Response[adminv1.ListOrgsResponse], error) {
	rows, err := c.svc.ListOrgs(ctx)
	if err != nil {
		return nil, err
	}
	out := &adminv1.ListOrgsResponse{Orgs: make([]*adminv1.AdminOrg, 0, len(rows))}
	for _, r := range rows {
		out.Orgs = append(out.Orgs, orgProto(r))
	}
	return connect.NewResponse(out), nil
}

// GetOrg returns one org and its projects.
func (c *ControlPlane) GetOrg(
	ctx context.Context,
	req *connect.Request[adminv1.GetOrgRequest],
) (*connect.Response[adminv1.GetOrgResponse], error) {
	row, projects, err := c.svc.GetOrg(ctx, req.Msg.GetOrgId())
	if err != nil {
		return nil, err
	}
	out := &adminv1.GetOrgResponse{Org: orgProto(row), Projects: make([]*adminv1.AdminProject, 0, len(projects)), OwnerEmails: row.Owners}
	for _, p := range projects {
		out.Projects = append(out.Projects, projectProto(p))
	}
	return connect.NewResponse(out), nil
}

// ListUsers lists every user.
func (c *ControlPlane) ListUsers(
	ctx context.Context,
	_ *connect.Request[adminv1.ListUsersRequest],
) (*connect.Response[adminv1.ListUsersResponse], error) {
	rows, err := c.svc.ListUsers(ctx)
	if err != nil {
		return nil, err
	}
	out := &adminv1.ListUsersResponse{Users: make([]*adminv1.AdminUser, 0, len(rows))}
	for _, r := range rows {
		out.Users = append(out.Users, userProto(r))
	}
	return connect.NewResponse(out), nil
}

// SuspendUser suspends a person and ends their sessions.
func (c *ControlPlane) SuspendUser(
	ctx context.Context,
	req *connect.Request[adminv1.SuspendUserRequest],
) (*connect.Response[adminv1.SuspendUserResponse], error) {
	row, err := c.svc.SuspendUser(ctx, req.Msg.GetUserId(), req.Msg.GetReason())
	if err != nil {
		return nil, err
	}
	return connect.NewResponse(&adminv1.SuspendUserResponse{User: userProto(row)}), nil
}

// UnsuspendUser lifts a person's suspension.
func (c *ControlPlane) UnsuspendUser(
	ctx context.Context,
	req *connect.Request[adminv1.UnsuspendUserRequest],
) (*connect.Response[adminv1.UnsuspendUserResponse], error) {
	row, err := c.svc.UnsuspendUser(ctx, req.Msg.GetUserId())
	if err != nil {
		return nil, err
	}
	return connect.NewResponse(&adminv1.UnsuspendUserResponse{User: userProto(row)}), nil
}

// ListLimits lists a plan's limits and every override.
func (c *ControlPlane) ListLimits(
	ctx context.Context,
	req *connect.Request[adminv1.ListLimitsRequest],
) (*connect.Response[adminv1.ListLimitsResponse], error) {
	list, err := c.svc.ListLimits(ctx, req.Msg.GetPlan())
	if err != nil {
		return nil, err
	}
	out := &adminv1.ListLimitsResponse{
		Limits: make([]*adminv1.LimitRow, 0, len(list.Limits)), Overrides: make([]*adminv1.LimitOverride, 0, len(list.Overrides)),
		Plans: limits.Plans(),
	}
	for _, r := range list.Limits {
		out.Limits = append(out.Limits, limitProto(r))
	}
	for _, o := range list.Overrides {
		out.Overrides = append(out.Overrides, &adminv1.LimitOverride{
			SubjectKind: o.SubjectKind, SubjectId: o.SubjectID, SubjectName: o.SubjectName, Key: o.Key, Value: o.Value,
		})
	}
	return connect.NewResponse(out), nil
}

// SetLimit sets a plan's value or a subject's override for a key.
func (c *ControlPlane) SetLimit(
	ctx context.Context,
	req *connect.Request[adminv1.SetLimitRequest],
) (*connect.Response[adminv1.SetLimitResponse], error) {
	t := limitTarget(req.Msg.GetTarget())
	_, v, err := c.svc.SetLimit(ctx, t, req.Msg.GetKey(), req.Msg.GetValue())
	if err != nil {
		return nil, err
	}
	row, err := c.limitRow(ctx, t, req.Msg.GetKey(), v)
	if err != nil {
		return nil, err
	}
	return connect.NewResponse(&adminv1.SetLimitResponse{Limit: row}), nil
}

// ClearLimit removes a plan's value or a subject's override for a key.
func (c *ControlPlane) ClearLimit(
	ctx context.Context,
	req *connect.Request[adminv1.ClearLimitRequest],
) (*connect.Response[adminv1.ClearLimitResponse], error) {
	t := limitTarget(req.Msg.GetTarget())
	_, v, err := c.svc.UnsetLimit(ctx, t, req.Msg.GetKey())
	if err != nil {
		return nil, err
	}
	row, err := c.limitRow(ctx, t, req.Msg.GetKey(), v)
	if err != nil {
		return nil, err
	}
	return connect.NewResponse(&adminv1.ClearLimitResponse{Limit: row}), nil
}

// ListPlatformActivity pages the system org's audit events, newest first.
func (c *ControlPlane) ListPlatformActivity(
	ctx context.Context,
	req *connect.Request[adminv1.ListPlatformActivityRequest],
) (*connect.Response[adminv1.ListPlatformActivityResponse], error) {
	after, err := audit.ParseCursor(req.Msg.GetPageToken())
	if err != nil {
		return nil, err
	}
	size := int(req.Msg.GetPageSize())
	if size <= 0 {
		size = 50
	}
	entries, next, err := c.svc.ListPlatformActivity(ctx, after, size)
	if err != nil {
		return nil, err
	}
	out := &adminv1.ListPlatformActivityResponse{
		Events: make([]*orgv1.AuditEvent, 0, len(entries)), NextPageToken: next.Token(),
	}
	for _, e := range entries {
		out.Events = append(out.Events, org.AuditEventProto(e))
	}
	return connect.NewResponse(out), nil
}

func (c *ControlPlane) supportProto(ctx context.Context, sup *session.Support) (*authv1.SupportSession, error) {
	o, err := c.svc.SupportOrg(ctx, sup.OrgID)
	if err != nil {
		return nil, err
	}
	return auth.SupportSessionProto(o, sup), nil
}

func (c *ControlPlane) limitRow(ctx context.Context, t Target, key string, effective int64) (*adminv1.LimitRow, error) {
	plan := t.Plan
	if plan == "" {
		plan = limits.DefaultPlan
	}
	list, err := c.svc.ListLimits(ctx, plan)
	if err != nil {
		return nil, err
	}
	for _, r := range list.Limits {
		if r.Key == key {
			r.Effective = effective
			return limitProto(r), nil
		}
	}
	return nil, &limits.InvalidTargetError{Key: limits.Key(key), Reason: limits.TargetUnknownKey}
}

// SECURITY: support state lives on the browser session, so a call without one is refused.
func supportCaller(ctx context.Context) (string, session.Principal, error) {
	sid, ok := session.SIDFrom(ctx)
	if !ok {
		return "", session.Principal{}, &authn.UnauthorizedError{}
	}
	return sid, session.PrincipalFrom(ctx), nil
}

func limitTarget(t *adminv1.LimitTarget) Target {
	return Target{Plan: t.GetPlan(), OrgID: t.GetOrgId(), UserID: t.GetUserId(), ProjectID: t.GetProjectId()}
}

func limitProto(r LimitRow) *adminv1.LimitRow {
	return &adminv1.LimitRow{Key: r.Key, SubjectKind: r.Subject, DefaultValue: r.Default, PlanValue: r.Plan, Effective: r.Effective}
}

func orgProto(r OrgRow) *adminv1.AdminOrg {
	return &adminv1.AdminOrg{
		Id: r.PublicID, Slug: r.Slug, Name: r.Name, Plan: r.Plan, IsSystem: r.IsSystem, MemberCount: r.Members, ProjectCount: r.Projects,
		LastActiveAt: timestamp(r.LastActiveAt), CreatedAt: timestamppb.New(r.CreatedAt),
	}
}

func projectProto(p *project.Project) *adminv1.AdminProject {
	return &adminv1.AdminProject{Id: p.PublicID, Slug: p.Slug, Name: p.Name, CreatedAt: timestamppb.New(p.CreatedAt)}
}

func userProto(r UserRow) *adminv1.AdminUser {
	return &adminv1.AdminUser{
		Id: r.PublicID, Email: r.Email, Name: r.Name, OrgCount: r.Orgs, Staff: r.Staff,
		LastSignInAt: timestamp(r.LastSignInAt), SuspendedAt: timestamp(r.SuspendedAt), CreatedAt: timestamppb.New(r.CreatedAt),
	}
}

func timestamp(t *time.Time) *timestamppb.Timestamp {
	if t == nil {
		return nil
	}
	return timestamppb.New(*t)
}
