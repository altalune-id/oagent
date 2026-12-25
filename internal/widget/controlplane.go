package widget

import (
	"context"
	"time"

	"connectrpc.com/connect"
	"google.golang.org/protobuf/types/known/timestamppb"

	"altalune.id/oagent/apperror"
	widgetv1 "altalune.id/oagent/gen/go/widget/v1"
	"altalune.id/oagent/gen/go/widget/v1/widgetv1connect"
	"altalune.id/oagent/internal/kernel/authz"
	"altalune.id/oagent/internal/kernel/session"
	"altalune.id/oagent/internal/kernel/tenant"
	"altalune.id/oagent/scope"
)

// WidgetService implements widget.v1.WidgetService; every id it takes and returns is a public id.
type WidgetService struct {
	widgets *Service
	agents  Agents
	refs    Refs
}

// NewControlPlane binds the handler to the widget service and the agent, org and project public id lookups.
func NewControlPlane(widgets *Service, agents Agents, refs Refs) *WidgetService {
	return &WidgetService{widgets: widgets, agents: agents, refs: refs}
}

var _ widgetv1connect.WidgetServiceHandler = (*WidgetService)(nil)

// GetWidget loads an agent's widget with the recommended settings.
func (s *WidgetService) GetWidget(
	ctx context.Context,
	req *connect.Request[widgetv1.GetWidgetRequest],
) (*connect.Response[widgetv1.GetWidgetResponse], error) {
	ctx, agent, err := s.agent(ctx, req.Msg.GetAgentId())
	if err != nil {
		return nil, err
	}
	w, err := s.widgets.ByAgent(ctx, agent.ID)
	if err != nil {
		return nil, err
	}
	out, err := s.toProto(ctx, w)
	if err != nil {
		return nil, err
	}
	info, canSwitchOn := s.widgets.Server()
	return connect.NewResponse(&widgetv1.GetWidgetResponse{Widget: out, Defaults: defaultsToProto(), Server: &widgetv1.WidgetServer{
		CanSwitchOn: canSwitchOn, BaseUrl: info.BaseURL, ScriptUrl: info.ScriptURL, PageEmbed: info.PageEmbed, DirectLink: info.DirectLink,
	}}), nil
}

// CreateWidget creates the widget of an agent.
func (s *WidgetService) CreateWidget(
	ctx context.Context,
	req *connect.Request[widgetv1.CreateWidgetRequest],
) (*connect.Response[widgetv1.CreateWidgetResponse], error) {
	ctx, agent, err := s.agent(ctx, req.Msg.GetAgentId())
	if err != nil {
		return nil, err
	}
	w, err := s.widgets.Create(ctx, agent, settingsFrom(req.Msg))
	if err != nil {
		return nil, err
	}
	out, err := s.toProto(ctx, w)
	if err != nil {
		return nil, err
	}
	return connect.NewResponse(&widgetv1.CreateWidgetResponse{Widget: out, Defaults: defaultsToProto()}), nil
}

// UpdateWidget replaces a widget's settings.
func (s *WidgetService) UpdateWidget(
	ctx context.Context,
	req *connect.Request[widgetv1.UpdateWidgetRequest],
) (*connect.Response[widgetv1.UpdateWidgetResponse], error) {
	ctx, ref, err := s.reachable(ctx, req.Msg.GetId())
	if err != nil {
		return nil, err
	}
	var w *Widget
	if at := req.Msg.GetExpectedUpdatedAt(); at != nil {
		w, err = s.widgets.UpdateSeen(ctx, ref.ID, settingsFrom(req.Msg), at.AsTime())
	} else {
		w, err = s.widgets.Update(ctx, ref.ID, settingsFrom(req.Msg))
	}
	if err != nil {
		return nil, err
	}
	out, err := s.toProto(ctx, w)
	if err != nil {
		return nil, err
	}
	return connect.NewResponse(&widgetv1.UpdateWidgetResponse{Widget: out, Defaults: defaultsToProto()}), nil
}

// DeleteWidget deletes a widget by id.
func (s *WidgetService) DeleteWidget(
	ctx context.Context,
	req *connect.Request[widgetv1.DeleteWidgetRequest],
) (*connect.Response[widgetv1.DeleteWidgetResponse], error) {
	ctx, ref, err := s.reachable(ctx, req.Msg.GetId())
	if err != nil {
		return nil, err
	}
	if err := s.widgets.Delete(ctx, ref.ID); err != nil {
		return nil, err
	}
	return connect.NewResponse(&widgetv1.DeleteWidgetResponse{}), nil
}

// EndWidgetSessions ends every open session of a widget.
func (s *WidgetService) EndWidgetSessions(
	ctx context.Context,
	req *connect.Request[widgetv1.EndWidgetSessionsRequest],
) (*connect.Response[widgetv1.EndWidgetSessionsResponse], error) {
	ctx, ref, err := s.reachable(ctx, req.Msg.GetId())
	if err != nil {
		return nil, err
	}
	w, err := s.widgets.EndSessions(ctx, ref.ID)
	if err != nil {
		return nil, err
	}
	out, err := s.toProto(ctx, w)
	if err != nil {
		return nil, err
	}
	return connect.NewResponse(&widgetv1.EndWidgetSessionsResponse{Widget: out}), nil
}

// CreatePreviewSession returns a session that previews the widget as the signed-in member.
func (s *WidgetService) CreatePreviewSession(
	ctx context.Context,
	req *connect.Request[widgetv1.CreatePreviewSessionRequest],
) (*connect.Response[widgetv1.CreatePreviewSessionResponse], error) {
	ctx, ref, err := s.reachable(ctx, req.Msg.GetId())
	if err != nil {
		return nil, err
	}
	// SECURITY: a preview acts as a member, so only a person gets one; an API key never does.
	p := session.PrincipalFrom(ctx)
	if !p.IsPerson() {
		return nil, apperror.New(apperror.CodeForbidden, "Only a signed-in member may preview a widget").
			WithMeta(map[string]string{"permission": scope.RunCreate})
	}
	member, err := s.refs.UserPublicID(ctx, p.UserID)
	if err != nil {
		return nil, err
	}
	g, err := s.widgets.IssuePreview(ctx, ref.ID, member)
	if err != nil {
		return nil, err
	}
	return connect.NewResponse(&widgetv1.CreatePreviewSessionResponse{Token: g.Token, ExpiresIn: g.ExpiresIn}), nil
}

// GetWidgetUsage returns what is used of a widget's daily cap today.
func (s *WidgetService) GetWidgetUsage(
	ctx context.Context,
	req *connect.Request[widgetv1.GetWidgetUsageRequest],
) (*connect.Response[widgetv1.GetWidgetUsageResponse], error) {
	ctx, ref, err := s.reachable(ctx, req.Msg.GetId())
	if err != nil {
		return nil, err
	}
	u, err := s.widgets.Usage(ctx, ref.ID)
	if err != nil {
		return nil, err
	}
	return connect.NewResponse(&widgetv1.GetWidgetUsageResponse{
		Day: u.Day.Format(time.DateOnly), Runs: u.Runs, DailyRunCap: u.Cap, ResetsAt: timestamppb.New(u.ResetsAt),
	}), nil
}

// SECURITY: unknown and out-of-reach agents answer as a missing widget; a reached agent scopes the call to its org.
func (s *WidgetService) agent(ctx context.Context, publicID string) (context.Context, AgentRef, error) {
	ref, ok, err := s.agents.Resolve(ctx, publicID)
	if err != nil {
		return ctx, AgentRef{}, err
	}
	if !ok || !authz.ReachResource(ctx, ref.OrgID, ref.ProjectID, ref.ID) {
		return ctx, AgentRef{}, &NotFoundError{}
	}
	return tenant.WithOrg(ctx, ref.OrgID), ref, nil
}

// SECURITY: a widget is reached through its agent; unknown and out-of-reach answer the same not-found.
func (s *WidgetService) reachable(ctx context.Context, publicID string) (context.Context, Ref, error) {
	ref, err := s.widgets.Resolve(ctx, publicID)
	if err != nil {
		return ctx, Ref{}, err
	}
	if !authz.ReachResource(ctx, ref.OrgID, ref.ProjectID, ref.AgentID) {
		return ctx, Ref{}, &NotFoundError{}
	}
	return tenant.WithOrg(ctx, ref.OrgID), ref, nil
}

func (s *WidgetService) toProto(ctx context.Context, w *Widget) (*widgetv1.Widget, error) {
	orgPub, err := s.refs.OrgPublicID(ctx, w.OrgID)
	if err != nil {
		return nil, err
	}
	projectPub, err := s.refs.ProjectPublicID(ctx, w.ProjectID)
	if err != nil {
		return nil, err
	}
	agentPub, err := s.agents.PublicID(ctx, w.AgentID)
	if err != nil {
		return nil, err
	}
	return &widgetv1.Widget{
		Id: w.PublicID, OrgId: orgPub, ProjectId: projectPub, AgentId: agentPub, Name: w.Name,
		Enabled: w.Enabled, AllowAnonymous: w.AllowAnonymous, AllowSigned: w.AllowSigned, DirectLink: w.DirectLink,
		AllowedOrigins: w.AllowedOrigins, DailyRunCap: w.DailyRunCap,
		Config: configToProto(w.Config), EffectiveConfig: configToProto(w.Config.Effective()),
		CreatedAt: timestamppb.New(w.CreatedAt), UpdatedAt: timestamppb.New(w.UpdatedAt),
	}, nil
}
