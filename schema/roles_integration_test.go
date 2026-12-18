//go:build integration

package schema_test

import (
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"altalune.id/oagent/internal/testutil/pgtest"
)

func TestMigrations_RoleCheckAllowsCustomOnlyWithRoleID(t *testing.T) {
	sqlDB, _ := pgtest.Migrated(t)
	ctx := t.Context()
	s := seedTwoOrgs(t, sqlDB)
	user := uuid.New()
	_, err := sqlDB.ExecContext(ctx, `INSERT INTO users (id, public_id, email, created_at, updated_at) VALUES ($1, 'u1', 'u1@example.com', now(), now())`, user)
	require.NoError(t, err)
	roleA, roleB := uuid.New(), uuid.New()
	for role, org := range map[uuid.UUID]uuid.UUID{roleA: s.orgA, roleB: s.orgB} {
		_, err := sqlDB.ExecContext(ctx, `INSERT INTO roles (id, public_id, org_id, name, permissions, created_at, updated_at) VALUES ($1, $2, $3, 'Viewer', '{agent:read}', now(), now())`,
			role, "r"+role.String()[:8], org)
		require.NoError(t, err)
	}
	_, err = sqlDB.ExecContext(ctx, `INSERT INTO roles (id, public_id, org_id, name, permissions, created_at, updated_at) VALUES ($1, 'rdup', $2, 'viewer', '{}', now(), now())`, uuid.New(), s.orgA)
	assert.Error(t, err, "role names are unique per org, ignoring case")

	membership := func(role string, roleID any) error {
		_, err := sqlDB.ExecContext(ctx, `INSERT INTO memberships (id, public_id, org_id, user_id, role, role_id, created_at) VALUES ($1, $2, $3, $4, $5, $6, now())`,
			uuid.New(), uuid.NewString(), s.orgA, user, role, roleID)
		return err
	}
	invite := func(role string, roleID any) error {
		_, err := sqlDB.ExecContext(ctx, `INSERT INTO invites (id, public_id, org_id, email, role, role_id, token_hash, expires_at, created_at, updated_at, email_only)
			VALUES ($1, $2, $3, $4, $5, $6, $2, now(), now(), now(), false)`,
			uuid.New(), uuid.NewString(), s.orgA, uuid.NewString()[:8]+"@example.com", role, roleID)
		return err
	}
	for name, insert := range map[string]func(string, any) error{"memberships": membership, "invites": invite} {
		assert.Error(t, insert("custom", nil), "%s: custom without role_id is refused", name)
		assert.Error(t, insert("admin", roleA), "%s: a built-in role with role_id is refused", name)
		assert.Error(t, insert("custom", roleB), "%s: a role from another org is refused by the composite key", name)
		assert.Error(t, insert("viewer", nil), "%s: an unknown role is refused", name)
	}
	require.NoError(t, invite("member", nil), "built-in rows stay valid")
	require.NoError(t, invite("custom", roleA))
	require.NoError(t, membership("custom", roleA))

	_, err = sqlDB.ExecContext(ctx, `DELETE FROM roles WHERE id = $1`, roleA)
	assert.Error(t, err, "a held role cannot be deleted")
	_, err = sqlDB.ExecContext(ctx, `DELETE FROM orgs WHERE id = $1`, s.orgA)
	require.NoError(t, err, "an org delete cascades through its roles and their holders")
}
