package widget

import (
	"context"
	"log/slog"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"go.opentelemetry.io/otel/metric"

	"altalune.id/oagent/apperror"
	"altalune.id/oagent/internal/kernel/audit"
	"altalune.id/oagent/internal/kernel/db"
	"altalune.id/oagent/internal/kernel/tenant"
)

// Usage is a widget's daily cap and what is used of it.
type Usage struct {
	Day      time.Time
	Runs     int32
	Cap      *int32
	ResetsAt time.Time
}

// ServerInfo is how this server serves widgets, for the snippets and switches a member is offered.
type ServerInfo struct {
	// BaseURL has any base path and no trailing slash.
	BaseURL string
	// ScriptURL is the loader's address when a separate host serves it.
	ScriptURL             string
	PageEmbed, DirectLink bool
}

// Service is the widget application service: the driving port surfaces call.
type Service struct {
	store        Store
	uow          db.Transactor
	unexpected   apperror.UnexpectedFunc
	agents       Agents
	auditor      Auditor
	codec        codec
	usableSecret bool
	server       ServerInfo
	log          *slog.Logger

	minted, mintRefused, tokenRefused metric.Int64Counter
}

// WithLogger records each refused session mint on log; without it none is logged.
func (s *Service) WithLogger(log *slog.Logger) *Service { s.log = log; return s }

// NewService builds a Service over store; it refuses to switch any widget on until WithSigningSecret says it may.
func NewService(store Store, uow db.Transactor, unexpected apperror.UnexpectedFunc) *Service {
	return &Service{store: store, uow: uow, unexpected: unexpected, codec: newCodec("")}
}

// WithAgents lets anonymous widgets check their agent's published cost limit.
func (s *Service) WithAgents(a Agents) *Service {
	s.agents = a
	return s
}

// WithAuditor records every write in its unit of work.
func (s *Service) WithAuditor(a Auditor) *Service {
	s.auditor = a
	return s
}

// WithSigningSecret signs visitor sessions with keys derived from secret; "" means the server has none of its own.
func (s *Service) WithSigningSecret(secret string) *Service {
	s.codec, s.usableSecret = newCodec(secret), secret != ""
	return s
}

// WithServer tells members how this server serves widgets.
func (s *Service) WithServer(info ServerInfo) *Service {
	s.server = info
	return s
}

// Server is how this server serves widgets, and whether it can switch one on.
func (s *Service) Server() (ServerInfo, bool) { return s.server, s.usableSecret }

// Create stores the widget of an agent the caller reaches.
func (s *Service) Create(ctx context.Context, agent AgentRef, in Settings) (*Widget, error) {
	ctx = tenant.WithOrg(ctx, agent.OrgID)
	if in.AllowAnonymous && in.DailyRunCap == nil {
		recommended := int32(RecommendedDailyRunCap)
		in.DailyRunCap = &recommended
	}
	w, err := New(agent, in, time.Now())
	if err != nil {
		return nil, err
	}
	err = s.uow.RunInTx(ctx, func(ctx context.Context) error {
		if err := s.allowed(ctx, Settings{}, w); err != nil {
			return err
		}
		if err := s.store.Insert(ctx, w); err != nil {
			return err
		}
		return s.record(ctx, "widget.created", w)
	})
	if err != nil {
		return nil, s.errOrReport(ctx, "widget: create", err)
	}
	return w, nil
}

// Update replaces a widget's settings.
func (s *Service) Update(ctx context.Context, id uuid.UUID, in Settings) (*Widget, error) {
	return s.update(ctx, id, in, nil)
}

// UpdateSeen is Update for a caller that read the widget at seen; a write since then is a *StaleError.
func (s *Service) UpdateSeen(ctx context.Context, id uuid.UUID, in Settings, seen time.Time) (*Widget, error) {
	return s.update(ctx, id, in, &seen)
}

func (s *Service) update(ctx context.Context, id uuid.UUID, in Settings, seen *time.Time) (*Widget, error) {
	var w *Widget
	err := s.uow.RunInTx(ctx, func(ctx context.Context) error {
		var err error
		if w, err = s.store.LockForUpdate(ctx, id); err != nil {
			return err
		}
		if seen != nil && !seen.Equal(w.UpdatedAt) {
			return &StaleError{}
		}
		before := w.Settings
		if err := w.Update(in, time.Now()); err != nil {
			return err
		}
		if err := s.allowed(ctx, before, w); err != nil {
			return err
		}
		if err := s.store.Update(ctx, w); err != nil {
			return err
		}
		return s.record(ctx, "widget.updated", w)
	})
	if err != nil {
		return nil, s.errOrReport(ctx, "widget: update", err)
	}
	return w, nil
}

// SECURITY: a widget opens to the public only with its own signing secret, and to anonymous visitors only with a cost limit per run.
func (s *Service) allowed(ctx context.Context, before Settings, w *Widget) error {
	if w.Enabled && !before.Enabled && !s.usableSecret {
		return &SigningSecretUnsetError{}
	}
	if !w.AllowAnonymous || (!w.Enabled && before.AllowAnonymous) {
		return nil
	}
	if s.agents == nil {
		return &CostLimitRequiredError{Reason: CostNotPublished}
	}
	published, cents, err := s.agents.CostLimit(ctx, w.AgentID)
	switch {
	case err != nil:
		return err
	case !published:
		return &CostLimitRequiredError{Reason: CostNotPublished}
	case cents <= 0:
		return &CostLimitRequiredError{Reason: CostNoLimit}
	}
	return nil
}

// Delete removes a widget with its counters and revocations.
func (s *Service) Delete(ctx context.Context, id uuid.UUID) error {
	err := s.uow.RunInTx(ctx, func(ctx context.Context) error {
		w, err := s.store.LockForUpdate(ctx, id)
		if err != nil {
			return err
		}
		if err := s.store.Delete(ctx, id); err != nil {
			return err
		}
		return s.record(ctx, "widget.deleted", w)
	})
	if err != nil {
		return s.errOrReport(ctx, "widget: delete", err)
	}
	return nil
}

// EndSessions raises the token epoch, so every session token issued before stops working.
func (s *Service) EndSessions(ctx context.Context, id uuid.UUID) (*Widget, error) {
	var w *Widget
	err := s.uow.RunInTx(ctx, func(ctx context.Context) error {
		var err error
		if w, err = s.store.BumpEpoch(ctx, id, time.Now().UTC()); err != nil {
			return err
		}
		return s.record(ctx, "widget.sessions_ended", w)
	})
	if err != nil {
		return nil, s.errOrReport(ctx, "widget: end sessions", err)
	}
	return w, nil
}

// Get loads a widget by id.
func (s *Service) Get(ctx context.Context, id uuid.UUID) (*Widget, error) {
	w, err := s.store.ByID(ctx, id)
	if err != nil {
		return nil, s.errOrReport(ctx, "widget: get", err)
	}
	return w, nil
}

// ByAgent loads an agent's widget.
func (s *Service) ByAgent(ctx context.Context, agentID uuid.UUID) (*Widget, error) {
	w, err := s.store.ByAgent(ctx, agentID)
	if err != nil {
		return nil, s.errOrReport(ctx, "widget: get by agent", err)
	}
	return w, nil
}

// Resolve names publicID's widget and its tenant, in any org; the caller checks reach before it reads the widget.
func (s *Service) Resolve(ctx context.Context, publicID string) (Ref, error) {
	r, err := s.store.Resolve(ctx, publicID)
	if err != nil {
		return Ref{}, s.errOrReport(ctx, "widget: resolve", err)
	}
	return r, nil
}

// Usage returns what is used of a widget's daily cap today.
func (s *Service) Usage(ctx context.Context, id uuid.UUID) (Usage, error) {
	w, err := s.store.ByID(ctx, id)
	if err != nil {
		return Usage{}, s.errOrReport(ctx, "widget: usage", err)
	}
	day, runs, err := s.store.Usage(ctx, id)
	if err != nil {
		return Usage{}, s.errOrReport(ctx, "widget: usage", err)
	}
	return Usage{Day: day, Runs: runs, Cap: w.DailyRunCap, ResetsAt: day.AddDate(0, 0, 1)}, nil
}

func (s *Service) record(ctx context.Context, action string, w *Widget) error {
	if s.auditor == nil {
		return nil
	}
	dailyCap := ""
	if w.DailyRunCap != nil {
		dailyCap = strconv.Itoa(int(*w.DailyRunCap))
	}
	return s.auditor.Record(ctx, audit.Event{
		OrgID: w.OrgID, ProjectID: w.ProjectID, Action: action, TargetKind: "widget", TargetID: w.PublicID,
		Detail: map[string]string{
			"name": w.Name, "enabled": strconv.FormatBool(w.Enabled), "allow_anonymous": strconv.FormatBool(w.AllowAnonymous),
			"allow_signed": strconv.FormatBool(w.AllowSigned), "direct_link": strconv.FormatBool(w.DirectLink),
			"allowed_origins": strings.Join(w.AllowedOrigins, " "), "daily_run_cap": dailyCap,
		},
	})
}

func (s *Service) errOrReport(ctx context.Context, message string, err error) error {
	if IsExpectedError(err) {
		return err
	}
	return s.unexpected(ctx, message, err)
}
