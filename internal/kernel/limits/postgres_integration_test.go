//go:build integration

package limits_test

import (
	"context"
	"database/sql"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"altalune.id/oagent/internal/kernel/db"
	"altalune.id/oagent/internal/kernel/limits"
	"altalune.id/oagent/internal/kernel/tenant"
	"altalune.id/oagent/internal/testutil/pgtest"
)

type fixture struct {
	pool    db.Pool
	admin   *sql.DB
	schema  string
	user    uuid.UUID
	org     uuid.UUID
	project uuid.UUID
}

func newFixture(t *testing.T, plan string) fixture {
	t.Helper()
	pool, admin, schema := pgtest.MigratedRLS(t)
	f := fixture{pool: pool, admin: admin, schema: schema, user: uuid.New(), org: uuid.New(), project: uuid.New()}
	now := time.Now().UTC()
	s := schema + "."
	for _, q := range []struct {
		sql  string
		args []any
	}{
		{`INSERT INTO ` + s + `users (id, public_id, email, created_at, updated_at) VALUES ($1, 'u1', 'a@example.com', $2, $2)`, []any{f.user, now}},
		{`INSERT INTO ` + s + `orgs (id, public_id, slug, name, created_at, updated_at, plan) VALUES ($1, 'o1', 'acme', 'Acme', $2, $2, $3)`, []any{f.org, now, plan}},
		{`INSERT INTO ` + s + `projects (id, public_id, org_id, slug, name, created_at, updated_at) VALUES ($1, 'p1', $2, 'web', 'Web', $3, $3)`, []any{f.project, f.org, now}},
	} {
		_, err := admin.ExecContext(t.Context(), q.sql, q.args...)
		require.NoError(t, err)
	}
	return f
}

func (f fixture) subjects() (user, org, project limits.Subject) {
	return limits.Subject{Kind: limits.SubjectUser, ID: f.user},
		limits.Subject{Kind: limits.SubjectOrg, ID: f.org},
		limits.Subject{Kind: limits.SubjectProject, ID: f.project}
}

func TestPostgres_LockOrderAndNullIsUnlimited(t *testing.T) {
	f := newFixture(t, limits.DefaultPlan)
	svc := limits.NewService(limits.NewStore(f.pool, f.schema, ""), limits.Config{Cloud: true})
	user, org, project := f.subjects()
	ctx := tenant.WithOrg(t.Context(), f.org)

	held := make(chan struct{})
	release := make(chan struct{})
	done := make(chan error, 1)
	go func() {
		done <- db.RunInTx(ctx, f.pool, func(ctx context.Context) error {
			if err := svc.Lock(ctx, project, org, user); err != nil {
				close(held)
				return err
			}
			close(held)
			<-release
			return nil
		})
	}()
	<-held
	for _, sub := range []limits.Subject{user, org, project} {
		err := db.RunInTx(ctx, f.pool, func(ctx context.Context) error {
			tx, _ := db.CurrentTx(ctx)
			if _, err := tx.ExecContext(ctx, "SET LOCAL lock_timeout = '200ms'"); err != nil {
				return err
			}
			return svc.Lock(ctx, sub)
		})
		require.ErrorContains(t, err, "55P03", "%s row is held by the first transaction", sub.Kind)
	}
	close(release)
	require.NoError(t, <-done)

	err := db.RunInTx(ctx, f.pool, func(ctx context.Context) error {
		return svc.Lock(ctx, limits.Subject{Kind: limits.SubjectProject, ID: uuid.New()})
	})
	require.Error(t, err, "a missing row refuses the lock")
	assert.False(t, limits.IsReachedError(err))

	require.NoError(t, svc.SetPlan(t.Context(), limits.DefaultPlan, limits.OrgProjects, limits.Unlimited, f.user))
	v, err := svc.Effective(ctx, limits.OrgProjects, org)
	require.NoError(t, err)
	assert.Equal(t, limits.Unlimited, v, "a NULL plan value is unlimited")
	require.NoError(t, svc.Check(ctx, limits.OrgProjects, org, 1_000_000))

	require.NoError(t, svc.SetOverride(t.Context(), org, limits.OrgProjects, 2, uuid.Nil))
	require.NoError(t, svc.SetOverride(t.Context(), org, limits.OrgProjects, 3, f.user))
	v, err = svc.Effective(ctx, limits.OrgProjects, org)
	require.NoError(t, err)
	assert.Equal(t, int64(3), v, "the override wins and a second set replaces it")

	overrides, err := svc.ListOverrides(t.Context())
	require.NoError(t, err)
	assert.Equal(t, []limits.Override{{Subject: org, Key: limits.OrgProjects, Value: 3}}, overrides)
	plan, err := svc.ListPlan(t.Context(), limits.DefaultPlan)
	require.NoError(t, err)
	assert.Equal(t, []limits.PlanEntry{{Plan: limits.DefaultPlan, Key: limits.OrgProjects, Value: limits.Unlimited}}, plan)

	require.NoError(t, svc.ClearOverride(t.Context(), org, limits.OrgProjects))
	require.NoError(t, svc.ClearPlan(t.Context(), limits.DefaultPlan, limits.OrgProjects))
	v, err = svc.Effective(ctx, limits.OrgProjects, org)
	require.NoError(t, err)
	assert.Equal(t, int64(4), v, "clearing both falls back to the cloud default")
	overrides, err = svc.ListOverrides(t.Context())
	require.NoError(t, err)
	assert.Empty(t, overrides)
}

func TestPostgres_OrgSubjectUsesOrgPlan(t *testing.T) {
	f := newFixture(t, "pro")
	ctx := t.Context()
	store := limits.NewStore(f.pool, f.schema, "")
	user, org, project := f.subjects()
	now := time.Now().UTC()
	_, err := f.admin.ExecContext(ctx, `INSERT INTO `+f.schema+`.plan_limits (plan, key, value, updated_at) VALUES
		('first', 'org.projects', 1, $1), ('pro', 'org.projects', 9, $1),
		('first', 'user.orgs_joined', 2, $1), ('pro', 'user.orgs_joined', 8, $1),
		('first', 'project.agents', 3, $1), ('pro', 'project.agents', 7, $1)`, now)
	require.NoError(t, err)

	scoped := tenant.WithOrg(ctx, f.org)
	resolve := func(ctx context.Context, key limits.Key, sub limits.Subject) int64 {
		t.Helper()
		v, ok, err := store.Resolve(ctx, key, sub)
		require.NoError(t, err)
		require.True(t, ok)
		return v
	}
	assert.Equal(t, int64(9), resolve(scoped, limits.OrgProjects, org), "an org reads its own plan")
	assert.Equal(t, int64(1), resolve(ctx, limits.OrgProjects, org), "an org hidden by RLS reads the default plan")
	assert.Equal(t, int64(2), resolve(scoped, limits.UserOrgsJoined, user), "a user reads the default plan")
	assert.Equal(t, int64(3), resolve(scoped, limits.ProjectAgents, project), "a project reads the default plan")

	_, ok, err := store.Resolve(scoped, limits.OrgMembers, org)
	require.NoError(t, err)
	assert.False(t, ok, "no row for the key")
	require.False(t, errors.Is(err, sql.ErrNoRows))
}
