package auth

import (
	"context"

	"connectrpc.com/connect"
	"github.com/google/uuid"
	"google.golang.org/protobuf/types/known/timestamppb"

	authv1 "altalune.id/oagent/gen/go/auth/v1"
	authv1connect "altalune.id/oagent/gen/go/auth/v1/authv1connect"
	"altalune.id/oagent/internal/kernel/authn"
	"altalune.id/oagent/internal/kernel/authz"
	"altalune.id/oagent/internal/kernel/session"
	"altalune.id/oagent/internal/org"
	"altalune.id/oagent/internal/project"
	"altalune.id/oagent/internal/user"
)

// Profiles changes the signed-in person's own account; *Service implements it.
type Profiles interface {
	UpdateProfile(ctx context.Context, userID uuid.UUID, name string) (*user.User, error)
	ChangePassword(ctx context.Context, userID uuid.UUID, keepSID, current, next string) error
	SignOutEverywhere(ctx context.Context, userID uuid.UUID) error
	SetActiveOrg(ctx context.Context, sid string, p session.Principal, orgID uuid.UUID) (session.Principal, error)
	CreateOwnOrg(ctx context.Context, userID uuid.UUID, name, slug string) (*org.Org, error)
	ListMyInvites(ctx context.Context, userID uuid.UUID) ([]PendingInvite, error)
	AcceptMyInvite(ctx context.Context, userID uuid.UUID, publicID string) (uuid.UUID, error)
}

// AuthService implements auth.v1.AuthService; every id it returns is a public id.
type AuthService struct {
	orgs      OrgGetter
	projects  ProjectGetter
	users     UserGetter
	profiles  Profiles
	passwords bool
}

var _ authv1connect.AuthServiceHandler = (*AuthService)(nil)

// NewControlPlane binds the handler to the org, project and user lookups whoami fills names and public ids from.
func NewControlPlane(orgs OrgGetter, projects ProjectGetter, users UserGetter) *AuthService {
	return &AuthService{orgs: orgs, projects: projects, users: users}
}

// WithProfiles serves the profile RPCs over p.
func (s *AuthService) WithProfiles(p Profiles) *AuthService {
	s.profiles = p
	return s
}

// WithPasswords reports on whoami whether password sign-in is on, so a person with a password may change it.
func (s *AuthService) WithPasswords(on bool) *AuthService {
	s.passwords = on
	return s
}

// UpdateProfile sets the signed-in person's name.
func (s *AuthService) UpdateProfile(
	ctx context.Context,
	req *connect.Request[authv1.UpdateProfileRequest],
) (*connect.Response[authv1.UpdateProfileResponse], error) {
	p, err := person(ctx)
	if err != nil {
		return nil, err
	}
	u, err := s.profiles.UpdateProfile(ctx, p.UserID, req.Msg.GetName())
	if err != nil {
		return nil, err
	}
	return connect.NewResponse(&authv1.UpdateProfileResponse{UserId: u.PublicID, Name: u.Name}), nil
}

// ChangePassword sets a new password after checking the current one and signs out every other session.
func (s *AuthService) ChangePassword(
	ctx context.Context,
	req *connect.Request[authv1.ChangePasswordRequest],
) (*connect.Response[authv1.ChangePasswordResponse], error) {
	p, err := person(ctx)
	if err != nil {
		return nil, err
	}
	sid, _ := session.SIDFrom(ctx)
	if err := s.profiles.ChangePassword(ctx, p.UserID, sid, req.Msg.GetCurrentPassword(), req.Msg.GetNewPassword()); err != nil {
		return nil, err
	}
	return connect.NewResponse(&authv1.ChangePasswordResponse{}), nil
}

// CreateOwnOrg creates an org the signed-in person owns, with its default project, where this deployment lets people do so.
func (s *AuthService) CreateOwnOrg(
	ctx context.Context, req *connect.Request[authv1.CreateOwnOrgRequest],
) (*connect.Response[authv1.CreateOwnOrgResponse], error) {
	p, err := person(ctx)
	if err != nil {
		return nil, err
	}
	o, err := s.profiles.CreateOwnOrg(ctx, p.UserID, req.Msg.GetName(), req.Msg.GetSlug())
	if err != nil {
		return nil, err
	}
	return connect.NewResponse(&authv1.CreateOwnOrgResponse{Org: org.OrgProto(o)}), nil
}

// ListMyInvites lists the live invites addressed to the signed-in person's email in every org.
func (s *AuthService) ListMyInvites(
	ctx context.Context, _ *connect.Request[authv1.ListMyInvitesRequest],
) (*connect.Response[authv1.ListMyInvitesResponse], error) {
	p, err := person(ctx)
	if err != nil {
		return nil, err
	}
	list, err := s.profiles.ListMyInvites(ctx, p.UserID)
	if err != nil {
		return nil, err
	}
	out := make([]*authv1.MyInvite, 0, len(list))
	for _, inv := range list {
		out = append(out, &authv1.MyInvite{
			Id: inv.ID, OrgId: inv.OrgID, OrgName: inv.OrgName, Role: inv.Role, RoleName: inv.RoleName,
			InviterName: inv.InviterName, ExpiresAt: timestamppb.New(inv.ExpiresAt),
		})
	}
	return connect.NewResponse(&authv1.ListMyInvitesResponse{Invites: out}), nil
}

// AcceptMyInvite accepts one of the signed-in person's invites and answers the org it joins.
func (s *AuthService) AcceptMyInvite(
	ctx context.Context, req *connect.Request[authv1.AcceptMyInviteRequest],
) (*connect.Response[authv1.AcceptMyInviteResponse], error) {
	p, err := person(ctx)
	if err != nil {
		return nil, err
	}
	orgID, err := s.profiles.AcceptMyInvite(ctx, p.UserID, req.Msg.GetInviteId())
	if err != nil {
		return nil, err
	}
	o, err := s.orgs.Get(ctx, orgID)
	if err != nil {
		return nil, err
	}
	return connect.NewResponse(&authv1.AcceptMyInviteResponse{Org: org.OrgProto(o)}), nil
}

// SignOutEverywhere ends every session of the signed-in person, this one too.
func (s *AuthService) SignOutEverywhere(
	ctx context.Context,
	_ *connect.Request[authv1.SignOutEverywhereRequest],
) (*connect.Response[authv1.SignOutEverywhereResponse], error) {
	p, err := person(ctx)
	if err != nil {
		return nil, err
	}
	if err := s.profiles.SignOutEverywhere(ctx, p.UserID); err != nil {
		return nil, err
	}
	return connect.NewResponse(&authv1.SignOutEverywhereResponse{SignedOut: true}), nil
}

// SetActiveOrg makes an org the person belongs to the active one of this session and returns the new Whoami.
func (s *AuthService) SetActiveOrg(
	ctx context.Context,
	req *connect.Request[authv1.SetActiveOrgRequest],
) (*connect.Response[authv1.SetActiveOrgResponse], error) {
	p, err := person(ctx)
	if err != nil {
		return nil, err
	}
	sid, ok := session.SIDFrom(ctx)
	if !ok {
		return nil, &authn.UnauthorizedError{}
	}
	o, err := s.orgs.ByPublicID(ctx, req.Msg.GetOrgId())
	if err != nil {
		return nil, err
	}
	next, err := s.profiles.SetActiveOrg(ctx, sid, p, o.ID)
	if err != nil {
		return nil, err
	}
	me, err := s.Whoami(session.WithTenant(session.PrincipalInto(ctx, next), next), connect.NewRequest(&authv1.WhoamiRequest{}))
	if err != nil {
		return nil, err
	}
	return connect.NewResponse(&authv1.SetActiveOrgResponse{Me: me.Msg}), nil
}

// SupportSessionProto maps a support session and the org it visits to its wire form, every id public.
func SupportSessionProto(o *org.Org, sup *session.Support) *authv1.SupportSession {
	return &authv1.SupportSession{
		OrgId: o.PublicID, OrgSlug: o.Slug, OrgName: o.Name, Reason: sup.Reason, Mode: string(sup.Mode),
		ExpiresAt: timestamppb.New(sup.ExpiresAt),
	}
}

// SECURITY: keys, basic auth and the system principal never change a person's account.
func person(ctx context.Context) (session.Principal, error) {
	p := session.PrincipalFrom(ctx)
	switch {
	case p.Source == "":
		return session.Principal{}, &authn.UnauthorizedError{}
	case !p.IsPerson():
		return session.Principal{}, &authz.ForbiddenError{}
	}
	return p, nil
}

// Whoami describes the request's Principal; a request without one is unauthenticated.
func (s *AuthService) Whoami(
	ctx context.Context,
	_ *connect.Request[authv1.WhoamiRequest],
) (*connect.Response[authv1.WhoamiResponse], error) {
	p := session.PrincipalFrom(ctx)
	if p.Source == "" {
		return nil, &authn.UnauthorizedError{}
	}
	out := &authv1.WhoamiResponse{
		Source:      string(p.Source),
		Email:       p.Email,
		Name:        p.Name,
		AvatarUrl:   p.AvatarURL,
		KeyHint:     p.KeyHint,
		Permissions: p.Scopes,
		Operator:    p.Operator,
		Staff:       p.Staff,
		OrgCreation: p.IsPerson() && s.orgs.CreationAllowed(),
	}
	if p.UserID != uuid.Nil {
		u, err := s.users.ByID(ctx, p.UserID)
		switch {
		case err == nil:
			out.UserId, out.Name = u.PublicID, u.Name
			out.Passwords = s.passwords && u.HasPassword()
			if p.IsPerson() && p.ActiveOrgID == uuid.Nil && s.profiles != nil {
				list, err := s.profiles.ListMyInvites(ctx, p.UserID)
				if err != nil {
					return nil, err
				}
				out.PendingInviteCount = int32(len(list)) //nolint:gosec // G115: at most one live invite per org.
			}
		case !user.IsNotFoundError(err):
			return nil, err
		}
	}
	if p.ActiveOrgID != uuid.Nil {
		o, err := s.orgs.Get(ctx, p.ActiveOrgID)
		switch {
		case err == nil:
			out.ActiveOrgId, out.ActiveOrgSlug = o.PublicID, o.Slug
			if p.Support != nil && p.Support.OrgID == o.ID {
				out.Support = SupportSessionProto(o, p.Support)
			}
		case !org.IsNotFoundError(err):
			return nil, err
		}
	}
	if p.ActiveProjectID != uuid.Nil {
		pr, err := s.projects.Get(ctx, p.ActiveProjectID)
		switch {
		case err == nil:
			out.ActiveProjectId = pr.PublicID
		case !project.IsNotFoundError(err):
			return nil, err
		}
	}
	if p.OwnerID != uuid.Nil {
		u, err := s.users.ByID(ctx, p.OwnerID)
		switch {
		case err == nil:
			out.OwnerId = u.PublicID
			out.Email, out.Name, out.AvatarUrl = u.Email, u.Name, u.AvatarURL
		case !user.IsNotFoundError(err):
			return nil, err
		}
	}
	return connect.NewResponse(out), nil
}
