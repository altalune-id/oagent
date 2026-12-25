package dataplane

import (
	"context"
	"log/slog"
	"net/http"
	"time"

	"github.com/google/uuid"

	"altalune.id/oagent/apperror"
	"altalune.id/oagent/internal/kernel/authn"
	"altalune.id/oagent/internal/kernel/session"
	"altalune.id/oagent/internal/kernel/toolcard"
	"altalune.id/oagent/internal/run"
	"altalune.id/oagent/internal/widget"
)

// Keys authenticates an API key credential into the principal it acts as.
type Keys interface {
	Authenticate(ctx context.Context, c authn.Credential) (session.Principal, error)
}

// AgentRef names an agent and the tenant it belongs to; Draft is true while no version is published.
type AgentRef struct {
	ID, OrgID, ProjectID uuid.UUID
	Draft                bool
}

// ListedAgent is a published agent as a model listing names it.
type ListedAgent struct {
	PublicID      string
	ID, ProjectID uuid.UUID
	CreatedAt     time.Time
}

// Agents resolves an agent public id, in any org; found is false for an unknown agent, and the caller checks reach.
type Agents interface {
	Resolve(ctx context.Context, publicID string) (ref AgentRef, found bool, err error)
	// Published reports whether the agent of the org on ctx has a published version.
	Published(ctx context.Context, agentID uuid.UUID) (bool, error)
	// Listed returns every published agent of the org on ctx; the caller checks reach.
	Listed(ctx context.Context) ([]ListedAgent, error)
}

// RunDetails reads what a run's views need beyond its row; *run.Service is one.
type RunDetails interface {
	Interrupts(ctx context.Context, runID uuid.UUID) ([]run.Interrupt, error)
	ToolLabels(ctx context.Context, versionID uuid.UUID) (map[string]run.ToolLabel, error)
	ToolCards(ctx context.Context, versionID uuid.UUID, visitorsOnly bool) (map[string]toolcard.Template, error)
}

// Widgets is the widget domain the browser routes call; *widget.Service is one.
type Widgets interface {
	Config(ctx context.Context, key string) (widget.PublicConfig, error)
	StartSession(ctx context.Context, key string, req widget.SessionRequest) (widget.Grant, error)
	Verify(ctx context.Context, key, token string) (widget.Claims, error)
	Admit(ctx context.Context, c widget.Claims) (widget.Admission, error)
	Resolve(ctx context.Context, key string) (widget.Ref, error)
	RefuseMint(ctx context.Context, key string, reason widget.RefusalReason) error
	IssueSigned(ctx context.Context, ref widget.Ref, user string) (widget.Grant, error)
	Departing(ctx context.Context, key, token, secret string) (*widget.Departing, error)
	Revoke(ctx context.Context, d widget.Departing) error
}

// Names turns a personal key's owner into the public id its actor identity is built from.
type Names interface {
	UserPublicID(ctx context.Context, userID uuid.UUID) (string, error)
}

// EndUsers resolves an actor of a project to its end user; Find never creates one.
type EndUsers interface {
	Upsert(ctx context.Context, projectID uuid.UUID, a Actor) (uuid.UUID, error)
	Find(ctx context.Context, projectID uuid.UUID, a Actor) (uuid.UUID, bool, error)
}

// Canceller stops a run, settling it at once when no turn holds its thread.
type Canceller interface {
	Cancel(ctx context.Context, runID uuid.UUID) error
}

// Drafts pins an agent's draft for a console Try it run, refused with the errors a publish gives.
type Drafts interface {
	Pin(ctx context.Context, agentID, by uuid.UUID) error
}

// Runner holds a turn slot for a POST and runs the lease the POST claimed on it.
type Runner interface {
	Reserve() (run.Slot, bool)
	RunHeld(slot run.Slot, k run.Kick, token string, sink *run.Sink) error
}

// Deps is what the data plane needs; RuntimeReady reports whether a runtime is configured.
type Deps struct {
	// Approvals reads a thread's pending approval and decides it for a resume[]; nil turns resume and the 409 off.
	Approvals Approvals
	Keys      Keys
	KeyPrefix string
	Agents    Agents
	Names     Names
	EndUsers  EndUsers
	Store     run.Store
	Runner    Runner
	Canceller Canceller
	Drafts    Drafts
	Limits    Limits
	Details   RunDetails
	// Widgets turns on the browser routes; WidgetLimits carries their limiter and client IP settings, and no rules.
	Widgets      Widgets
	WidgetLimits Limits
	Rate         run.RateCap
	RuntimeReady func() bool
	LeaseTTL     time.Duration
	Unexpected   apperror.UnexpectedFunc
	Log          *slog.Logger
}

// PendingApproval is a thread's pending approval: Open lists the tool call ids a resume[] must answer.
type PendingApproval struct {
	ID       uuid.UUID
	PublicID string
	Open     []string
}

// Approvals reads a thread's pending approval (nil when none waits) and decides it: for a set visitor, else the caller on ctx.
type Approvals interface {
	PendingForThread(ctx context.Context, threadID uuid.UUID) (*PendingApproval, error)
	Decide(ctx context.Context, id uuid.UUID, approved bool, text string, visitor uuid.UUID) error
}

// Handler serves the /api/v1/ integrator API.
type Handler struct {
	d Deps
}

// New builds the data plane over d.
func New(d Deps) *Handler {
	if d.Log == nil {
		d.Log = slog.Default()
	}
	if d.LeaseTTL <= 0 {
		d.LeaseTTL = time.Minute
	}
	if d.RuntimeReady == nil {
		d.RuntimeReady = func() bool { return true }
	}
	return &Handler{d: d}
}

// Register mounts the data plane routes under basePath on mux. SECURITY: CORS only under the widget prefix.
func (h *Handler) Register(mux *http.ServeMux, basePath string) {
	keys := keyDoor{h}
	mux.HandleFunc("POST "+basePath+"/api/v1/agents/{agent}/runs", h.postRuns(keys))
	mux.HandleFunc("GET "+basePath+"/api/v1/agents/{agent}/runs/{run}", h.getRun(keys))
	mux.HandleFunc("POST "+basePath+"/api/v1/agents/{agent}/runs/{run}/cancel", h.cancelRun(keys))
	mux.HandleFunc("GET "+basePath+"/api/v1/agents/{agent}/threads/{thread}/messages", h.getMessages(keys))
	mux.HandleFunc("GET "+basePath+"/api/v1/openai/models", h.listModels(keys))
	mux.HandleFunc("POST "+basePath+"/api/v1/openai/chat/completions", h.postCompletion(keys))
	if h.d.Widgets != nil {
		h.registerWidgets(mux, basePath)
	}
}
