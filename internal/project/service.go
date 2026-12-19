package project

import (
	"context"
	"strings"

	"github.com/google/uuid"

	"altalune.id/oagent/apperror"
	"altalune.id/oagent/internal/kernel/db"
	"altalune.id/oagent/internal/kernel/limits"
	"altalune.id/oagent/internal/kernel/tenant"
	slugpkg "altalune.id/oagent/slug"
)

// Service is the project application service: the driving port surfaces call.
type Service struct {
	store      Store
	uow        db.Transactor
	unexpected apperror.UnexpectedFunc
	limits     Limits
}

// NewService builds a Service over store that runs each create in a unit of work on uow.
func NewService(store Store, uow db.Transactor, unexpected apperror.UnexpectedFunc) *Service {
	return &Service{store: store, uow: uow, unexpected: unexpected}
}

// WithLimits makes Create check the org.projects limit.
func (s *Service) WithLimits(l Limits) *Service {
	s.limits = l
	return s
}

// CreateRequest is the input to Create.
type CreateRequest struct {
	OrgID     uuid.UUID
	Slug      string
	Name      string
	CreatedBy uuid.UUID
}

// Create validates and persists a new project within an org. An empty slug is generated, retrying on collision.
func (s *Service) Create(ctx context.Context, req CreateRequest) (*Project, error) {
	if req.OrgID == uuid.Nil {
		return nil, apperror.Invalid("organization_id", apperror.FieldRequired)
	}
	ctx = tenant.WithOrg(ctx, req.OrgID)
	if strings.TrimSpace(req.Slug) == "" {
		return s.createGenerated(ctx, req)
	}
	p, err := NewProject(req.OrgID, req.Slug, req.Name, req.CreatedBy)
	if err != nil {
		return nil, err
	}
	if err := s.save(ctx, p); err != nil {
		return nil, s.errOrReport(ctx, "project: create", err)
	}
	return p, nil
}

func (s *Service) save(ctx context.Context, p *Project) error {
	return s.uow.RunInTx(ctx, func(ctx context.Context) error {
		if err := s.checkProjects(ctx, p.OrgID); err != nil {
			return err
		}
		return s.store.Save(ctx, p)
	})
}

func (s *Service) checkProjects(ctx context.Context, orgID uuid.UUID) error {
	if s.limits == nil {
		return nil
	}
	org := limits.Subject{Kind: limits.SubjectOrg, ID: orgID}
	if err := s.limits.Lock(ctx, org); err != nil {
		return err
	}
	n, err := s.store.Count(ctx, orgID)
	if err != nil {
		return err
	}
	return s.limits.Check(ctx, limits.OrgProjects, org, n)
}

func (s *Service) createGenerated(ctx context.Context, req CreateRequest) (*Project, error) {
	p, err := slugpkg.Retry(slugpkg.MaxAttempts, IsAlreadyExistsError, func(candidate string) (*Project, error) {
		p, err := NewProject(req.OrgID, candidate, req.Name, req.CreatedBy)
		if err != nil {
			return nil, err
		}
		return p, s.save(ctx, p)
	})
	if err != nil {
		return nil, s.errOrReport(ctx, "project: create", err)
	}
	return p, nil
}

// Get loads a project by id.
func (s *Service) Get(ctx context.Context, id uuid.UUID) (*Project, error) {
	p, err := s.store.ByID(ctx, id)
	if err != nil {
		return nil, s.errOrReport(ctx, "project: get", err)
	}
	return p, nil
}

// Resolve names publicID's project and its org, in any org; the caller checks reach before it reads the project.
func (s *Service) Resolve(ctx context.Context, publicID string) (Ref, error) {
	r, err := s.store.Resolve(ctx, publicID)
	if err != nil {
		return Ref{}, s.errOrReport(ctx, "project: resolve", err)
	}
	return r, nil
}

// BySlug loads a project by slug within an org.
func (s *Service) BySlug(ctx context.Context, orgID uuid.UUID, slug string) (*Project, error) {
	ctx = tenant.WithOrg(ctx, orgID)
	p, err := s.store.BySlug(ctx, orgID, slug)
	if err != nil {
		return nil, s.errOrReport(ctx, "project: by slug", err)
	}
	return p, nil
}

// List returns an organization's projects.
func (s *Service) List(ctx context.Context, orgID uuid.UUID) ([]*Project, error) {
	ctx = tenant.WithOrg(ctx, orgID)
	projects, err := s.store.List(ctx, orgID)
	if err != nil {
		return nil, s.errOrReport(ctx, "project: list", err)
	}
	return projects, nil
}

// Update changes a project's display name and slug.
func (s *Service) Update(ctx context.Context, id uuid.UUID, name, slug string) (*Project, error) {
	p, err := s.store.ByID(ctx, id)
	if err != nil {
		return nil, s.errOrReport(ctx, "project: update", err)
	}
	if err := p.Update(name, slug); err != nil {
		return nil, err
	}
	if err := s.store.Save(ctx, p); err != nil {
		return nil, s.errOrReport(ctx, "project: update", err)
	}
	return p, nil
}

// UpdateEnvironment tags a project with env, or clears the tag with EnvironmentNone.
func (s *Service) UpdateEnvironment(ctx context.Context, id uuid.UUID, env string) (*Project, error) {
	p, err := s.store.ByID(ctx, id)
	if err != nil {
		return nil, s.errOrReport(ctx, "project: update environment", err)
	}
	if err := p.SetEnvironment(env); err != nil {
		return nil, err
	}
	if err := s.store.SetEnvironment(ctx, p.ID, p.Environment); err != nil {
		return nil, s.errOrReport(ctx, "project: update environment", err)
	}
	return p, nil
}

func (s *Service) errOrReport(ctx context.Context, message string, err error) error {
	if IsExpectedError(err) || limits.IsReachedError(err) {
		return err
	}
	return s.unexpected(ctx, message, err)
}
