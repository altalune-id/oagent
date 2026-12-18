//go:build integration

package admin_test

import (
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"altalune.id/oagent/internal/admin"
	"altalune.id/oagent/internal/testutil/pgtest"
)

func TestDirectory_ListsEveryOrgAndUserByPublicID(t *testing.T) {
	pool, adm, schema := pgtest.MigratedRLS(t)
	ctx := t.Context()
	s := schema + "."
	now := time.Now().UTC().Truncate(time.Microsecond)
	sys, acme, owner := uuid.New(), uuid.New(), uuid.New()
	for _, q := range []struct {
		sql  string
		args []any
	}{
		{`INSERT INTO ` + s + `users (id, public_id, email, name, created_at, updated_at, last_sign_in_at) VALUES ($1, 'u1', 'a@example.com', 'Ada', $2, $2, $2)`, []any{owner, now}},
		{`INSERT INTO ` + s + `orgs (id, public_id, slug, name, created_at, updated_at, is_system) VALUES ($1, 'o1sys', 'sys', 'Sys', $3, $3, true), ($2, 'o2acme', 'acme', 'Acme', $3, $3, false)`, []any{sys, acme, now}},
		{`INSERT INTO ` + s + `memberships (id, public_id, org_id, user_id, role, created_at) VALUES (gen_random_uuid(), 'm1', $1, $3, 'owner', $4), (gen_random_uuid(), 'm2', $2, $3, 'owner', $4)`, []any{sys, acme, owner, now}},
	} {
		_, err := adm.ExecContext(ctx, q.sql, q.args...)
		require.NoError(t, err)
	}
	d := admin.NewDirectory(pool, schema, "")

	orgs, err := d.ListOrgs(ctx)
	require.NoError(t, err)
	require.Len(t, orgs, 2)
	assert.Equal(t, "o1sys", orgs[0].PublicID)
	assert.True(t, orgs[0].IsSystem)
	assert.Equal(t, "o2acme", orgs[1].PublicID)
	assert.Equal(t, "first", orgs[1].Plan)
	assert.Equal(t, int64(1), orgs[1].Members)
	require.NotNil(t, orgs[1].LastActiveAt)
	assert.True(t, now.Equal(*orgs[1].LastActiveAt))
	assert.Equal(t, time.UTC, orgs[1].CreatedAt.Location())

	users, err := d.ListUsers(ctx)
	require.NoError(t, err)
	require.Len(t, users, 1)
	assert.Equal(t, admin.UserRow{PublicID: "u1", Email: "a@example.com", Name: "Ada", CreatedAt: now, LastSignInAt: &now, Orgs: 2, Staff: true}, users[0])
}
