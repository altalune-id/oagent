package audit

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/go-jet/jet/v2/postgres"
	"github.com/go-jet/jet/v2/qrm"
	"github.com/google/uuid"

	"altalune.id/oagent/internal/kernel/db"
	"altalune.id/oagent/internal/kernel/session"
	"altalune.id/oagent/internal/kernel/tenant"
	"altalune.id/oagent/nanoid"
	"altalune.id/oagent/reqid"
	"altalune.id/oagent/schema/entity"
)

// Writer appends audit rows and pages them back.
type Writer struct {
	pool   db.Pool
	prefix string
	table  *entity.AuditEvents
	now    func() time.Time
}

// NewWriter builds a Writer over pool.
func NewWriter(pool db.Pool, schema, tablePrefix string) *Writer {
	if schema == "" {
		schema = "public"
	}
	return &Writer{pool: pool, prefix: schema + "." + tablePrefix, table: entity.NewAuditEvents(schema, tablePrefix), now: time.Now}
}

// Record appends e in the caller's unit of work: *NoUnitOfWorkError without one, db.ErrTenantMismatch when it is scoped to another org.
func (w *Writer) Record(ctx context.Context, e Event) error {
	if _, ok := db.CurrentTx(ctx); !ok {
		return &NoUnitOfWorkError{Action: e.Action}
	}
	if org := tenant.Peek(ctx).OrgID; org != uuid.Nil && org != e.OrgID {
		return db.ErrTenantMismatch
	}
	publicID, err := nanoid.New(21)
	if err != nil {
		return fmt.Errorf("audit: public id: %w", err)
	}
	detail, err := json.Marshal(nonNil(e.Detail))
	if err != nil {
		return fmt.Errorf("audit: detail: %w", err)
	}
	kind, actorID, email := actorOf(session.PrincipalFrom(ctx))
	t := w.table
	stmt := t.INSERT(t.AllColumns).VALUES(
		postgres.UUID(uuid.New()), postgres.String(publicID), postgres.UUID(e.OrgID), nullUUID(e.ProjectID),
		postgres.String(string(kind)), nullUUID(actorID), postgres.String(email), postgres.String(e.Action),
		postgres.String(e.TargetKind), postgres.String(e.TargetID), postgres.String(e.Reason), postgres.String(reqid.FromContext(ctx)),
		postgres.StringExp(postgres.CAST(postgres.String(string(detail))).AS("jsonb")),
		postgres.TimestampzT(w.now().UTC().Truncate(time.Microsecond)),
	)
	return db.InTx(tenant.WithOrg(ctx, e.OrgID), w.pool, func(tx *sql.Tx) error {
		if _, err := stmt.ExecContext(ctx, tx); err != nil {
			return fmt.Errorf("audit: record %s: %w", e.Action, err)
		}
		return nil
	})
}

// List returns up to limit of orgID's entries after the cursor, newest first, and the cursor of the next page, zero on the last.
func (w *Writer) List(ctx context.Context, orgID uuid.UUID, after Cursor, limit int) ([]Entry, Cursor, error) {
	limit = max(limit, 1)
	q := `SELECT a.public_id, a.org_id, a.project_id, COALESCE(p.public_id, ''), a.actor_kind, a.actor_id,
		COALESCE(u.public_id, k.secret_hint, ''), a.actor_email, a.action, a.target_kind, a.target_id, a.reason, a.request_id,
		a.detail, a.occurred_at
		FROM ` + w.prefix + `audit_events a
		LEFT JOIN ` + w.prefix + `projects p ON p.id = a.project_id
		LEFT JOIN ` + w.prefix + `users u ON a.actor_kind IN ('user', 'staff') AND u.id = a.actor_id
		LEFT JOIN ` + w.prefix + `api_keys k ON a.actor_kind = 'api_key' AND k.id = a.actor_id
		WHERE a.org_id = $1 AND ($2::timestamptz IS NULL OR (a.occurred_at, a.public_id) < ($2, $3))
		ORDER BY a.occurred_at DESC, a.public_id DESC
		LIMIT $4`
	var at *time.Time
	if !after.At.IsZero() {
		at = &after.At
	}
	var out []Entry
	err := db.Read(tenant.WithOrg(ctx, orgID), w.pool, func(qdb qrm.DB) error {
		rows, err := qdb.QueryContext(ctx, q, orgID, at, after.PublicID, limit+1)
		if err != nil {
			return err
		}
		for rows.Next() {
			e, err := scanEntry(rows)
			if err != nil {
				return errors.Join(err, rows.Close())
			}
			out = append(out, e)
		}
		return errors.Join(rows.Err(), rows.Close())
	})
	if err != nil {
		return nil, Cursor{}, fmt.Errorf("audit: list: %w", err)
	}
	if len(out) <= limit {
		return out, Cursor{}, nil
	}
	out = out[:limit]
	last := out[limit-1]
	return out, Cursor{At: last.OccurredAt, PublicID: last.PublicID}, nil
}

func scanEntry(rows *sql.Rows) (Entry, error) {
	var (
		e                  Entry
		projectID, actorID uuid.NullUUID
		kind               string
		detail             []byte
	)
	if err := rows.Scan(&e.PublicID, &e.OrgID, &projectID, &e.ProjectPublicID, &kind, &actorID, &e.ActorPublicID, &e.ActorEmail,
		&e.Action, &e.TargetKind, &e.TargetID, &e.Reason, &e.RequestID, &detail, &e.OccurredAt); err != nil {
		return Entry{}, err
	}
	e.ProjectID, e.ActorID, e.ActorKind, e.OccurredAt = projectID.UUID, actorID.UUID, ActorKind(kind), e.OccurredAt.UTC()
	if err := json.Unmarshal(detail, &e.Detail); err != nil {
		return Entry{}, fmt.Errorf("detail: %w", err)
	}
	return e, nil
}

func nullUUID(id uuid.UUID) postgres.StringExpression {
	if id == uuid.Nil {
		return entity.NullUUID()
	}
	return postgres.UUID(id)
}

func nonNil(m map[string]string) map[string]string {
	if m == nil {
		return map[string]string{}
	}
	return m
}
