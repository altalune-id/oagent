package org

import (
	"context"

	"connectrpc.com/connect"
	"github.com/google/uuid"
	"google.golang.org/protobuf/types/known/timestamppb"

	orgv1 "altalune.id/oagent/gen/go/org/v1"
	orgv1connect "altalune.id/oagent/gen/go/org/v1/orgv1connect"
	"altalune.id/oagent/internal/kernel/audit"
	"altalune.id/oagent/internal/kernel/authz"
	"altalune.id/oagent/internal/kernel/session"
	"altalune.id/oagent/internal/kernel/tenant"
	"altalune.id/oagent/scope"
)

// OrgService implements org.v1.OrgService.
type OrgService struct {
	orgs *Service
}

// NewControlPlane binds the handler to the org service.
func NewControlPlane(orgs *Service) *OrgService {
	return &OrgService{orgs: orgs}
}

var _ orgv1connect.OrgServiceHandler = (*OrgService)(nil)

// CreateOrg creates an organization, minting a slug when one is not supplied.
func (s *OrgService) CreateOrg(
	ctx context.Context,
	req *connect.Request[orgv1.CreateOrgRequest],
) (*connect.Response[orgv1.CreateOrgResponse], error) {
	in := CreateRequest{Slug: req.Msg.GetSlug(), Name: req.Msg.GetName()}
	if p := session.PrincipalFrom(ctx); p.IsPerson() && !p.Operator {
		in.CreatedBy = p.UserID
	}
	o, err := s.orgs.Create(ctx, in)
	if err != nil {
		return nil, err
	}
	return connect.NewResponse(&orgv1.CreateOrgResponse{Org: OrgProto(o)}), nil
}

// GetOrg loads an organization by id.
func (s *OrgService) GetOrg(
	ctx context.Context,
	req *connect.Request[orgv1.GetOrgRequest],
) (*connect.Response[orgv1.GetOrgResponse], error) {
	o, err := s.reachable(ctx, req.Msg.GetId(), authz.ReachOrg)
	if err != nil {
		return nil, err
	}
	return connect.NewResponse(&orgv1.GetOrgResponse{Org: OrgProto(o)}), nil
}

// ListOrgs lists the organizations a person belongs to, or that any other caller reaches, ordered by creation time.
func (s *OrgService) ListOrgs(
	ctx context.Context,
	_ *connect.Request[orgv1.ListOrgsRequest],
) (*connect.Response[orgv1.ListOrgsResponse], error) {
	p := session.PrincipalFrom(ctx)
	list := s.orgs.List
	if p.Operator {
		list = s.orgs.ListAll
	}
	orgs, err := list(ctx)
	if err != nil {
		return nil, err
	}
	var roles map[uuid.UUID]string
	if p.IsPerson() {
		if roles, err = s.orgs.MemberRoles(ctx, p.UserID); err != nil {
			return nil, err
		}
	}
	out := make([]*orgv1.Org, 0, len(orgs))
	for _, o := range orgs {
		if listed(ctx, p, roles, o.ID) {
			pb := OrgProto(o)
			pb.Role = roles[o.ID]
			out = append(out, pb)
		}
	}
	return connect.NewResponse(&orgv1.ListOrgsResponse{Orgs: out}), nil
}

// SECURITY: a person lists only the orgs they belong to; anyone else lists only the orgs they reach.
func listed(ctx context.Context, p session.Principal, roles map[uuid.UUID]string, orgID uuid.UUID) bool {
	if p.IsPerson() && !p.Operator {
		_, member := roles[orgID]
		return member
	}
	return authz.ReachOrg(ctx, orgID)
}

// UpdateOrg changes an organization's display name and slug.
func (s *OrgService) UpdateOrg(
	ctx context.Context,
	req *connect.Request[orgv1.UpdateOrgRequest],
) (*connect.Response[orgv1.UpdateOrgResponse], error) {
	o, err := s.reachable(ctx, req.Msg.GetId(), authz.ReachWholeOrg)
	if err != nil {
		return nil, err
	}
	o, err = s.orgs.Update(ctx, o.ID, req.Msg.GetName(), req.Msg.GetSlug())
	if err != nil {
		return nil, err
	}
	return connect.NewResponse(&orgv1.UpdateOrgResponse{Org: OrgProto(o)}), nil
}

// ListOrgActivity pages an organization's audit events, newest first.
func (s *OrgService) ListOrgActivity(
	ctx context.Context,
	req *connect.Request[orgv1.ListOrgActivityRequest],
) (*connect.Response[orgv1.ListOrgActivityResponse], error) {
	o, err := s.reachable(ctx, req.Msg.GetOrgId(), authz.ReachWholeOrg)
	if err != nil {
		return nil, err
	}
	ctx = tenant.WithOrg(ctx, o.ID)
	if !authz.Allowed(ctx, scope.MemberWrite) {
		return nil, &authz.ForbiddenError{Permission: scope.MemberWrite}
	}
	after, err := audit.ParseCursor(req.Msg.GetPageToken())
	if err != nil {
		return nil, err
	}
	entries, next, err := s.orgs.ListActivity(ctx, o.ID, after, activityPageSize(req.Msg.GetPageSize()))
	if err != nil {
		return nil, err
	}
	out := &orgv1.ListOrgActivityResponse{Events: make([]*orgv1.AuditEvent, 0, len(entries)), NextPageToken: next.Token()}
	for _, e := range entries {
		out.Events = append(out.Events, AuditEventProto(e))
	}
	return connect.NewResponse(out), nil
}

func activityPageSize(n int32) int {
	if n <= 0 {
		return 50
	}
	return min(int(n), 100)
}

// AuditEventProto maps an audit entry to its wire form, every id public.
func AuditEventProto(e audit.Entry) *orgv1.AuditEvent {
	return &orgv1.AuditEvent{
		Id: e.PublicID, OccurredAt: timestamppb.New(e.OccurredAt), ActorKind: string(e.ActorKind), ActorId: e.ActorPublicID,
		ActorEmail: e.ActorEmail, Action: e.Action, TargetKind: e.TargetKind, TargetId: e.TargetID, ProjectId: e.ProjectPublicID,
		Reason: e.Reason, Detail: e.Detail,
	}
}

// SECURITY: an unknown public id and an org out of reach answer the same not-found.
func (s *OrgService) reachable(ctx context.Context, publicID string, reach func(context.Context, uuid.UUID) bool) (*Org, error) {
	o, err := s.orgs.ByPublicID(ctx, publicID)
	if IsNotFoundError(err) {
		return nil, &NotFoundError{}
	}
	if err != nil {
		return nil, err
	}
	if !reach(ctx, o.ID) {
		return nil, &NotFoundError{}
	}
	return o, nil
}
