package role

import (
	"errors"
	"strings"

	"github.com/go-jet/jet/v2/postgres"

	"altalune.id/oagent/internal/kernel/db"
	"altalune.id/oagent/schema/entity"
)

var errLockOutsideTx = errors.New("role.postgres: a row lock needs a transaction")

type postgresStore struct {
	pool        db.Pool
	roles       *entity.Roles
	memberships *entity.Memberships
	invites     *entity.Invites
	permsText   postgres.Expression
	memberCount postgres.Expression
	resolveStmt string
}

// NewStore builds the Postgres store over pool.
func NewStore(pool db.Pool, schema, tablePrefix string) *postgresStore {
	if schema == "" {
		schema = "public"
	}
	return &postgresStore{
		pool: pool, roles: entity.NewRoles(schema, tablePrefix),
		memberships: entity.NewMemberships(schema, tablePrefix), invites: entity.NewInvites(schema, tablePrefix),
		permsText: postgres.Raw("array_to_string(roles.permissions, ',')"),
		memberCount: postgres.Raw("(SELECT count(*) FROM " + schema + "." + tablePrefix +
			"memberships m WHERE m.org_id = roles.org_id AND m.role_id = roles.id)"),
		resolveStmt: `SELECT r.id AS "roles.id", r.org_id AS "roles.org_id" FROM ` + schema + "." + tablePrefix +
			"resolve_role_by_public_id(#publicID) r",
	}
}

// SECURITY: permissions are catalog names, validated before they reach the store, so they hold no quote or comma.
func permissionsExpr(perms []string) postgres.StringExpression {
	return postgres.StringExp(postgres.CAST(postgres.String("{" + strings.Join(perms, ",") + "}")).AS("text[]"))
}

func splitPermissions(s string) []string {
	if s == "" {
		return []string{}
	}
	return strings.Split(s, ",")
}
