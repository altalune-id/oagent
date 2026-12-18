package role

import (
	"context"
	"fmt"
	"time"

	"github.com/go-jet/jet/v2/postgres"
	"github.com/go-jet/jet/v2/qrm"
	"github.com/google/uuid"

	"altalune.id/oagent/internal/kernel/db"
)

type roleRow struct {
	ID          uuid.UUID `alias:"roles.id"`
	PublicID    string    `alias:"roles.public_id"`
	OrgID       uuid.UUID `alias:"roles.org_id"`
	Name        string    `alias:"roles.name"`
	Description string    `alias:"roles.description"`
	Permissions string    `alias:"roles.permissions"`
	CreatedAt   time.Time `alias:"roles.created_at"`
	UpdatedAt   time.Time `alias:"roles.updated_at"`
	MemberCount int64     `alias:"roles.member_count"`
}

func (r *roleRow) toListed() Listed {
	return Listed{Role: Role{
		ID: r.ID, PublicID: r.PublicID, OrgID: r.OrgID, Name: r.Name, Description: r.Description,
		Permissions: splitPermissions(r.Permissions), CreatedAt: r.CreatedAt, UpdatedAt: r.UpdatedAt,
	}, MemberCount: r.MemberCount}
}

func (s *postgresStore) projection() postgres.ProjectionList {
	t := s.roles
	return postgres.ProjectionList{
		t.ID, t.PublicID, t.OrgID, t.Name, t.Description, s.permsText.AS("roles.permissions"), t.CreatedAt, t.UpdatedAt,
		s.memberCount.AS("roles.member_count"),
	}
}

// Find returns orgID's role id.
func (s *postgresStore) Find(ctx context.Context, orgID, id uuid.UUID) (*Role, error) {
	t := s.roles
	stmt := postgres.SELECT(s.projection()).FROM(t).WHERE(t.OrgID.EQ(postgres.UUID(orgID)).AND(t.ID.EQ(postgres.UUID(id))))
	var row roleRow
	err := db.ReadPrimary(ctx, s.pool, func(q qrm.DB) error { return stmt.QueryContext(ctx, q, &row) })
	if db.IsNoRows(err) {
		return nil, &NotFoundError{}
	}
	if err != nil {
		return nil, fmt.Errorf("role.postgres: Find: %w", err)
	}
	r := row.toListed().Role
	return &r, nil
}

// Lock returns orgID's role id with a row lock held until the transaction on ctx ends.
func (s *postgresStore) Lock(ctx context.Context, orgID, id uuid.UUID, exclusive bool) (*Role, error) {
	tx, ok := db.CurrentTx(ctx)
	if !ok {
		return nil, errLockOutsideTx
	}
	t := s.roles
	lock := postgres.SHARE()
	if exclusive {
		lock = postgres.UPDATE()
	}
	stmt := postgres.SELECT(s.projection()).FROM(t).WHERE(t.OrgID.EQ(postgres.UUID(orgID)).AND(t.ID.EQ(postgres.UUID(id)))).FOR(lock)
	var row roleRow
	err := stmt.QueryContext(ctx, tx, &row)
	if db.IsNoRows(err) {
		return nil, &NotFoundError{}
	}
	if err != nil {
		return nil, fmt.Errorf("role.postgres: Lock: %w", err)
	}
	r := row.toListed().Role
	return &r, nil
}

// List returns orgID's roles by name, each with its member count.
func (s *postgresStore) List(ctx context.Context, orgID uuid.UUID) ([]Listed, error) {
	t := s.roles
	stmt := postgres.SELECT(s.projection()).FROM(t).WHERE(t.OrgID.EQ(postgres.UUID(orgID))).
		ORDER_BY(postgres.LOWER(t.Name).ASC(), t.ID.ASC())
	var rows []roleRow
	if err := db.ReadPrimary(ctx, s.pool, func(q qrm.DB) error { return stmt.QueryContext(ctx, q, &rows) }); err != nil && !db.IsNoRows(err) {
		return nil, fmt.Errorf("role.postgres: List: %w", err)
	}
	out := make([]Listed, 0, len(rows))
	for i := range rows {
		out = append(out, rows[i].toListed())
	}
	return out, nil
}

// Count counts orgID's roles.
func (s *postgresStore) Count(ctx context.Context, orgID uuid.UUID) (int64, error) {
	t := s.roles
	return s.count(ctx, "Count", postgres.SELECT(postgres.COUNT(postgres.STAR).AS("count")).FROM(t).
		WHERE(t.OrgID.EQ(postgres.UUID(orgID))))
}

// CountHolders counts the members and the pending invites holding orgID's role id.
func (s *postgresStore) CountHolders(ctx context.Context, orgID, id uuid.UUID) (int64, error) {
	m, i := s.memberships, s.invites
	members, err := s.count(ctx, "CountHolders", postgres.SELECT(postgres.COUNT(postgres.STAR).AS("count")).FROM(m).
		WHERE(m.OrgID.EQ(postgres.UUID(orgID)).AND(m.RoleID.EQ(postgres.UUID(id)))))
	if err != nil {
		return 0, err
	}
	invites, err := s.count(ctx, "CountHolders", postgres.SELECT(postgres.COUNT(postgres.STAR).AS("count")).FROM(i).
		WHERE(i.OrgID.EQ(postgres.UUID(orgID)).AND(i.RoleID.EQ(postgres.UUID(id))).
			AND(i.AcceptedAt.IS_NULL()).AND(i.RevokedAt.IS_NULL()).AND(i.ExpiresAt.GT(postgres.TimestampzT(time.Now().UTC())))))
	if err != nil {
		return 0, err
	}
	return members + invites, nil
}

func (s *postgresStore) count(ctx context.Context, op string, stmt postgres.Statement) (int64, error) {
	var res struct {
		Count int64 `alias:"count"`
	}
	if err := db.ReadPrimary(ctx, s.pool, func(q qrm.DB) error { return stmt.QueryContext(ctx, q, &res) }); err != nil {
		return 0, fmt.Errorf("role.postgres: %s: %w", op, err)
	}
	return res.Count, nil
}

// Resolve finds a role and its org by public id through the resolve_role_by_public_id definer.
func (s *postgresStore) Resolve(ctx context.Context, publicID string) (id, orgID uuid.UUID, err error) {
	var row struct {
		ID    uuid.UUID `alias:"roles.id"`
		OrgID uuid.UUID `alias:"roles.org_id"`
	}
	stmt := postgres.RawStatement(s.resolveStmt, postgres.RawArgs{"#publicID": publicID})
	err = db.ReadPrimary(ctx, s.pool, func(q qrm.DB) error { return stmt.QueryContext(ctx, q, &row) })
	if db.IsNoRows(err) {
		return uuid.Nil, uuid.Nil, &NotFoundError{}
	}
	if err != nil {
		return uuid.Nil, uuid.Nil, fmt.Errorf("role.postgres: Resolve: %w", err)
	}
	return row.ID, row.OrgID, nil
}
