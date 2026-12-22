package invite

import (
	"context"
	"fmt"
	"time"

	"github.com/go-jet/jet/v2/postgres"
	"github.com/go-jet/jet/v2/qrm"
	"github.com/google/uuid"

	"altalune.id/oagent/internal/kernel/db"
	"altalune.id/oagent/internal/org/member"
)

// Live returns orgID's invite for email that is neither accepted nor revoked, locked FOR UPDATE.
func (s *postgresStore) Live(ctx context.Context, orgID uuid.UUID, email string) (*Invite, error) {
	if _, ok := db.CurrentTx(ctx); !ok {
		return nil, errLockOutsideTx
	}
	t := s.invites
	return s.one(ctx, "Live", postgres.SELECT(t.AllColumns).FROM(t).
		WHERE(t.OrgID.EQ(postgres.UUID(orgID)).AND(t.Email.EQ(postgres.String(email))).
			AND(t.AcceptedAt.IS_NULL()).AND(t.RevokedAt.IS_NULL())).
		FOR(postgres.UPDATE()))
}

// Lock returns the invite id, locked FOR UPDATE.
func (s *postgresStore) Lock(ctx context.Context, id uuid.UUID) (*Invite, error) {
	if _, ok := db.CurrentTx(ctx); !ok {
		return nil, errLockOutsideTx
	}
	t := s.invites
	return s.one(ctx, "Lock", postgres.SELECT(t.AllColumns).FROM(t).WHERE(t.ID.EQ(postgres.UUID(id))).FOR(postgres.UPDATE()))
}

// ByID returns the invite id.
func (s *postgresStore) ByID(ctx context.Context, id uuid.UUID) (*Invite, error) {
	t := s.invites
	return s.one(ctx, "ByID", postgres.SELECT(t.AllColumns).FROM(t).WHERE(t.ID.EQ(postgres.UUID(id))))
}

// ByTokenHash returns the invite whose token hashes to hash through a definer, before any tenant scope exists.
func (s *postgresStore) ByTokenHash(ctx context.Context, hash string) (*Invite, error) {
	// SECURITY: the definer never returns the hash, so TokenHash is empty; never Save it, reload it by id in a scoped unit of work.
	return s.one(ctx, "ByTokenHash", postgres.RawStatement(s.byTokenHash, postgres.RawArgs{"#hash": hash}))
}

// ByPublicID returns the invite with publicID in the tenant scope on ctx.
func (s *postgresStore) ByPublicID(ctx context.Context, publicID string) (*Invite, error) {
	t := s.invites
	return s.one(ctx, "ByPublicID", postgres.SELECT(t.AllColumns).FROM(t).WHERE(t.PublicID.EQ(postgres.String(publicID))))
}

// ResolveByPublicID returns the invite with publicID through a definer, before any tenant scope exists.
func (s *postgresStore) ResolveByPublicID(ctx context.Context, publicID string) (*Invite, error) {
	// SECURITY: the definer never returns the hash, so TokenHash is empty; never Save it, reload it by id in a scoped unit of work.
	return s.one(ctx, "ResolveByPublicID", postgres.RawStatement(s.byPublicID, postgres.RawArgs{"#publicID": publicID}))
}

// CountLive counts orgID's pending non-draft invites unexpired at now, other than the one for exceptEmail.
func (s *postgresStore) CountLive(ctx context.Context, orgID uuid.UUID, exceptEmail string, now time.Time) (int64, error) {
	t := s.invites
	stmt := postgres.SELECT(postgres.COUNT(postgres.STAR).AS("count")).FROM(t).
		WHERE(t.OrgID.EQ(postgres.UUID(orgID)).AND(t.AcceptedAt.IS_NULL()).AND(t.RevokedAt.IS_NULL()).
			AND(t.Draft.IS_FALSE()).AND(t.ExpiresAt.GT(postgres.TimestampzT(now.UTC()))).
			AND(t.Email.NOT_EQ(postgres.String(exceptEmail))))
	var res struct {
		Count int64 `alias:"count"`
	}
	if err := db.ReadPrimary(ctx, s.pool, func(q qrm.DB) error { return stmt.QueryContext(ctx, q, &res) }); err != nil {
		return 0, fmt.Errorf("invite.postgres: CountLive: %w", err)
	}
	return res.Count, nil
}

// ListLive returns orgID's live invites and drafts with the inviter's name, or their email when the name is empty.
func (s *postgresStore) ListLive(ctx context.Context, orgID uuid.UUID) ([]*Invite, error) {
	t, u, r := s.invites, s.users, s.roles
	stmt := postgres.SELECT(t.AllColumns, u.Name, u.Email, r.PublicID).
		FROM(t.LEFT_JOIN(u, u.ID.EQ(t.InvitedBy)).LEFT_JOIN(r, r.OrgID.EQ(t.OrgID).AND(r.ID.EQ(t.RoleID)))).
		WHERE(t.OrgID.EQ(postgres.UUID(orgID)).AND(t.AcceptedAt.IS_NULL()).AND(t.RevokedAt.IS_NULL())).
		ORDER_BY(t.CreatedAt.ASC(), t.Email.ASC())
	var rows []listedRow
	if err := db.ReadPrimary(ctx, s.pool, func(q qrm.DB) error { return stmt.QueryContext(ctx, q, &rows) }); err != nil && !db.IsNoRows(err) {
		return nil, fmt.Errorf("invite.postgres: ListLive: %w", err)
	}
	out := make([]*Invite, 0, len(rows))
	for i := range rows {
		inv := rows[i].Invite.toInvite()
		inv.InviterName, inv.RolePublicID = rows[i].InviterName.String, rows[i].RolePublicID.String
		if inv.InviterName == "" {
			inv.InviterName = rows[i].InviterEmail.String
		}
		out = append(out, inv)
	}
	return out, nil
}

type pendingRow struct {
	PublicID    string    `alias:"pending.public_id"`
	OrgPublicID string    `alias:"pending.org_public_id"`
	OrgName     string    `alias:"pending.org_name"`
	Role        string    `alias:"pending.role"`
	RoleName    string    `alias:"pending.role_name"`
	InviterName string    `alias:"pending.inviter_name"`
	ExpiresAt   time.Time `alias:"pending.expires_at"`
	CreatedAt   time.Time `alias:"pending.created_at"`
}

// ListPendingForEmail returns the live invites addressed to email in every org through a definer, before any tenant scope exists.
func (s *postgresStore) ListPendingForEmail(ctx context.Context, email string) ([]Pending, error) {
	stmt := postgres.RawStatement(s.pendingForEmail, postgres.RawArgs{"#email": email})
	var rows []pendingRow
	if err := db.ReadPrimary(ctx, s.pool, func(q qrm.DB) error { return stmt.QueryContext(ctx, q, &rows) }); err != nil && !db.IsNoRows(err) {
		return nil, fmt.Errorf("invite.postgres: ListPendingForEmail: %w", err)
	}
	out := make([]Pending, 0, len(rows))
	for _, r := range rows {
		out = append(out, Pending{
			PublicID: r.PublicID, OrgPublicID: r.OrgPublicID, OrgName: r.OrgName, Role: member.Role(r.Role), RoleName: r.RoleName,
			InviterName: r.InviterName, ExpiresAt: r.ExpiresAt.UTC(), CreatedAt: r.CreatedAt.UTC(),
		})
	}
	return out, nil
}

func (s *postgresStore) one(ctx context.Context, op string, stmt postgres.Statement) (*Invite, error) {
	var row inviteRow
	if err := db.ReadPrimary(ctx, s.pool, func(q qrm.DB) error { return stmt.QueryContext(ctx, q, &row) }); err != nil {
		if db.IsNoRows(err) {
			return nil, &NotFoundError{}
		}
		return nil, fmt.Errorf("invite.postgres: %s: %w", op, err)
	}
	return row.toInvite(), nil
}
