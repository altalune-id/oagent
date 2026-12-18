package admin

import (
	"context"
	"database/sql"
	"fmt"
	"time"

	"github.com/go-jet/jet/v2/qrm"

	"altalune.id/oagent/internal/kernel/db"
)

type postgresDirectory struct {
	pool      db.Pool
	orgsStmt  string
	usersStmt string
}

// NewDirectory reads orgs and users through the admin_list_orgs and admin_list_users definers.
func NewDirectory(pool db.Pool, schema, tablePrefix string) Directory {
	if schema == "" {
		schema = "public"
	}
	fn := schema + "." + tablePrefix
	return &postgresDirectory{
		pool: pool,
		orgsStmt: `SELECT public_id, slug, name, plan, is_system, created_at, member_count, project_count, last_active_at
			FROM ` + fn + `admin_list_orgs()`,
		usersStmt: `SELECT public_id, email, name, created_at, last_sign_in_at, suspended_at, org_count, staff
			FROM ` + fn + `admin_list_users()`,
	}
}

func (d *postgresDirectory) ListOrgs(ctx context.Context) ([]OrgRow, error) {
	var out []OrgRow
	err := d.query(ctx, d.orgsStmt, func(rows *sql.Rows) error {
		var r OrgRow
		var last sql.NullTime
		if err := rows.Scan(&r.PublicID, &r.Slug, &r.Name, &r.Plan, &r.IsSystem, &r.CreatedAt, &r.Members, &r.Projects, &last); err != nil {
			return err
		}
		r.CreatedAt, r.LastActiveAt = r.CreatedAt.UTC(), utcPtr(last)
		out = append(out, r)
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("admin.postgres: ListOrgs: %w", err)
	}
	return out, nil
}

func (d *postgresDirectory) ListUsers(ctx context.Context) ([]UserRow, error) {
	var out []UserRow
	err := d.query(ctx, d.usersStmt, func(rows *sql.Rows) error {
		var r UserRow
		var signIn, suspended sql.NullTime
		if err := rows.Scan(&r.PublicID, &r.Email, &r.Name, &r.CreatedAt, &signIn, &suspended, &r.Orgs, &r.Staff); err != nil {
			return err
		}
		r.CreatedAt, r.LastSignInAt, r.SuspendedAt = r.CreatedAt.UTC(), utcPtr(signIn), utcPtr(suspended)
		out = append(out, r)
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("admin.postgres: ListUsers: %w", err)
	}
	return out, nil
}

func (d *postgresDirectory) query(ctx context.Context, stmt string, scan func(*sql.Rows) error) error {
	return db.ReadPrimary(ctx, d.pool, func(q qrm.DB) error {
		rows, err := q.QueryContext(ctx, stmt)
		if err != nil {
			return err
		}
		defer func() { _ = rows.Close() }()
		for rows.Next() {
			if err := scan(rows); err != nil {
				return err
			}
		}
		return rows.Err()
	})
}

func utcPtr(t sql.NullTime) *time.Time {
	if !t.Valid {
		return nil
	}
	v := t.Time.UTC()
	return &v
}
