//go:build integration

package widget_test

import (
	"context"
	"database/sql"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"altalune.id/oagent/internal/agent"
	"altalune.id/oagent/internal/kernel/db"
	"altalune.id/oagent/internal/kernel/tenant"
	"altalune.id/oagent/internal/org"
	"altalune.id/oagent/internal/project"
	"altalune.id/oagent/internal/testutil/pgtest"
	"altalune.id/oagent/internal/widget"
)

type pgFixture struct {
	admin  *sql.DB
	pool   db.Pool
	schema string
	store  widget.Store
}

func newPgFixture(t *testing.T) *pgFixture {
	t.Helper()
	pool, admin, schemaName := pgtest.MigratedRLS(t)
	return &pgFixture{admin: admin, pool: pool, schema: schemaName, store: widget.NewStore(pool, schemaName, "")}
}

func in(orgID uuid.UUID) context.Context {
	return tenant.Into(context.Background(), tenant.Context{OrgID: orgID})
}

func (f *pgFixture) seedAgent(t *testing.T) widget.AgentRef {
	t.Helper()
	o, err := org.NewOrg("org-"+uuid.NewString()[:8], "Org", uuid.Nil)
	require.NoError(t, err)
	require.NoError(t, org.NewStore(f.pool, f.schema, "").Save(in(o.ID), o))
	p, err := project.NewProject(o.ID, "prj-"+uuid.NewString()[:8], "Project", uuid.Nil)
	require.NoError(t, err)
	require.NoError(t, project.NewStore(f.pool, f.schema, "").Save(in(o.ID), p))
	a, err := agent.New(o.ID, p.ID, "bot-"+uuid.NewString()[:6], "Bot", "", uuid.Nil)
	require.NoError(t, err)
	require.NoError(t, agent.NewStore(f.pool, f.schema, "").Save(in(o.ID), a))
	return widget.AgentRef{ID: a.ID, OrgID: o.ID, ProjectID: p.ID}
}

func full(t *testing.T, ref widget.AgentRef) *widget.Widget {
	t.Helper()
	limit, radius := int32(7), int32(0)
	w, err := widget.New(ref, widget.Settings{
		Name: "Help", Enabled: true, AllowAnonymous: true, AllowSigned: true, DirectLink: true,
		AllowedOrigins: []string{"https://shop.example.com", "http://[::1]:5173", "http://localhost"}, DailyRunCap: &limit,
		Config: widget.Config{
			Layout: widget.LayoutPage, Theme: widget.Theme{Radius: &radius, Light: widget.Palette{Accent: "#010203"}},
			Texts:      map[string]widget.Texts{"id-ID": {Title: `a "quoted" {title}, with 'commas'`, Suggestions: []string{"x", "y"}}},
			PrivacyURL: "https://example.com/p", LogoURL: "https://cdn.example.com/logo.png",
		},
	}, time.Now())
	require.NoError(t, err)
	return w
}

func TestPostgres_RoundTrip(t *testing.T) {
	f := newPgFixture(t)
	ref := f.seedAgent(t)
	ctx := in(ref.OrgID)
	w := full(t, ref)
	require.NoError(t, f.store.Insert(ctx, w))

	got, err := f.store.ByID(ctx, w.ID)
	require.NoError(t, err)
	assert.WithinDuration(t, w.CreatedAt, got.CreatedAt, time.Millisecond)
	got.CreatedAt, got.UpdatedAt = w.CreatedAt, w.UpdatedAt
	assert.Equal(t, w, got)
	byAgent, err := f.store.ByAgent(ctx, ref.ID)
	require.NoError(t, err)
	assert.Equal(t, w.ID, byAgent.ID)

	resolved, err := f.store.Resolve(context.Background(), w.PublicID)
	require.NoError(t, err)
	assert.Equal(t, widget.Ref{ID: w.ID, OrgID: ref.OrgID, ProjectID: ref.ProjectID, AgentID: ref.ID}, resolved)
	_, err = f.store.Resolve(context.Background(), w.ID.String())
	assert.True(t, widget.IsNotFoundError(err), "%v", err)

	require.NoError(t, w.Update(widget.Settings{Name: "Off"}, time.Now()))
	require.NoError(t, f.store.Update(ctx, w))
	got, err = f.store.ByID(ctx, w.ID)
	require.NoError(t, err)
	assert.Empty(t, got.AllowedOrigins)
	assert.Nil(t, got.DailyRunCap)
	assert.False(t, got.Enabled)
	assert.Equal(t, widget.Config{}, got.Config)

	require.NoError(t, f.store.Delete(ctx, w.ID))
	_, err = f.store.ByID(ctx, w.ID)
	assert.True(t, widget.IsNotFoundError(err), "%v", err)
}

func TestPostgres_AnotherOrgSeesNothing(t *testing.T) {
	t.Run("row level security", func(t *testing.T) { anotherOrgSeesNothing(t, newPgFixture(t)) })
	t.Run("the queries alone", func(t *testing.T) {
		sqlDB, schemaName := pgtest.Migrated(t)
		pool := db.Pool{W: sqlDB, R: sqlDB}
		anotherOrgSeesNothing(t, &pgFixture{admin: sqlDB, pool: pool, schema: schemaName, store: widget.NewStore(pool, schemaName, "")})
	})
}

func anotherOrgSeesNothing(t *testing.T, f *pgFixture) {
	t.Helper()
	ref, other := f.seedAgent(t), f.seedAgent(t)
	w := full(t, ref)
	require.NoError(t, f.store.Insert(in(ref.OrgID), w))
	ctx := in(other.OrgID)

	_, err := f.store.ByID(ctx, w.ID)
	assert.True(t, widget.IsNotFoundError(err), "ByID: %v", err)
	_, err = f.store.ByAgent(ctx, ref.ID)
	assert.True(t, widget.IsNotFoundError(err), "ByAgent: %v", err)
	assert.True(t, widget.IsNotFoundError(f.store.Update(ctx, w)), "Update")
	assert.True(t, widget.IsNotFoundError(f.store.Delete(ctx, w.ID)), "Delete")
	_, err = f.store.BumpEpoch(ctx, w.ID, time.Now())
	assert.True(t, widget.IsNotFoundError(err), "BumpEpoch: %v", err)
	assert.True(t, widget.IsNotFoundError(f.store.Insert(ctx, w)), "Insert naming another org")
	got, err := f.store.ByID(in(ref.OrgID), w.ID)
	require.NoError(t, err)
	assert.Zero(t, got.TokenEpoch)
}

func TestPostgres_ConcurrentCreatesForOneAgentHaveOneWinner(t *testing.T) {
	f := newPgFixture(t)
	ref := f.seedAgent(t)
	svc := widget.NewService(f.store, db.NewTransactor(f.pool), unexpected())
	const n = 8
	errs := make([]error, n)
	var wg sync.WaitGroup
	start := make(chan struct{})
	for i := range n {
		wg.Go(func() {
			<-start
			_, errs[i] = svc.Create(in(ref.OrgID), ref, widget.Settings{Name: "Help"})
		})
	}
	close(start)
	wg.Wait()
	won := 0
	for _, err := range errs {
		if err == nil {
			won++
			continue
		}
		assert.True(t, widget.IsAlreadyExistsError(err), "%v", err)
	}
	assert.Equal(t, 1, won)
}

func TestPostgres_ConcurrentEndSessionsEachRaiseTheEpoch(t *testing.T) {
	f := newPgFixture(t)
	ref := f.seedAgent(t)
	ctx := in(ref.OrgID)
	w := full(t, ref)
	require.NoError(t, f.store.Insert(ctx, w))
	const n = 10
	var wg sync.WaitGroup
	start := make(chan struct{})
	for range n {
		wg.Go(func() {
			<-start
			_, err := f.store.BumpEpoch(ctx, w.ID, time.Now())
			assert.NoError(t, err)
		})
	}
	close(start)
	wg.Wait()
	got, err := f.store.ByID(ctx, w.ID)
	require.NoError(t, err)
	assert.Equal(t, int32(n), got.TokenEpoch)

	require.NoError(t, f.store.Update(ctx, w), "w still holds the epoch it was made with")
	got, err = f.store.ByID(ctx, w.ID)
	require.NoError(t, err)
	assert.Equal(t, int32(n), got.TokenEpoch, "an update never writes the epoch")
}

func TestPostgres_ASecondLockWaitsForTheFirstAndSeesItsWrite(t *testing.T) {
	f := newPgFixture(t)
	ref := f.seedAgent(t)
	ctx := in(ref.OrgID)
	w := full(t, ref)
	require.NoError(t, f.store.Insert(ctx, w))
	uow := db.NewTransactor(f.pool)
	seen := make(chan string, 1)

	err := uow.RunInTx(ctx, func(tx context.Context) error {
		first, err := f.store.LockForUpdate(tx, w.ID)
		if err != nil {
			return err
		}
		go func() {
			assert.NoError(t, uow.RunInTx(ctx, func(tx context.Context) error {
				second, err := f.store.LockForUpdate(tx, w.ID)
				if err != nil {
					return err
				}
				seen <- second.Name
				return nil
			}))
		}()
		select {
		case name := <-seen:
			seen <- name
		case <-time.After(500 * time.Millisecond):
		}
		first.Name = "first"
		return f.store.Update(tx, first)
	})
	require.NoError(t, err)
	select {
	case name := <-seen:
		assert.Equal(t, "first", name)
	case <-time.After(10 * time.Second):
		t.Fatal("the second lock never returned")
	}
}

func TestPostgres_UsageCountsTheUTCDay(t *testing.T) {
	f := newPgFixture(t)
	ref := f.seedAgent(t)
	ctx := in(ref.OrgID)
	w := full(t, ref)
	require.NoError(t, f.store.Insert(ctx, w))
	today := time.Now().UTC().Truncate(24 * time.Hour)

	day, runs, err := f.store.Usage(ctx, w.ID)
	require.NoError(t, err)
	assert.Equal(t, today, day)
	assert.Zero(t, runs)

	for d, n := range map[time.Time]int{today: 3, today.AddDate(0, 0, -1): 9} {
		_, err = f.admin.Exec(`INSERT INTO `+f.schema+`.widget_daily_runs (org_id, project_id, widget_id, day, runs) VALUES ($1, $2, $3, $4, $5)`,
			ref.OrgID, ref.ProjectID, w.ID, d, n)
		require.NoError(t, err)
	}
	_, runs, err = f.store.Usage(ctx, w.ID)
	require.NoError(t, err)
	assert.Equal(t, int32(3), runs)

	other := f.seedAgent(t)
	_, runs, err = f.store.Usage(in(other.OrgID), w.ID)
	require.NoError(t, err)
	assert.Zero(t, runs, "another org counts nothing")
}

func TestPostgres_ARevokedVisitorStaysRevoked(t *testing.T) {
	f := newPgFixture(t)
	ref := f.seedAgent(t)
	ctx := in(ref.OrgID)
	w := full(t, ref)
	require.NoError(t, f.store.Insert(ctx, w))
	hash := strings.Repeat("a", 64)

	revoked, err := f.store.Revoked(ctx, w.ID, hash)
	require.NoError(t, err)
	assert.False(t, revoked)
	require.NoError(t, f.store.Revoke(ctx, w, hash, time.Now()))
	require.NoError(t, f.store.Revoke(ctx, w, hash, time.Now()), "a second logout is no error")
	revoked, err = f.store.Revoked(ctx, w.ID, hash)
	require.NoError(t, err)
	assert.True(t, revoked)

	other := f.seedAgent(t)
	revoked, err = f.store.Revoked(in(other.OrgID), w.ID, hash)
	require.NoError(t, err)
	assert.False(t, revoked, "another org sees nothing")

	require.NoError(t, f.store.Delete(ctx, w.ID))
	assert.True(t, widget.IsNotFoundError(f.store.Revoke(ctx, w, strings.Repeat("b", 64), time.Now())), "a deleted widget takes no row")
}
