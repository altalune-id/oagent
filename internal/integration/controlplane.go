package integration

import (
	"context"
	"net/url"

	"connectrpc.com/connect"
	"github.com/google/uuid"
	"google.golang.org/protobuf/types/known/timestamppb"

	integrationv1 "altalune.id/oagent/gen/go/integration/v1"
	"altalune.id/oagent/gen/go/integration/v1/integrationv1connect"
	"altalune.id/oagent/internal/kernel/authz"
	"altalune.id/oagent/internal/kernel/tenant"
)

// IntegrationService implements integration.v1.IntegrationService; every id it takes and returns is a public id.
type IntegrationService struct {
	svc    *Service
	refs   Refs
	people People
}

// NewControlPlane binds the handler to the service, the project lookup and the member lookup.
func NewControlPlane(svc *Service, refs Refs, people People) *IntegrationService {
	return &IntegrationService{svc: svc, refs: refs, people: people}
}

var _ integrationv1connect.IntegrationServiceHandler = (*IntegrationService)(nil)

// ListIntegrations lists the catalog with each listing's state in the project.
func (s *IntegrationService) ListIntegrations(
	ctx context.Context,
	req *connect.Request[integrationv1.ListIntegrationsRequest],
) (*connect.Response[integrationv1.ListIntegrationsResponse], error) {
	ctx, projectID, err := s.project(ctx, req.Msg.GetProjectId(), authz.ReachProject)
	if err != nil {
		return nil, err
	}
	entries, err := s.svc.List(ctx, projectID)
	if err != nil {
		return nil, err
	}
	out := make([]*integrationv1.Integration, 0, len(entries))
	for _, e := range entries {
		p, err := s.toProto(ctx, e)
		if err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return connect.NewResponse(&integrationv1.ListIntegrationsResponse{Integrations: out}), nil
}

// DisconnectIntegration ends the listing's grant in the project and returns its new state.
func (s *IntegrationService) DisconnectIntegration(
	ctx context.Context,
	req *connect.Request[integrationv1.DisconnectIntegrationRequest],
) (*connect.Response[integrationv1.DisconnectIntegrationResponse], error) {
	ctx, projectID, err := s.project(ctx, req.Msg.GetProjectId(), authz.ReachWholeProject)
	if err != nil {
		return nil, err
	}
	e, err := s.svc.Disconnect(ctx, projectID, req.Msg.GetCatalogId())
	if err != nil {
		return nil, err
	}
	p, err := s.toProto(ctx, e)
	if err != nil {
		return nil, err
	}
	return connect.NewResponse(&integrationv1.DisconnectIntegrationResponse{Integration: p}), nil
}

// SECURITY: an unknown or unreachable project answers the same not-found; a reached project scopes the call to its org.
func (s *IntegrationService) project(
	ctx context.Context, publicID string, reach func(ctx context.Context, orgID, projectID uuid.UUID) bool,
) (context.Context, uuid.UUID, error) {
	id, orgID, ok, err := s.refs.ProjectID(ctx, publicID)
	if err != nil {
		return ctx, uuid.Nil, err
	}
	if !ok || !reach(ctx, orgID, id) {
		return ctx, uuid.Nil, &NotFoundError{}
	}
	return tenant.WithOrg(ctx, orgID), id, nil
}

// SECURITY: tokens and the sealed credential never leave the server; the wire carries the listing, its state and who connected it.
func (s *IntegrationService) toProto(ctx context.Context, e Entry) (*integrationv1.Integration, error) {
	out := &integrationv1.Integration{
		CatalogId: e.Listing.ID, Name: e.Listing.Name, Description: e.Listing.Description, ToolPrefix: e.Listing.ToolPrefix,
		Status: statusToProto(e.Status), Reason: e.Reason,
	}
	if e.Server != nil {
		out.McpServerId = e.Server.PublicID
	}
	g := e.Grant
	if g == nil {
		return out, nil
	}
	out.Account = g.Email
	if out.Account == "" {
		out.Account = g.Subject
	}
	if u, err := url.Parse(g.Issuer); err == nil {
		out.IssuerHost = u.Host
	}
	publicID, name, email, err := s.people.Person(ctx, g.ConnectedBy)
	if err != nil {
		return nil, err
	}
	out.ConnectedById, out.ConnectedByName = publicID, name
	if out.ConnectedByName == "" {
		out.ConnectedByName = email
	}
	out.ConnectedAt = timestamppb.New(g.CreatedAt)
	return out, nil
}

func statusToProto(st EntryStatus) integrationv1.IntegrationStatus {
	switch st {
	case StatusNotConnected:
		return integrationv1.IntegrationStatus_INTEGRATION_STATUS_NOT_CONNECTED
	case StatusConnected:
		return integrationv1.IntegrationStatus_INTEGRATION_STATUS_CONNECTED
	case StatusReconnectNeeded:
		return integrationv1.IntegrationStatus_INTEGRATION_STATUS_RECONNECT_NEEDED
	}
	return integrationv1.IntegrationStatus_INTEGRATION_STATUS_UNSPECIFIED
}
