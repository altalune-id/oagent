package agent

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"slices"

	"github.com/go-jet/jet/v2/postgres"
	"github.com/go-jet/jet/v2/qrm"
	"github.com/google/uuid"

	"altalune.id/oagent/internal/kernel/db"
	"altalune.id/oagent/internal/kernel/tenant"
)

// ByID loads an agent by id.
func (s *postgresStore) ByID(ctx context.Context, id uuid.UUID) (*Agent, error) {
	stmt := postgres.SELECT(s.agents.AllColumns).
		FROM(s.agents).
		WHERE(s.agents.ID.EQ(postgres.UUID(id))).
		LIMIT(1)
	var row agentRow
	if err := db.Read(ctx, s.pool, func(q qrm.DB) error { return stmt.QueryContext(ctx, q, &row) }); err != nil {
		if db.IsNoRows(err) {
			return nil, &NotFoundError{ID: id.String()}
		}
		return nil, fmt.Errorf("agent.postgres: ByID: %w", err)
	}
	return row.toAgent()
}

// Versions returns up to limit of the agent's versions, newest first.
func (s *postgresStore) Versions(ctx context.Context, agentID uuid.UUID, limit int) ([]*Version, error) {
	return s.selectVersions(ctx, "Versions", agentID, int64(max(limit, 1)))
}

// LatestVersion returns the agent's newest published version, or nil before the first publish.
func (s *postgresStore) LatestVersion(ctx context.Context, agentID uuid.UUID) (*Version, error) {
	vs, err := s.selectVersions(ctx, "LatestVersion", agentID, 1)
	if err != nil || len(vs) == 0 {
		return nil, err
	}
	return vs[0], nil
}

// VersionByID loads one version of the org on ctx by id.
func (s *postgresStore) VersionByID(ctx context.Context, id uuid.UUID) (*Version, error) {
	tc, err := tenant.From(ctx)
	if err != nil {
		return nil, err
	}
	v := s.versions
	stmt := postgres.SELECT(v.AllColumns).FROM(v).
		WHERE(v.ID.EQ(postgres.UUID(id)).AND(v.OrgID.EQ(postgres.UUID(tc.OrgID)))).
		LIMIT(1)
	var row versionRow
	if err := db.Read(ctx, s.pool, func(q qrm.DB) error { return stmt.QueryContext(ctx, q, &row) }); err != nil {
		if db.IsNoRows(err) {
			return nil, &NotFoundError{ID: id.String()}
		}
		return nil, fmt.Errorf("agent.postgres: VersionByID: %w", err)
	}
	return row.toVersion()
}

func (s *postgresStore) selectVersions(ctx context.Context, op string, agentID uuid.UUID, limit int64) ([]*Version, error) {
	stmt := postgres.SELECT(s.versions.AllColumns).
		FROM(s.versions).
		WHERE(s.versions.AgentID.EQ(postgres.UUID(agentID)).AND(s.versions.Kind.EQ(postgres.String(string(VersionPublished))))).
		ORDER_BY(s.versions.Version.DESC())
	if limit > 0 {
		stmt = stmt.LIMIT(limit)
	}
	var rows []versionRow
	if err := db.Read(ctx, s.pool, func(q qrm.DB) error { return stmt.QueryContext(ctx, q, &rows) }); err != nil {
		return nil, fmt.Errorf("agent.postgres: %s: %w", op, err)
	}
	out := make([]*Version, 0, len(rows))
	for i := range rows {
		v, err := rows[i].toVersion()
		if err != nil {
			return nil, err
		}
		out = append(out, v)
	}
	return out, nil
}

// List returns a project's agents ordered by creation time.
func (s *postgresStore) List(ctx context.Context, projectID uuid.UUID) ([]*Agent, error) {
	stmt := postgres.SELECT(s.agents.AllColumns).
		FROM(s.agents).
		WHERE(s.agents.ProjectID.EQ(postgres.UUID(projectID))).
		ORDER_BY(s.agents.CreatedAt.ASC())
	var rows []agentRow
	if err := db.Read(ctx, s.pool, func(q qrm.DB) error { return stmt.QueryContext(ctx, q, &rows) }); err != nil {
		return nil, fmt.Errorf("agent.postgres: List: %w", err)
	}
	out := make([]*Agent, 0, len(rows))
	for i := range rows {
		a, err := rows[i].toAgent()
		if err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	return out, nil
}

// ListPublished implements Reader.
func (s *postgresStore) ListPublished(ctx context.Context) ([]*Agent, error) {
	tc, err := tenant.From(ctx)
	if err != nil {
		return nil, err
	}
	stmt := postgres.SELECT(s.agents.AllColumns).
		FROM(s.agents).
		WHERE(s.agents.OrgID.EQ(postgres.UUID(tc.OrgID)).AND(s.agents.PublishedVersion.GT(postgres.Int(0)))).
		ORDER_BY(s.agents.CreatedAt.ASC(), s.agents.ID.ASC())
	var rows []agentRow
	if err := db.Read(ctx, s.pool, func(q qrm.DB) error { return stmt.QueryContext(ctx, q, &rows) }); err != nil {
		return nil, fmt.Errorf("agent.postgres: ListPublished: %w", err)
	}
	out := make([]*Agent, 0, len(rows))
	for i := range rows {
		a, err := rows[i].toAgent()
		if err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	return out, nil
}

// Resolve names publicID's agent and its org through a definer, so a caller with no active org can check reach and then scope.
func (s *postgresStore) Resolve(ctx context.Context, publicID string) (Ref, error) {
	var row struct {
		ID        uuid.UUID `alias:"agents.id"`
		OrgID     uuid.UUID `alias:"agents.org_id"`
		ProjectID uuid.UUID `alias:"agents.project_id"`
	}
	stmt := postgres.RawStatement(s.resolve, postgres.RawArgs{"#publicID": publicID})
	if err := db.Read(ctx, s.pool, func(q qrm.DB) error { return stmt.QueryContext(ctx, q, &row) }); err != nil {
		if db.IsNoRows(err) {
			return Ref{}, &NotFoundError{}
		}
		return Ref{}, fmt.Errorf("agent.postgres: Resolve: %w", err)
	}
	return Ref(row), nil
}

// ProviderUse reports how the latest published versions in the org on ctx use a model provider; drafts never count.
func (s *postgresStore) ProviderUse(ctx context.Context, providerID uuid.UUID) (ProviderUsage, error) {
	chat, err := s.latestConfigs(ctx, "ProviderUse", s.providerUse, providerID)
	if err != nil {
		return ProviderUsage{}, err
	}
	stt, err := s.latestConfigs(ctx, "ProviderUse", s.sttUse, providerID)
	if err != nil {
		return ProviderUsage{}, err
	}
	out := ProviderUsage{InUse: len(chat) > 0 || len(stt) > 0, Models: map[string]bool{}}
	for _, c := range chat {
		if c.ProviderID != providerID {
			continue
		}
		for _, m := range c.Models() {
			out.Models[m] = out.Models[m] || c.MaxCostCents > 0
		}
	}
	for _, c := range stt {
		if m := c.TranscriptionModel.Model; !slices.Contains(out.TranscriptionModels, m) {
			out.TranscriptionModels = append(out.TranscriptionModels, m)
		}
	}
	return out, nil
}

// MCPServerInUse reports whether a latest published version in the org on ctx grants tools of a server.
func (s *postgresStore) MCPServerInUse(ctx context.Context, serverID uuid.UUID) (bool, error) {
	cfgs, err := s.latestConfigs(ctx, "MCPServerInUse", s.serverUse, serverID)
	return len(cfgs) > 0, err
}

// KnowledgeSourceInUse reports whether a latest published version in the org on ctx searches a knowledge source.
func (s *postgresStore) KnowledgeSourceInUse(ctx context.Context, sourceID uuid.UUID) (bool, error) {
	cfgs, err := s.latestConfigs(ctx, "KnowledgeSourceInUse", s.sourceUse, sourceID)
	return len(cfgs) > 0, err
}

// AgentPublicIDs names agents of the org on ctx by public id in one read; an agent that is gone is left out.
func (s *postgresStore) AgentPublicIDs(ctx context.Context, ids []uuid.UUID) (map[uuid.UUID]string, error) {
	out := make(map[uuid.UUID]string, len(ids))
	if len(ids) == 0 {
		return out, nil
	}
	tc, err := tenant.From(ctx)
	if err != nil {
		return nil, err
	}
	a := s.agents
	in := make([]postgres.Expression, len(ids))
	for i, id := range ids {
		in[i] = postgres.UUID(id)
	}
	stmt := postgres.SELECT(a.ID, a.PublicID).FROM(a).WHERE(a.OrgID.EQ(postgres.UUID(tc.OrgID)).AND(a.ID.IN(in...)))
	var rows []struct {
		ID       uuid.UUID `alias:"agents.id"`
		PublicID string    `alias:"agents.public_id"`
	}
	if err := db.Read(ctx, s.pool, func(q qrm.DB) error { return stmt.QueryContext(ctx, q, &rows) }); err != nil && !db.IsNoRows(err) {
		return nil, fmt.Errorf("agent.postgres: AgentPublicIDs: %w", err)
	}
	for _, row := range rows {
		out[row.ID] = row.PublicID
	}
	return out, nil
}

// MemoryStoreInUse reports whether a latest published version in the org on ctx remembers people in a memory store.
func (s *postgresStore) MemoryStoreInUse(ctx context.Context, storeID uuid.UUID) (bool, error) {
	cfgs, err := s.latestConfigs(ctx, "MemoryStoreInUse", s.storeUse, storeID)
	return len(cfgs) > 0, err
}

// KnowledgeUse names, per knowledge source of a project, the agents whose latest published version searches it.
func (s *postgresStore) KnowledgeUse(ctx context.Context, projectID uuid.UUID) (map[uuid.UUID][]Named, error) {
	return s.usedBy(ctx, "KnowledgeUse", s.projectUse, projectID, func(c Config) []uuid.UUID { return c.KnowledgeSourceIDs })
}

// MemoryUse names, per memory store of a project, the agents whose latest published version remembers people in it.
func (s *postgresStore) MemoryUse(ctx context.Context, projectID uuid.UUID) (map[uuid.UUID][]Named, error) {
	return s.usedBy(ctx, "MemoryUse", s.memoryUse, projectID, func(c Config) []uuid.UUID {
		if c.MemoryStoreID == uuid.Nil {
			return nil
		}
		return []uuid.UUID{c.MemoryStoreID}
	})
}

// WebSearchUse names the agents of a project whose latest published version has web search on, by name.
func (s *postgresStore) WebSearchUse(ctx context.Context, projectID uuid.UUID) ([]Named, error) {
	use, err := s.usedBy(ctx, "WebSearchUse", s.webUse, projectID, func(c Config) []uuid.UUID {
		if !c.Web.Search {
			return nil
		}
		return []uuid.UUID{uuid.Nil}
	})
	if err != nil {
		return nil, err
	}
	out := use[uuid.Nil]
	slices.SortFunc(out, func(a, b Named) int {
		return cmp.Or(cmp.Compare(a.Name, b.Name), cmp.Compare(a.ID.String(), b.ID.String()))
	})
	return out, nil
}

func (s *postgresStore) usedBy(
	ctx context.Context, op, query string, projectID uuid.UUID, refs func(Config) []uuid.UUID,
) (map[uuid.UUID][]Named, error) {
	tc, err := tenant.From(ctx)
	if err != nil {
		return nil, err
	}
	stmt := postgres.RawStatement(query, postgres.RawArgs{"#org": tc.OrgID, "#project": projectID})
	var rows []struct {
		ID       uuid.UUID `alias:"agents.id"`
		PublicID string    `alias:"agents.public_id"`
		Name     string    `alias:"agents.name"`
		Config   string    `alias:"agent_versions.config"`
	}
	if err := db.Read(ctx, s.pool, func(q qrm.DB) error { return stmt.QueryContext(ctx, q, &rows) }); err != nil && !db.IsNoRows(err) {
		return nil, fmt.Errorf("agent.postgres: %s: %w", op, err)
	}
	out := map[uuid.UUID][]Named{}
	for _, r := range rows {
		var c Config
		if err := json.Unmarshal([]byte(r.Config), &c); err != nil {
			return nil, fmt.Errorf("agent.postgres: %s: %w", op, err)
		}
		for _, id := range refs(c) {
			out[id] = append(out[id], Named{ID: r.ID, PublicID: r.PublicID, Name: r.Name})
		}
	}
	return out, nil
}

func (s *postgresStore) latestConfigs(ctx context.Context, op, query string, id uuid.UUID) ([]Config, error) {
	tc, err := tenant.From(ctx)
	if err != nil {
		return nil, err
	}
	stmt := postgres.RawStatement(query, postgres.RawArgs{"#id": id.String(), "#org": tc.OrgID})
	var rows []struct {
		Config string `alias:"agent_versions.config"`
	}
	if err := db.Read(ctx, s.pool, func(q qrm.DB) error { return stmt.QueryContext(ctx, q, &rows) }); err != nil && !db.IsNoRows(err) {
		return nil, fmt.Errorf("agent.postgres: %s: %w", op, err)
	}
	out := make([]Config, 0, len(rows))
	for _, r := range rows {
		var c Config
		if err := json.Unmarshal([]byte(r.Config), &c); err != nil {
			return nil, fmt.Errorf("agent.postgres: %s: %w", op, err)
		}
		out = append(out, c)
	}
	return out, nil
}

// CountInProject counts projectID's agents.
func (s *postgresStore) CountInProject(ctx context.Context, projectID uuid.UUID) (int64, error) {
	stmt := postgres.SELECT(postgres.COUNT(postgres.STAR).AS("count")).FROM(s.agents).WHERE(s.agents.ProjectID.EQ(postgres.UUID(projectID)))
	var res struct {
		Count int64 `alias:"count"`
	}
	if err := db.Read(ctx, s.pool, func(q qrm.DB) error { return stmt.QueryContext(ctx, q, &res) }); err != nil {
		return 0, fmt.Errorf("agent.postgres: CountInProject: %w", err)
	}
	return res.Count, nil
}
