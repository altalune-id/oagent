package role

import (
	"context"

	"connectrpc.com/connect"
	"github.com/google/uuid"

	rolev1 "altalune.id/oagent/gen/go/role/v1"
	rolev1connect "altalune.id/oagent/gen/go/role/v1/rolev1connect"
	"altalune.id/oagent/internal/kernel/authz"
	"altalune.id/oagent/internal/org/member"
)

// Refs turns org and role public ids into ids and back; ok is false for an unknown public id.
type Refs interface {
	OrgID(ctx context.Context, publicID string) (id uuid.UUID, ok bool, err error)
	OrgPublicID(ctx context.Context, id uuid.UUID) (string, error)
	RoleID(ctx context.Context, publicID string) (id, orgID uuid.UUID, ok bool, err error)
}

// RoleService implements role.v1.RoleService; orgs and roles are named by public ids.
type RoleService struct {
	roles *Service
	refs  Refs
}

// NewControlPlane binds the handler to the role service and the public id lookups.
func NewControlPlane(roles *Service, refs Refs) *RoleService {
	return &RoleService{roles: roles, refs: refs}
}

var _ rolev1connect.RoleServiceHandler = (*RoleService)(nil)

// ListRoles lists an organization's custom roles with their member counts.
func (s *RoleService) ListRoles(
	ctx context.Context,
	req *connect.Request[rolev1.ListRolesRequest],
) (*connect.Response[rolev1.ListRolesResponse], error) {
	orgID, err := s.org(ctx, req.Msg.GetOrgId())
	if err != nil {
		return nil, err
	}
	list, err := s.roles.List(ctx, orgID)
	if err != nil {
		return nil, err
	}
	out := make([]*rolev1.Role, 0, len(list))
	for i := range list {
		out = append(out, toProto(&list[i].Role, req.Msg.GetOrgId(), list[i].MemberCount))
	}
	return connect.NewResponse(&rolev1.ListRolesResponse{Roles: out}), nil
}

// CreateRole adds a custom role to an organization.
func (s *RoleService) CreateRole(
	ctx context.Context,
	req *connect.Request[rolev1.CreateRoleRequest],
) (*connect.Response[rolev1.CreateRoleResponse], error) {
	orgID, err := s.org(ctx, req.Msg.GetOrgId())
	if err != nil {
		return nil, err
	}
	r, err := member.RequesterFrom(ctx)
	if err != nil {
		return nil, err
	}
	created, err := s.roles.Create(ctx, r, orgID, Input{
		Name: req.Msg.GetName(), Description: req.Msg.GetDescription(), Permissions: req.Msg.GetPermissions(),
	})
	if err != nil {
		return nil, err
	}
	return connect.NewResponse(&rolev1.CreateRoleResponse{Role: toProto(created, req.Msg.GetOrgId(), 0)}), nil
}

// UpdateRole replaces a custom role's name, description and permissions.
func (s *RoleService) UpdateRole(
	ctx context.Context,
	req *connect.Request[rolev1.UpdateRoleRequest],
) (*connect.Response[rolev1.UpdateRoleResponse], error) {
	id, orgID, err := s.reachable(ctx, req.Msg.GetId())
	if err != nil {
		return nil, err
	}
	r, err := member.RequesterFrom(ctx)
	if err != nil {
		return nil, err
	}
	updated, err := s.roles.Update(ctx, r, orgID, id, Input{
		Name: req.Msg.GetName(), Description: req.Msg.GetDescription(), Permissions: req.Msg.GetPermissions(),
	})
	if err != nil {
		return nil, err
	}
	orgPub, err := s.refs.OrgPublicID(ctx, orgID)
	if err != nil {
		return nil, err
	}
	return connect.NewResponse(&rolev1.UpdateRoleResponse{Role: toProto(updated, orgPub, 0)}), nil
}

// DeleteRole removes a custom role nobody holds.
func (s *RoleService) DeleteRole(
	ctx context.Context,
	req *connect.Request[rolev1.DeleteRoleRequest],
) (*connect.Response[rolev1.DeleteRoleResponse], error) {
	id, orgID, err := s.reachable(ctx, req.Msg.GetId())
	if err != nil {
		return nil, err
	}
	r, err := member.RequesterFrom(ctx)
	if err != nil {
		return nil, err
	}
	if err := s.roles.Delete(ctx, r, orgID, id); err != nil {
		return nil, err
	}
	return connect.NewResponse(&rolev1.DeleteRoleResponse{}), nil
}

// SECURITY: an unknown org and an org out of reach answer the same not-found.
func (s *RoleService) org(ctx context.Context, publicID string) (uuid.UUID, error) {
	id, ok, err := s.refs.OrgID(ctx, publicID)
	if err != nil {
		return uuid.Nil, err
	}
	if !ok || !authz.ReachWholeOrg(ctx, id) {
		return uuid.Nil, &NotFoundError{}
	}
	return id, nil
}

// SECURITY: an unknown role and a role of an org out of reach answer the same not-found.
func (s *RoleService) reachable(ctx context.Context, publicID string) (id, orgID uuid.UUID, err error) {
	id, orgID, ok, err := s.refs.RoleID(ctx, publicID)
	if err != nil {
		return uuid.Nil, uuid.Nil, err
	}
	if !ok || !authz.ReachWholeOrg(ctx, orgID) {
		return uuid.Nil, uuid.Nil, &NotFoundError{}
	}
	return id, orgID, nil
}

func toProto(r *Role, orgPublicID string, members int64) *rolev1.Role {
	return &rolev1.Role{
		Id: r.PublicID, OrgId: orgPublicID, Name: r.Name, Description: r.Description,
		Permissions: r.Permissions, MemberCount: members,
	}
}
