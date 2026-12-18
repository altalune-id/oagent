//go:build integration

package role_test

import (
	"context"
	"database/sql"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"golang.org/x/sync/errgroup"

	"altalune.id/oagent/apperror"
	"altalune.id/oagent/internal/kernel/audit"
	"altalune.id/oagent/internal/kernel/db"
	"altalune.id/oagent/internal/kernel/tenant"
	"altalune.id/oagent/internal/org/member"
	"altalune.id/oagent/internal/org/role"
	"altalune.id/oagent/internal/testutil/pgtest"
	"altalune.id/oagent/scope"
)

type pgFixture struct {
	pool   db.Pool
	admin  *sql.DB
	schema string
	store  role.Store
	t      *testing.T
}

func newPGFixture(t *testing.T) *pgFixture {
	t.Helper()
	pool, admin, schemaName := pgtest.MigratedRLS(t)
	return &pgFixture{pool: pool, admin: admin, schema: schemaName, store: role.NewStore(pool, schemaName, ""), t: t}
}

func (f *pgFixture) exec(q string, args ...any) {
	f.t.Helper()
	_, err := f.admin.ExecContext(f.t.Context(), q, args...)
	require.NoError(f.t, err)
}

func (f *pgFixture) org() uuid.UUID {
	id := uuid.New()
	f.exec(`INSERT INTO `+f.schema+`.orgs (id, public_id, slug, name, created_at, updated_at) VALUES ($1, $2, $2, 'Org', now(), now())`, id, "o"+id.String()[:12])
	return id
}

func (f *pgFixture) holder(orgID, roleID uuid.UUID) {
	u := uuid.New()
	f.exec(`INSERT INTO `+f.schema+`.users (id, public_id, email, created_at, updated_at) VALUES ($1, $2, $3, now(), now())`, u, "u"+u.String()[:12], u.String()[:8]+"@example.com")
	f.exec(`INSERT INTO `+f.schema+`.memberships (id, public_id, org_id, user_id, role, role_id, created_at) VALUES ($1, $2, $3, $4, 'custom', $5, now())`,
		uuid.New(), "m"+u.String()[:12], orgID, u, roleID)
}

func (f *pgFixture) invite(orgID, roleID uuid.UUID, spent bool) uuid.UUID {
	id := uuid.New()
	var accepted any
	if spent {
		accepted = time.Now()
	}
	f.exec(`INSERT INTO `+f.schema+`.invites (id, public_id, org_id, email, role, role_id, token_hash, expires_at, accepted_at, created_at, updated_at, email_only)
		VALUES ($1, $2, $3, $4, 'custom', $5, $2, now() + interval '1 day', $6, now(), now(), false)`, id, "i"+id.String()[:12], orgID, id.String()[:8]+"@example.com", roleID, accepted)
	return id
}

func in(ctx context.Context, orgID uuid.UUID) context.Context {
	return tenant.Into(ctx, tenant.Context{OrgID: orgID})
}

func (f *pgFixture) save(orgID uuid.UUID, name string, perms ...string) *role.Role {
	f.t.Helper()
	r, err := role.New(orgID, name, "", perms)
	require.NoError(f.t, err)
	require.NoError(f.t, f.store.Save(in(f.t.Context(), orgID), r))
	return r
}

func TestStore_SaveFindListUpdate(t *testing.T) {
	f := newPGFixture(t)
	ctx := t.Context()
	org, other := f.org(), f.org()
	r := f.save(org, "Viewer", scope.AgentRead, scope.ProjectRead)
	f.save(org, "auditor", scope.OrgRead)

	got, err := f.store.Find(in(ctx, org), org, r.ID)
	require.NoError(t, err)
	assert.Equal(t, []string{scope.AgentRead, scope.ProjectRead}, got.Permissions)
	assert.Equal(t, r.PublicID, got.PublicID)

	_, err = f.store.Find(in(ctx, other), other, r.ID)
	assert.True(t, role.IsNotFoundError(err), "another org's scope sees nothing")

	dup, err := role.New(org, "VIEWER", "", []string{scope.OrgRead})
	require.NoError(t, err)
	assert.True(t, role.IsAlreadyExistsError(f.store.Save(in(ctx, org), dup)), "names are unique per org, ignoring case")
	dup.OrgID = other
	require.NoError(t, f.store.Save(in(ctx, other), dup), "the same name in another org")

	f.holder(org, r.ID)
	list, err := f.store.List(in(ctx, org), org)
	require.NoError(t, err)
	require.Len(t, list, 2)
	assert.Equal(t, "auditor", list[0].Name, "by name, ignoring case")
	assert.Equal(t, int64(1), list[1].MemberCount)

	require.NoError(t, got.Edit("auditor", "", []string{scope.OrgRead}))
	assert.True(t, role.IsAlreadyExistsError(f.store.Update(in(ctx, org), got)))
	require.NoError(t, got.Edit("Reader", "d", []string{scope.OrgRead}))
	require.NoError(t, f.store.Update(in(ctx, org), got))
	got, err = f.store.Find(in(ctx, org), org, r.ID)
	require.NoError(t, err)
	assert.Equal(t, "Reader", got.Name)
	assert.Equal(t, []string{scope.OrgRead}, got.Permissions)

	n, err := f.store.Count(in(ctx, org), org)
	require.NoError(t, err)
	assert.Equal(t, int64(2), n)

	id, orgID, err := f.store.Resolve(ctx, r.PublicID)
	require.NoError(t, err)
	assert.Equal(t, r.ID, id)
	assert.Equal(t, org, orgID, "the definer names the org with no scope on ctx")
	_, _, err = f.store.Resolve(ctx, "nope")
	assert.True(t, role.IsNotFoundError(err))
}

func TestStore_DeleteNeedsNoHolder(t *testing.T) {
	f := newPGFixture(t)
	ctx := t.Context()
	org := f.org()
	r := f.save(org, "Viewer", scope.AgentRead)
	spent := f.invite(org, r.ID, true)
	n, err := f.store.CountHolders(in(ctx, org), org, r.ID)
	require.NoError(t, err)
	assert.Zero(t, n, "a used-up invite holds nothing")

	live := f.invite(org, r.ID, false)
	n, err = f.store.CountHolders(in(ctx, org), org, r.ID)
	require.NoError(t, err)
	assert.Equal(t, int64(1), n)
	assert.True(t, role.IsInUseError(f.store.Delete(in(ctx, org), org, r.ID)), "the key refuses a held role")

	f.exec(`DELETE FROM `+f.schema+`.invites WHERE id = $1`, live)
	f.holder(org, r.ID)
	n, err = f.store.CountHolders(in(ctx, org), org, r.ID)
	require.NoError(t, err)
	assert.Equal(t, int64(1), n)
	f.exec(`DELETE FROM `+f.schema+`.memberships WHERE role_id = $1`, r.ID)

	require.NoError(t, db.RunInTx(in(ctx, org), f.pool, func(ctx context.Context) error { return f.store.Delete(ctx, org, r.ID) }))
	var left int
	require.NoError(t, f.admin.QueryRowContext(ctx, `SELECT count(*) FROM `+f.schema+`.invites WHERE id = $1`, spent).Scan(&left))
	assert.Zero(t, left, "the used-up invite goes with the role")
	assert.True(t, role.IsNotFoundError(f.store.Delete(in(ctx, org), org, r.ID)))
}

func TestService_EachWriteAuditsInItsTransaction(t *testing.T) {
	f := newPGFixture(t)
	ctx := t.Context()
	org := f.org()
	w := audit.NewWriter(f.pool, f.schema, "")
	svc := role.NewService(f.store, db.NewTransactor(f.pool), apperror.NewReporter(nil, false).Unexpected).WithAuditor(w)
	op := member.Requester{Operator: true}

	r, err := svc.Create(ctx, op, org, role.Input{Name: "Viewer", Permissions: []string{scope.AgentRead}})
	require.NoError(t, err)
	_, err = svc.Update(ctx, op, org, r.ID, role.Input{Name: "Viewer", Permissions: []string{scope.AgentRead, scope.ProjectRead}})
	require.NoError(t, err)
	require.NoError(t, svc.Delete(ctx, op, org, r.ID))

	entries, _, err := w.List(in(ctx, org), org, audit.Cursor{}, 10)
	require.NoError(t, err)
	var actions []string
	for _, e := range entries {
		actions = append(actions, e.Action)
	}
	assert.Equal(t, []string{"role.deleted", "role.updated", "role.created"}, actions)
}

// SECURITY: an assign reads the role FOR SHARE, so an edit holding it FOR UPDATE finishes first and the assign checks the new permissions.
func TestStore_EditBlocksAShareLockUntilItCommits(t *testing.T) {
	f := newPGFixture(t)
	ctx := t.Context()
	org := f.org()
	r := f.save(org, "Viewer", scope.AgentRead)

	locked, release := make(chan struct{}), make(chan struct{})
	var g errgroup.Group
	g.Go(func() error {
		return db.RunInTx(in(ctx, org), f.pool, func(ctx context.Context) error {
			held, err := f.store.Lock(ctx, org, r.ID, true)
			if err != nil {
				return err
			}
			close(locked)
			<-release
			if err := held.Edit("Viewer", "", []string{scope.OrgWrite}); err != nil {
				return err
			}
			return f.store.Update(ctx, held)
		})
	})
	<-locked
	var shared *role.Role
	readDone := make(chan struct{})
	g.Go(func() error {
		defer close(readDone)
		return db.RunInTx(in(ctx, org), f.pool, func(ctx context.Context) error {
			var err error
			shared, err = f.store.Lock(ctx, org, r.ID, false)
			return err
		})
	})
	select {
	case <-readDone:
		t.Fatal("the share lock did not wait for the edit")
	case <-time.After(300 * time.Millisecond):
	}
	close(release)
	require.NoError(t, g.Wait())
	assert.Equal(t, []string{scope.OrgWrite}, shared.Permissions, "the assign sees the committed edit")

	_, err := f.store.Lock(ctx, org, r.ID, false)
	assert.Error(t, err, "a row lock needs a transaction")
}

func TestStore_AnExpiredInviteHoldsNothing(t *testing.T) {
	f := newPGFixture(t)
	ctx := t.Context()
	org := f.org()
	r := f.save(org, "Viewer", scope.AgentRead)
	expired := f.invite(org, r.ID, false)
	f.exec(`UPDATE `+f.schema+`.invites SET expires_at = now() - interval '1 minute' WHERE id = $1`, expired)

	n, err := f.store.CountHolders(in(ctx, org), org, r.ID)
	require.NoError(t, err)
	assert.Zero(t, n, "an expired invite cannot be accepted, so it holds nothing")

	require.NoError(t, db.RunInTx(in(ctx, org), f.pool, func(ctx context.Context) error { return f.store.Delete(ctx, org, r.ID) }))
	var left int
	require.NoError(t, f.admin.QueryRowContext(ctx, `SELECT count(*) FROM `+f.schema+`.invites WHERE id = $1`, expired).Scan(&left))
	assert.Zero(t, left, "the expired invite goes with the role")
}
