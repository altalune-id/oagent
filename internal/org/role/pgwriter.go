package role

import (
	"context"
	"database/sql"
	"fmt"
	"time"

	"github.com/go-jet/jet/v2/postgres"
	"github.com/go-jet/jet/v2/qrm"
	"github.com/google/uuid"

	"altalune.id/oagent/internal/kernel/db"
)

// Save inserts r.
func (s *postgresStore) Save(ctx context.Context, r *Role) error {
	t := s.roles
	stmt := t.INSERT(t.ID, t.PublicID, t.OrgID, t.Name, t.Description, t.Permissions, t.CreatedAt, t.UpdatedAt).VALUES(
		r.ID, r.PublicID, r.OrgID, r.Name, r.Description, permissionsExpr(r.Permissions), r.CreatedAt.UTC(), r.UpdatedAt.UTC(),
	)
	err := db.Write(ctx, s.pool, func(q qrm.DB) error { _, err := stmt.ExecContext(ctx, q); return err })
	if db.IsUniqueViolation(err) {
		return &AlreadyExistsError{Name: r.Name}
	}
	if err != nil {
		return fmt.Errorf("role.postgres: Save: %w", err)
	}
	return nil
}

// Update writes r's name, description and permissions.
func (s *postgresStore) Update(ctx context.Context, r *Role) error {
	t := s.roles
	stmt := t.UPDATE().SET(
		t.Name.SET(postgres.String(r.Name)),
		t.Description.SET(postgres.String(r.Description)),
		t.Permissions.SET(permissionsExpr(r.Permissions)),
		t.UpdatedAt.SET(postgres.TimestampzT(r.UpdatedAt.UTC())),
	).WHERE(t.OrgID.EQ(postgres.UUID(r.OrgID)).AND(t.ID.EQ(postgres.UUID(r.ID))))
	err := s.execOne(ctx, "Update", stmt)
	if db.IsUniqueViolation(err) {
		return &AlreadyExistsError{Name: r.Name}
	}
	return err
}

// Delete removes orgID's role id with the used-up and expired invites naming it; the key refuses it while a member or live invite holds it.
func (s *postgresStore) Delete(ctx context.Context, orgID, id uuid.UUID) error {
	i := s.invites
	spent := i.DELETE().WHERE(i.OrgID.EQ(postgres.UUID(orgID)).AND(i.RoleID.EQ(postgres.UUID(id))).
		AND(i.AcceptedAt.IS_NOT_NULL().OR(i.RevokedAt.IS_NOT_NULL()).OR(i.ExpiresAt.LT_EQ(postgres.TimestampzT(time.Now().UTC())))))
	if err := db.Write(ctx, s.pool, func(q qrm.DB) error { _, err := spent.ExecContext(ctx, q); return err }); err != nil {
		return fmt.Errorf("role.postgres: Delete: %w", err)
	}
	t := s.roles
	err := s.execOne(ctx, "Delete", t.DELETE().WHERE(t.OrgID.EQ(postgres.UUID(orgID)).AND(t.ID.EQ(postgres.UUID(id)))))
	if db.IsForeignKeyViolation(err) {
		return &InUseError{}
	}
	return err
}

func (s *postgresStore) execOne(ctx context.Context, op string, stmt postgres.Statement) error {
	var res sql.Result
	err := db.Write(ctx, s.pool, func(q qrm.DB) (err error) {
		res, err = stmt.ExecContext(ctx, q)
		return err
	})
	if err != nil {
		return fmt.Errorf("role.postgres: %s: %w", op, err)
	}
	n, err := res.RowsAffected()
	if err != nil {
		return fmt.Errorf("role.postgres: %s: %w", op, err)
	}
	if n == 0 {
		return &NotFoundError{}
	}
	return nil
}
