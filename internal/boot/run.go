package boot

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"

	"github.com/google/uuid"

	"altalune.id/oagent/config"
	"altalune.id/oagent/internal/agent"
	"altalune.id/oagent/internal/channel"
	"altalune.id/oagent/internal/kernel"
	"altalune.id/oagent/internal/kernel/db"
	"altalune.id/oagent/internal/kernel/ratelimit"
	"altalune.id/oagent/internal/kernel/runtime"
	rthttp "altalune.id/oagent/internal/kernel/runtime/http"
	"altalune.id/oagent/internal/mcpserver"
	"altalune.id/oagent/internal/modelprovider"
	"altalune.id/oagent/internal/run"
	"altalune.id/oagent/internal/run/snapshotstore"
	"altalune.id/oagent/internal/run/transcribe"
	"altalune.id/oagent/internal/webtool"
)

type runParts struct {
	store  run.Store
	svc    *run.Service
	runner *run.Runner
	kicker run.Kicker
	ready  bool
	rate   run.RateCap
	pruner run.Pruner
}

func buildRun(k kernel.Kernel, cfg config.Config, s *Services, limiter ratelimit.Limiter, log *slog.Logger) (runParts, error) {
	store := run.NewStore(k.Pool, cfg.Postgres.Schema, cfg.Postgres.TablePrefix).
		WithMaxConcurrentPerProject(cfg.Run.MaxConcurrentPerProject).
		WithMaxMessageAge(cfg.Channel.MaxMessageAge).
		WithMeter(k.Meter)
	rate := run.RateCap{Limiter: limiter, PerMinute: cfg.Run.MaxPerMinutePerProject}.WithMeter(k.Meter)
	svc := run.NewService(store, db.NewTransactor(k.Pool), k.Reporter.Unexpected).
		WithAgents(runAgents{store: s.AgentStore, agents: s.Agents}).
		WithProviders(runProviders{providers: s.ModelProviders}).
		WithMCPServers(runServers{servers: s.MCPServers}).
		WithSnapshots(snapshotstore.NewPostgres(k.Pool, cfg.Postgres.Schema, cfg.Postgres.TablePrefix)).
		WithPublisher(s.Webhooks).
		WithRateCap(rate).
		WithTurnTimeout(cfg.Run.TurnTimeout).
		WithMaxAttempts(cfg.Run.MaxAttempts).
		WithApprovals(runApprovals{svcs: s}).
		WithMeter(k.Meter).
		WithTranscriber(runTranscriber{allowPrivateHosts: knowledgePrivateHosts(cfg)}).
		WithWebTools(runWebKeys{web: s.WebTools}).
		WithLogger(orDiscard(log))
	if s.EndUsers != nil {
		svc.WithNames(endUserNames{users: s.EndUsers})
	}
	svc.WithKeyPrefix(s.KeyScheme.Prefix()).WithCancelBroadcast(k.Queue)
	if s.Memory != nil {
		svc.WithMemory(runMemory{memory: s.Memory}, runRememberers{users: s.EndUsers})
	}
	if s.Knowledge != nil {
		svc.WithKnowledge(runKnowledge{agents: s.AgentStore, knowledge: s.Knowledge}, runRetriever{s.KnowledgeRetriever}, s.Knowledge)
	}
	rt, err := buildRuntime(cfg.Runtime)
	if err != nil {
		return runParts{}, err
	}
	if rt != nil {
		svc.WithRuntime(rt)
	} else if log != nil {
		log.Warn("boot: runtime.url is empty; agent messages wait pending until a runtime is configured")
	}
	runner := run.NewRunner(svc, store, run.RunnerOptions{
		MaxConcurrent: cfg.Run.MaxConcurrentPerInstance, LeaseTTL: cfg.Run.LeaseTTL, Heartbeat: cfg.Run.Heartbeat,
		DrainTimeout: cfg.Run.DrainTimeout, TurnTimeout: cfg.Run.TurnTimeout,
	}).WithLogger(orDiscard(log)).WithWindows(store)
	if s.Channels != nil {
		svc.WithMedia(channel.Media{Service: s.Channels, Provider: s.ChannelProvider})
		s.ChannelReplier = channel.NewReplier(s.Channels, store, s.ChannelProvider, orDiscard(log)).WithPrompts(approvalPrompts{svcs: s})
		runner.WithReplies(s.ChannelReplier)
	}
	kicker := run.NewKicker(k.Queue, cfg.Queue.Enabled, runner)
	runner.WithKicker(kicker)
	return runParts{store: store, svc: svc, runner: runner, kicker: kicker, ready: rt != nil, rate: rate, pruner: store}, nil
}

func buildRuntime(c config.RuntimeConfig) (runtime.Runtime, error) {
	if c.URL == "" {
		return nil, nil
	}
	switch c.Driver {
	case config.RuntimeDriverHTTP:
		rt, err := rthttp.New(runtime.Config{Driver: string(c.Driver), URL: c.URL, Token: c.Token})
		if err != nil {
			return nil, fmt.Errorf("boot: runtime: %w", err)
		}
		return rt, nil
	default:
		return nil, fmt.Errorf("boot: runtime.driver %q has no driver", c.Driver)
	}
}

type runAgents struct {
	store  agent.Store
	agents *agent.Service
}

func (a runAgents) Version(ctx context.Context, id uuid.UUID) (*run.AgentVersion, error) {
	v, err := a.store.VersionByID(ctx, id)
	if err == nil {
		var out *run.AgentVersion
		out, err = a.pinned(ctx, v)
		if err == nil {
			return out, nil
		}
	}
	if agent.IsNotFoundError(err) {
		return nil, fmt.Errorf("%w: %w", run.ErrResourceGone, err)
	}
	return nil, err
}

func (a runAgents) Latest(ctx context.Context, agentID uuid.UUID) (*run.AgentVersion, error) {
	v, err := a.store.LatestVersion(ctx, agentID)
	if err != nil || v == nil {
		return nil, err
	}
	return a.pinned(ctx, v)
}

func (a runAgents) Draft(ctx context.Context, agentID uuid.UUID) (*run.AgentVersion, error) {
	v, err := a.agents.DraftVersion(ctx, agentID, uuid.Nil)
	if err != nil {
		if agent.IsNeedsRepublishError(err) || agent.IsInvalidGrantError(err) {
			return nil, fmt.Errorf("%w: %w", run.ErrDraftRefused, err)
		}
		return nil, err
	}
	return a.pinned(ctx, v)
}

func (a runAgents) pinned(ctx context.Context, v *agent.Version) (*run.AgentVersion, error) {
	ag, err := a.store.ByID(ctx, v.AgentID)
	if err != nil {
		return nil, err
	}
	c := v.Config
	out := &run.AgentVersion{
		ID: v.ID, AgentID: v.AgentID, AgentPublicID: ag.PublicID, Version: v.Version, Draft: v.Kind == agent.VersionDraft, Legacy: c.Legacy(),
		Instructions: c.SystemPrompt(), Model: c.Model, Temperature: c.Temperature, MaxSteps: c.EffectiveMaxSteps(),
		MaxCostCents: c.MaxCostCents, ProviderID: c.ProviderID, Knowledge: runKnowledgeTuning(c.KnowledgeTuning),
		HelperModel: c.HelperModel, MemoryStoreID: c.MemoryStoreID,
		TranscriptionModel: run.TranscriptionModel{ProviderID: c.TranscriptionModel.ProviderID, Model: c.TranscriptionModel.Model},
		Web: run.WebTools{
			Search: c.Web.Search, Fetch: c.Web.Fetch, HTTP: c.Web.HTTP,
			FetchAllowDomains: c.Web.FetchAllowDomains, HTTPHosts: c.Web.HTTPHosts, RequestHeaders: c.Web.RequestHeaders,
			TimeoutMs: c.Web.EffectiveTimeoutMs(), MaxCalls: c.Web.EffectiveMaxCallsPerTurn(),
		},
	}
	for _, g := range c.MCPServers {
		grant := run.MCPGrant{ServerID: g.ServerID}
		for _, t := range g.Tools {
			tool := run.ToolGrant{Name: t.Name, RequireApproval: t.RequireApproval, Visitors: t.Visitors,
				LabelRunning: t.LabelRunning, LabelDone: t.LabelDone, Card: t.Card}
			if len(t.FreeWhen) > 0 {
				tool.FreeWhen, _ = json.Marshal(t.FreeWhen)
			}
			grant.Tools = append(grant.Tools, tool)
		}
		out.MCPServers = append(out.MCPServers, grant)
	}
	return out, nil
}

type runProviders struct{ providers *modelprovider.Service }

func (p runProviders) ResolveModel(ctx context.Context, providerID uuid.UUID, model string) (run.ResolvedModel, error) {
	r, err := p.providers.ResolveModel(ctx, providerID, model)
	if err != nil {
		return run.ResolvedModel{}, err
	}
	provider, err := wireProvider(r.Kind)
	if err != nil {
		return run.ResolvedModel{}, err
	}
	out := run.ResolvedModel{Provider: provider, BaseURL: r.BaseURL, APIKey: r.APIKey, Vision: r.Model.Vision}
	if pr := r.Model.Prices; pr != nil {
		out.Prices = &run.Prices{
			Input: new(pr.InputMicros), Output: new(pr.OutputMicros),
			CacheRead: new(pr.CacheReadMicros), CacheWrite: new(pr.CacheWriteMicros),
		}
		if r.Model.Transcription {
			out.Prices.Transcription = new(pr.AudioMinuteMicros)
		}
	}
	return out, nil
}

type runTranscriber struct{ allowPrivateHosts bool }

// Transcribe implements run.Transcriber over an OpenAI-compatible speech-to-text endpoint, one guarded client per call.
func (r runTranscriber) Transcribe(ctx context.Context, m run.ResolvedModel, model string, audio []byte, mime string) (string, error) {
	if m.Provider != "" {
		return "", fmt.Errorf("boot: transcription needs an OpenAI-compatible provider, not %q", m.Provider)
	}
	c, err := transcribe.New(transcribe.Config{BaseURL: m.BaseURL, APIKey: m.APIKey, Model: model, AllowPrivateHosts: r.allowPrivateHosts})
	if err != nil {
		return "", err
	}
	defer c.Close()
	text, err := c.Transcribe(ctx, audio, mime)
	if e, ok := transcribe.AsError(err); ok && e.Reason == transcribe.RateLimited {
		return "", fmt.Errorf("%w: %w", run.ErrTranscribeRateLimited, err)
	}
	return text, err
}

func wireProvider(k modelprovider.Kind) (string, error) {
	switch k {
	case modelprovider.KindOpenAICompatible:
		return "", nil
	case modelprovider.KindAnthropic:
		return runtime.ProviderAnthropic, nil
	default:
		return "", fmt.Errorf("boot: unknown model provider kind %q", k)
	}
}

type runServers struct{ servers *mcpserver.Service }

func (s runServers) Name(ctx context.Context, id uuid.UUID) (string, error) {
	srv, err := s.servers.Get(ctx, id)
	if mcpserver.IsNotFoundError(err) {
		return "", fmt.Errorf("%w: %w", run.ErrResourceGone, err)
	}
	if err != nil {
		return "", err
	}
	return srv.Name, nil
}

func (s runServers) Open(ctx context.Context, id uuid.UUID) (run.OpenedServer, error) {
	srv, value, err := s.servers.Open(ctx, id)
	if mcpserver.IsNotFoundError(err) {
		return run.OpenedServer{}, fmt.Errorf("%w: %w", run.ErrResourceGone, err)
	}
	if err != nil {
		return run.OpenedServer{}, err
	}
	return run.OpenedServer{
		Name: srv.Name, URL: srv.URL, AuthKind: string(srv.AuthKind.Wire()), AuthHeader: srv.AuthHeader, AuthValue: value,
		TimeoutMS: srv.TimeoutMS,
	}, nil
}

type runWebKeys struct{ web *webtool.Service }

func (k runWebKeys) SearchProvider(ctx context.Context, projectID uuid.UUID) (run.WebSearchProvider, error) {
	p, err := k.web.OpenSearchKey(ctx, projectID)
	switch {
	case webtool.IsNotFoundError(err):
		return run.WebSearchProvider{}, run.ErrNoSearchProvider
	case webtool.IsSecretsUnavailableError(err), webtool.IsSearchKeyUnsealableError(err):
		return run.WebSearchProvider{}, fmt.Errorf("%w: %w", run.ErrSearchKeyUnsealable, err)
	case err != nil:
		return run.WebSearchProvider{}, err
	}
	return run.WebSearchProvider{Kind: string(p.Kind), APIKey: p.APIKey, PricePerCallMicros: p.PricePerCallMicros}, nil
}

func (k runWebKeys) Secrets(ctx context.Context, projectID uuid.UUID, hosts []string) ([]run.WebSecret, int, error) {
	opened, unsealable, err := k.web.OpenSecrets(ctx, projectID, hosts)
	out := make([]run.WebSecret, 0, len(opened))
	for _, o := range opened {
		out = append(out, run.WebSecret{Host: o.Host, Header: o.Header, Value: o.Value})
	}
	return out, unsealable, err
}
