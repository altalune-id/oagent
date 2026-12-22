//go:build integration

package oauthgrant

import (
	"context"
	"database/sql"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"altalune.id/oagent/internal/kernel/db"
	"altalune.id/oagent/internal/kernel/tenant"
	"altalune.id/oagent/internal/org"
	"altalune.id/oagent/internal/project"
	"altalune.id/oagent/internal/testutil/pgtest"
	"altalune.id/oagent/internal/user"
)

type pgFixture struct {
	admin    *sql.DB
	pool     db.Pool
	schema   string
	store    Store
	orgs     org.Store
	projects project.Store
	users    user.Store
}

func newPgFixture(t *testing.T) *pgFixture {
	t.Helper()
	pool, admin, schemaName := pgtest.MigratedRLS(t)
	return &pgFixture{
		admin:    admin,
		pool:     pool,
		schema:   schemaName,
		store:    NewStore(pool, schemaName, ""),
		orgs:     org.NewStore(pool, schemaName, ""),
		projects: project.NewStore(pool, schemaName, ""),
		users:    user.NewStore(pool, schemaName, ""),
	}
}

func inOrg(orgID uuid.UUID) context.Context {
	return tenant.Into(context.Background(), tenant.Context{OrgID: orgID})
}

type pgScope struct{ orgID, projectID, userID uuid.UUID }

func (f *pgFixture) seedScope(t *testing.T) pgScope {
	t.Helper()
	o, err := org.NewOrg("org-"+uuid.NewString()[:8], "Org", uuid.Nil)
	require.NoError(t, err)
	require.NoError(t, f.orgs.Save(inOrg(o.ID), o))
	p, err := project.NewProject(o.ID, "prj-"+uuid.NewString()[:8], "Project", uuid.Nil)
	require.NoError(t, err)
	require.NoError(t, f.projects.Save(inOrg(o.ID), p))
	u, err := user.New("u-"+uuid.NewString()[:8]+"@example.com", "User")
	require.NoError(t, err)
	require.NoError(t, f.users.Save(context.Background(), u))
	return pgScope{orgID: o.ID, projectID: p.ID, userID: u.ID}
}

func pgCode(err error) string {
	if pgErr, ok := errors.AsType[*pgconn.PgError](err); ok {
		return pgErr.Code
	}
	return ""
}

func (f *pgFixture) grant(sc pgScope, targetID uuid.UUID, now time.Time) *Grant {
	exp := now.Add(15 * time.Minute)
	return &Grant{
		ID: uuid.New(), OrgID: sc.orgID, ProjectID: sc.projectID,
		Target: Target{Kind: TargetMCPServer, ID: targetID},
		Issuer: "https://idp.example.com", Resource: "https://mcp.example.com/mcp", ClientID: "oagent",
		Scopes: []string{"openid", "yasaku:read"}, Permission: "mcpserver:write",
		Subject: "sub-1", Email: "a@example.com",
		RefreshSealed: []byte{1}, AccessSealed: []byte{2}, AccessExpiresAt: &exp,
		Status: StatusOK, ConnectedBy: sc.userID, CreatedAt: now, UpdatedAt: now,
	}
}

func (f *pgFixture) pending(sc pgScope, state byte, now time.Time) *Pending {
	return &Pending{
		ID: uuid.New(), OrgID: sc.orgID, ProjectID: sc.projectID, UserID: sc.userID,
		SessionHash: hash(string([]byte{state, 's'})), StateHash: hash(string([]byte{state})), VerifierSealed: []byte{9},
		Nonce: "n", Issuer: "https://idp.example.com", ClientID: "oagent", Resource: "https://mcp.example.com/mcp",
		Scopes: []string{"openid", "offline_access"}, Permission: "mcpserver:write",
		Target: PendingTarget{Kind: TargetMCPServer, Ref: "yasaku"}, ReturnPath: "/console/x",
		ExpiresAt: now.Add(PendingTTL), CreatedAt: now,
	}
}

func TestPostgres_PendingSingleUse(t *testing.T) {
	f := newPgFixture(t)
	sc := f.seedScope(t)
	ctx := inOrg(sc.orgID)
	now := time.Now().UTC().Truncate(time.Microsecond)
	p := f.pending(sc, 1, now)
	require.NoError(t, f.store.SavePending(ctx, p))

	id, orgID, ret, err := f.store.ResolvePending(context.Background(), p.StateHash)
	require.NoError(t, err)
	assert.Equal(t, p.ID, id)
	assert.Equal(t, sc.orgID, orgID)
	assert.Equal(t, "/console/x", ret)

	_, _, _, err = f.store.ResolvePending(context.Background(), hash("unknown"))
	assert.True(t, IsNotFoundError(err), "got %v", err)

	got, err := f.store.TakePending(ctx, p.ID)
	require.NoError(t, err)
	assert.Equal(t, p, got)

	_, err = f.store.TakePending(ctx, p.ID)
	assert.True(t, IsNotFoundError(err), "got %v", err)
}

func TestPostgres_SweepPendingKeepsLiveRows(t *testing.T) {
	f := newPgFixture(t)
	sc := f.seedScope(t)
	ctx := inOrg(sc.orgID)
	now := time.Now().UTC().Truncate(time.Microsecond)
	old, live := f.pending(sc, 1, now.Add(-time.Hour)), f.pending(sc, 2, now)
	require.NoError(t, f.store.SavePending(ctx, old))
	require.NoError(t, f.store.SavePending(ctx, live))

	require.NoError(t, f.store.SweepPending(ctx, now))

	_, err := f.store.TakePending(ctx, old.ID)
	assert.True(t, IsNotFoundError(err), "got %v", err)
	_, err = f.store.TakePending(ctx, live.ID)
	assert.NoError(t, err)
}

func TestPostgres_SaveOKWritesNullLastError(t *testing.T) {
	f := newPgFixture(t)
	sc := f.seedScope(t)
	ctx := inOrg(sc.orgID)
	now := time.Now().UTC().Truncate(time.Microsecond)
	g := f.grant(sc, uuid.New(), now)
	require.NoError(t, f.store.Save(ctx, g))

	var isNull bool
	require.NoError(t, f.admin.QueryRowContext(t.Context(),
		`SELECT last_error IS NULL FROM `+f.schema+`.oauth_grants WHERE id = $1`, g.ID).Scan(&isNull))
	assert.True(t, isNull)
	got, err := f.store.ByTarget(ctx, g.Target)
	require.NoError(t, err)
	assert.Equal(t, g, got)

	g.Status, g.LastError = StatusReconnectNeeded, ReasonPermissionLost
	g.RefreshSealed, g.AccessSealed, g.AccessExpiresAt = nil, nil, nil
	require.NoError(t, f.store.Save(ctx, g))
	var reason string
	require.NoError(t, f.admin.QueryRowContext(t.Context(),
		`SELECT last_error FROM `+f.schema+`.oauth_grants WHERE id = $1`, g.ID).Scan(&reason))
	assert.Equal(t, "permission_lost", reason)
	got, err = f.store.ByTarget(ctx, g.Target)
	require.NoError(t, err)
	assert.Equal(t, g, got)
}

func TestPostgres_SaveReplacesGrantOnSameTarget(t *testing.T) {
	f := newPgFixture(t)
	sc := f.seedScope(t)
	ctx := inOrg(sc.orgID)
	now := time.Now().UTC().Truncate(time.Microsecond)
	g := f.grant(sc, uuid.New(), now)
	require.NoError(t, f.store.Save(ctx, g))

	again := *g
	again.RefreshSealed = []byte{7}
	again.UpdatedAt = now.Add(time.Minute)
	require.NoError(t, f.store.Save(ctx, &again))

	got, err := f.store.ByTarget(ctx, g.Target)
	require.NoError(t, err)
	assert.Equal(t, g.ID, got.ID)
	assert.Equal(t, []byte{7}, got.RefreshSealed)
}

func TestPostgres_LockByTargetAndLockConnected(t *testing.T) {
	f := newPgFixture(t)
	sc := f.seedScope(t)
	ctx := inOrg(sc.orgID)
	now := time.Now().UTC().Truncate(time.Microsecond)
	a, b := f.grant(sc, uuid.New(), now), f.grant(sc, uuid.New(), now)
	b.ConnectedBy = uuid.New()
	ended := f.grant(sc, uuid.New(), now)
	ended.Status, ended.LastError = StatusReconnectNeeded, ReasonDisconnected
	ended.RefreshSealed, ended.AccessSealed, ended.AccessExpiresAt = nil, nil, nil
	for _, g := range []*Grant{a, b, ended} {
		require.NoError(t, f.store.Save(ctx, g))
	}

	err := db.RunInTx(ctx, f.pool, func(ctx context.Context) error {
		got, err := f.store.LockByTarget(ctx, a.Target)
		require.NoError(t, err)
		require.NotNil(t, got)
		assert.Equal(t, a.ID, got.ID)

		absent, err := f.store.LockByTarget(ctx, Target{Kind: TargetMCPServer, ID: uuid.New()})
		require.NoError(t, err)
		assert.Nil(t, absent)

		all, err := f.store.LockConnected(ctx, sc.orgID, uuid.Nil)
		require.NoError(t, err)
		assert.Len(t, all, 2)

		mine, err := f.store.LockConnected(ctx, sc.orgID, sc.userID)
		require.NoError(t, err)
		require.Len(t, mine, 1)
		assert.Equal(t, a.ID, mine[0].ID)
		return nil
	})
	require.NoError(t, err)

	_, err = f.store.LockByTarget(ctx, a.Target)
	assert.Error(t, err, "a lock outside a unit of work is refused")
}

func TestPostgres_GrantChecks(t *testing.T) {
	f := newPgFixture(t)
	sc := f.seedScope(t)
	ctx := inOrg(sc.orgID)
	now := time.Now().UTC().Truncate(time.Microsecond)
	insert := func(status string, refresh, lastError any, target uuid.UUID) error {
		_, err := f.admin.ExecContext(t.Context(), `INSERT INTO `+f.schema+`.oauth_grants
			(id, org_id, project_id, target_kind, target_id, issuer, resource, client_id, scopes, permission, subject, email,
			 refresh_sealed, access_sealed, access_expires_at, status, last_error, connected_by, created_at, updated_at)
			VALUES ($1, $2, $3, 'mcp_server', $4, 'i', 'r', 'c', 'openid', 'mcpserver:write', 's', '',
			 $5, NULL, NULL, $6, $7, $8, now(), now())`,
			uuid.New(), sc.orgID, sc.projectID, target, refresh, status, lastError, sc.userID)
		return err
	}

	err := insert("ok", nil, nil, uuid.New())
	assert.Equal(t, "23514", pgCode(err), "status ok needs a refresh token: %v", err)
	err = insert("reconnect_needed", nil, "bogus", uuid.New())
	assert.Equal(t, "23514", pgCode(err), "unknown last_error: %v", err)

	target := uuid.New()
	require.NoError(t, insert("ok", []byte{1}, nil, target))
	err = insert("ok", []byte{1}, nil, target)
	assert.Equal(t, "23505", pgCode(err), "duplicate target: %v", err)

	got, err := f.store.ByTarget(ctx, Target{Kind: TargetMCPServer, ID: target})
	require.NoError(t, err)
	require.NotNil(t, got)
	require.NoError(t, f.store.Save(ctx, f.grant(sc, uuid.New(), now)))

	_, err = f.admin.ExecContext(t.Context(), `DELETE FROM `+f.schema+`.projects WHERE id = $1`, sc.projectID)
	require.NoError(t, err)
	_, err = f.store.ByTarget(ctx, Target{Kind: TargetMCPServer, ID: target})
	assert.True(t, IsNotFoundError(err), "project delete cascades, got %v", err)
}

func TestPostgres_CrossOrgSaveRefused(t *testing.T) {
	f := newPgFixture(t)
	a, b := f.seedScope(t), f.seedScope(t)
	now := time.Now().UTC()
	err := f.store.Save(inOrg(a.orgID), f.grant(b, uuid.New(), now))
	assert.True(t, IsNotFoundError(err), "got %v", err)
}
