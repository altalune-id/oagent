package member

import (
	"context"
	"fmt"

	"github.com/go-jet/jet/v2/postgres"
	"github.com/go-jet/jet/v2/qrm"
	"github.com/google/uuid"

	"altalune.id/oagent/internal/kernel/db"
)

// Find returns the membership of userID in orgID.
func (s *postgresStore) Find(ctx context.Context, orgID, userID uuid.UUID) (*Membership, error) {
	t := s.memberships
	stmt := postgres.SELECT(t.AllColumns).FROM(t).
		WHERE(t.OrgID.EQ(postgres.UUID(orgID)).AND(t.UserID.EQ(postgres.UUID(userID)))).
		LIMIT(1)
	var row membershipRow
	if err := db.ReadPrimary(ctx, s.pool, func(q qrm.DB) error { return stmt.QueryContext(ctx, q, &row) }); err != nil {
		if db.IsNoRows(err) {
			return nil, &NotFoundError{}
		}
		return nil, fmt.Errorf("member.postgres: Find: %w", err)
	}
	return row.toMembership(), nil
}

// ListByUser returns userID's memberships, oldest first.
func (s *postgresStore) ListByUser(ctx context.Context, userID uuid.UUID) ([]*Membership, error) {
	t := s.memberships
	stmt := postgres.SELECT(t.AllColumns).FROM(t).
		WHERE(t.UserID.EQ(postgres.UUID(userID))).
		ORDER_BY(t.CreatedAt.ASC(), t.ID.ASC())
	var rows []membershipRow
	if err := db.ReadPrimary(ctx, s.pool, func(q qrm.DB) error { return stmt.QueryContext(ctx, q, &rows) }); err != nil && !db.IsNoRows(err) {
		return nil, fmt.Errorf("member.postgres: ListByUser: %w", err)
	}
	out := make([]*Membership, 0, len(rows))
	for i := range rows {
		out = append(out, rows[i].toMembership())
	}
	return out, nil
}

// CountOwners returns how many owners orgID has.
func (s *postgresStore) CountOwners(ctx context.Context, orgID uuid.UUID) (int, error) {
	t := s.memberships
	stmt := postgres.SELECT(postgres.COUNT(postgres.STAR).AS("count")).FROM(t).
		WHERE(t.OrgID.EQ(postgres.UUID(orgID)).AND(t.Role.EQ(postgres.String(string(RoleOwner)))))
	var res struct {
		Count int64 `alias:"count"`
	}
	if err := db.ReadPrimary(ctx, s.pool, func(q qrm.DB) error { return stmt.QueryContext(ctx, q, &res) }); err != nil {
		return 0, fmt.Errorf("member.postgres: CountOwners: %w", err)
	}
	return int(res.Count), nil
}

// CountMembers counts orgID's memberships.
func (s *postgresStore) CountMembers(ctx context.Context, orgID uuid.UUID) (int64, error) {
	t := s.memberships
	stmt := postgres.SELECT(postgres.COUNT(postgres.STAR).AS("count")).FROM(t).WHERE(t.OrgID.EQ(postgres.UUID(orgID)))
	var res struct {
		Count int64 `alias:"count"`
	}
	if err := db.ReadPrimary(ctx, s.pool, func(q qrm.DB) error { return stmt.QueryContext(ctx, q, &res) }); err != nil {
		return 0, fmt.Errorf("member.postgres: CountMembers: %w", err)
	}
	return res.Count, nil
}

// Joined returns every org userID belongs to and the role held there, through the list_memberships_of_user definer.
func (s *postgresStore) Joined(ctx context.Context, userID uuid.UUID) ([]*Membership, error) {
	var rows []struct {
		OrgID uuid.UUID `alias:"memberships.org_id"`
		Role  string    `alias:"memberships.role"`
	}
	stmt := postgres.RawStatement(s.joinedStmt, postgres.RawArgs{"#user": userID})
	if err := db.ReadPrimary(ctx, s.pool, func(q qrm.DB) error { return stmt.QueryContext(ctx, q, &rows) }); err != nil && !db.IsNoRows(err) {
		return nil, fmt.Errorf("member.postgres: Joined: %w", err)
	}
	out := make([]*Membership, 0, len(rows))
	for _, r := range rows {
		out = append(out, &Membership{OrgID: r.OrgID, UserID: userID, Role: Role(r.Role)})
	}
	return out, nil
}

// ListByOrg returns orgID's members with their email and name, owners first, then admins, then members, each by email.
func (s *postgresStore) ListByOrg(ctx context.Context, orgID uuid.UUID) ([]Member, error) {
	t, u, r := s.memberships, s.users, s.roles
	stmt := postgres.SELECT(t.AllColumns, u.PublicID, u.Email, u.Name, r.PublicID, r.Name).
		FROM(t.INNER_JOIN(u, u.ID.EQ(t.UserID)).LEFT_JOIN(r, r.OrgID.EQ(t.OrgID).AND(r.ID.EQ(t.RoleID)))).
		WHERE(t.OrgID.EQ(postgres.UUID(orgID))).
		ORDER_BY(
			t.Role.EQ(postgres.String(string(RoleOwner))).DESC(),
			t.Role.EQ(postgres.String(string(RoleAdmin))).DESC(),
			u.Email.ASC(), t.ID.ASC(),
		)
	var rows []memberRow
	if err := db.ReadPrimary(ctx, s.pool, func(q qrm.DB) error { return stmt.QueryContext(ctx, q, &rows) }); err != nil && !db.IsNoRows(err) {
		return nil, fmt.Errorf("member.postgres: ListByOrg: %w", err)
	}
	out := make([]Member, 0, len(rows))
	for i := range rows {
		out = append(out, Member{
			Membership: *rows[i].Membership.toMembership(), UserPublicID: rows[i].UserPublicID, Email: rows[i].Email, Name: rows[i].Name,
			RolePublicID: rows[i].RolePublicID.String, RoleName: rows[i].RoleName.String,
		})
	}
	return out, nil
}
