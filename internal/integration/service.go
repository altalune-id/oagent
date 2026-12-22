package integration

import (
	"context"
	"slices"

	"github.com/google/uuid"

	"altalune.id/oagent/apperror"
	"altalune.id/oagent/internal/kernel/db"
	"altalune.id/oagent/internal/mcpserver"
	"altalune.id/oagent/internal/oauthgrant"
	"altalune.id/oagent/scope"
)

// Service lists the catalog, starts a connect and disconnects a listing in a project.
type Service struct {
	catalog    Catalog
	servers    Servers
	grants     Grants
	uow        db.Transactor
	unexpected apperror.UnexpectedFunc
}

// StartInput is a member's request to connect a listing in a project.
type StartInput struct {
	OrgID, ProjectID, UserID uuid.UUID
	SessionID, LoginHint     string
	CatalogID, ReturnPath    string
}

// NewService builds a Service over the catalog; Disconnect runs as a unit of work on uow.
func NewService(catalog Catalog, servers Servers, grants Grants, uow db.Transactor, unexpected apperror.UnexpectedFunc) *Service {
	return &Service{catalog: catalog, servers: servers, grants: grants, uow: uow, unexpected: unexpected}
}

// List returns every listing with its state in projectID.
func (s *Service) List(ctx context.Context, projectID uuid.UUID) ([]Entry, error) {
	servers, err := s.servers.List(ctx, projectID)
	if err != nil {
		return nil, s.errOrReport(ctx, "integration: list servers", err)
	}
	listings := s.catalog.Listings()
	out := make([]Entry, 0, len(listings))
	for _, l := range listings {
		e, err := s.entry(ctx, l, servers)
		if err != nil {
			return nil, s.errOrReport(ctx, "integration: list", err)
		}
		out = append(out, e)
	}
	return out, nil
}

// Start begins the connect of listing in.CatalogID and returns the authorize URL; the web handler reports its unexpected errors.
func (s *Service) Start(ctx context.Context, in StartInput) (string, error) {
	l, ok := s.catalog.Listing(in.CatalogID)
	if !ok {
		return "", &NotFoundError{}
	}
	servers, err := s.servers.List(ctx, in.ProjectID)
	if err != nil {
		return "", err
	}
	if slices.ContainsFunc(servers, func(sv *mcpserver.Server) bool { return sv.Name == l.ToolPrefix && sv.CatalogID == "" }) {
		return "", &oauthgrant.ConnectRefusedError{Reason: oauthgrant.RefusedTargetConflict}
	}
	u, err := s.grants.Begin(ctx, oauthgrant.BeginInput{
		OrgID: in.OrgID, ProjectID: in.ProjectID, UserID: in.UserID, SessionID: in.SessionID, LoginHint: in.LoginHint,
		Target:     oauthgrant.PendingTarget{Kind: oauthgrant.TargetMCPServer, Ref: l.ID},
		Resource:   l.URL,
		Scopes:     l.Scopes,
		Permission: scope.McpserverWrite,
		ReturnPath: in.ReturnPath,
	})
	return u, err
}

// Finish implements oauthgrant.Finisher: it creates or repoints the listing's server and returns its id.
func (s *Service) Finish(ctx context.Context, c oauthgrant.Connection) (uuid.UUID, error) {
	l, ok := s.catalog.Listing(c.Target.Ref)
	if !ok {
		return uuid.Nil, &oauthgrant.ConnectRefusedError{Reason: oauthgrant.RefusedFailed}
	}
	if c.Resource != l.URL {
		return uuid.Nil, &oauthgrant.ConnectRefusedError{Reason: oauthgrant.RefusedResourceMismatch}
	}
	srv, err := s.servers.ConnectCatalog(ctx, c.ProjectID, mcpserver.CatalogInput{CatalogID: l.ID, Name: l.ToolPrefix, URL: l.URL})
	if mcpserver.IsAlreadyExistsError(err) {
		return uuid.Nil, &oauthgrant.ConnectRefusedError{Reason: oauthgrant.RefusedTargetConflict, Cause: err}
	}
	if err != nil {
		return uuid.Nil, err
	}
	return srv.ID, nil
}

// Disconnect ends the grant of listing catalogID in projectID, keeps its server, and returns the listing's new state.
func (s *Service) Disconnect(ctx context.Context, projectID uuid.UUID, catalogID string) (Entry, error) {
	l, ok := s.catalog.Listing(catalogID)
	if !ok {
		return Entry{}, &NotFoundError{}
	}
	err := s.uow.RunInTx(ctx, func(ctx context.Context) error {
		servers, err := s.servers.List(ctx, projectID)
		if err != nil {
			return err
		}
		i := slices.IndexFunc(servers, func(sv *mcpserver.Server) bool { return sv.CatalogID == l.ID })
		if i < 0 {
			return &mcpserver.NotFoundError{}
		}
		return s.grants.Revoke(ctx, oauthgrant.Target{Kind: oauthgrant.TargetMCPServer, ID: servers[i].ID}, oauthgrant.ReasonDisconnected)
	})
	if err != nil {
		return Entry{}, s.errOrReport(ctx, "integration: disconnect", err)
	}
	servers, err := s.servers.List(ctx, projectID)
	if err != nil {
		return Entry{}, s.errOrReport(ctx, "integration: disconnect", err)
	}
	e, err := s.entry(ctx, l, servers)
	if err != nil {
		return Entry{}, s.errOrReport(ctx, "integration: disconnect", err)
	}
	return e, nil
}

func (s *Service) entry(ctx context.Context, l Listing, servers []*mcpserver.Server) (Entry, error) {
	e := Entry{Listing: l, Status: StatusNotConnected}
	i := slices.IndexFunc(servers, func(sv *mcpserver.Server) bool { return sv.CatalogID == l.ID })
	if i < 0 {
		return e, nil
	}
	e.Server = servers[i]
	g, err := s.grants.Find(ctx, oauthgrant.Target{Kind: oauthgrant.TargetMCPServer, ID: e.Server.ID})
	if err != nil {
		return Entry{}, err
	}
	switch {
	case g == nil, g.Status == oauthgrant.StatusReconnectNeeded && g.LastError == oauthgrant.ReasonDisconnected:
	case g.Status == oauthgrant.StatusReconnectNeeded:
		e.Status, e.Reason, e.Grant = StatusReconnectNeeded, string(g.LastError), g
	case e.Server.URL != l.URL:
		e.Status, e.Reason, e.Grant = StatusReconnectNeeded, string(oauthgrant.ReasonURLChanged), g
	default:
		e.Status, e.Grant = StatusConnected, g
	}
	return e, nil
}

func (s *Service) errOrReport(ctx context.Context, message string, err error) error {
	if IsExpectedError(err) {
		return err
	}
	return s.unexpected(ctx, message, err)
}
