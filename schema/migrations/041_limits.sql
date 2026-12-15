-- +goose Up
-- +goose StatementBegin

ALTER TABLE {{.Schema}}.{{.TablePrefix}}orgs ADD COLUMN plan TEXT NOT NULL DEFAULT 'first';

CREATE TABLE {{.Schema}}.{{.TablePrefix}}plan_limits (
  plan        TEXT NOT NULL,
  key         TEXT NOT NULL,
  value       BIGINT CHECK (value IS NULL OR value >= 0),
  updated_at  TIMESTAMPTZ NOT NULL,
  updated_by  UUID,
  PRIMARY KEY (plan, key)
);

CREATE TABLE {{.Schema}}.{{.TablePrefix}}limit_overrides (
  subject_kind  TEXT NOT NULL CHECK (subject_kind IN ('user','org','project')),
  subject_id    UUID NOT NULL,
  key           TEXT NOT NULL,
  value         BIGINT CHECK (value IS NULL OR value >= 0),
  updated_at    TIMESTAMPTZ NOT NULL,
  updated_by    UUID,
  PRIMARY KEY (subject_kind, subject_id, key)
);

-- SECURITY: counts the orgs a user created across every tenant, so the org-creation limit holds before any scope exists.
CREATE FUNCTION {{.Schema}}.{{.TablePrefix}}count_orgs_created_by(p_user uuid)
RETURNS bigint
LANGUAGE sql STABLE
SECURITY DEFINER
SET search_path = {{.Schema}}, pg_catalog, pg_temp
AS $$
  SELECT count(*) FROM {{.Schema}}.{{.TablePrefix}}orgs o WHERE o.created_by = p_user AND NOT o.is_system;
$$;

REVOKE ALL ON FUNCTION {{.Schema}}.{{.TablePrefix}}count_orgs_created_by(uuid) FROM PUBLIC;

-- SECURITY: reads every org a user belongs to, whatever the transaction's user scope, so a join counts the user's orgs and sees whether they are staff.
CREATE FUNCTION {{.Schema}}.{{.TablePrefix}}list_memberships_of_user(p_user uuid)
RETURNS TABLE (org_id uuid, role text)
LANGUAGE sql STABLE
SECURITY DEFINER
SET search_path = {{.Schema}}, pg_catalog, pg_temp
AS $$
  SELECT m.org_id, m.role FROM {{.Schema}}.{{.TablePrefix}}memberships m WHERE m.user_id = p_user;
$$;

REVOKE ALL ON FUNCTION {{.Schema}}.{{.TablePrefix}}list_memberships_of_user(uuid) FROM PUBLIC;

-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin

DROP FUNCTION IF EXISTS {{.Schema}}.{{.TablePrefix}}list_memberships_of_user(uuid);
DROP FUNCTION IF EXISTS {{.Schema}}.{{.TablePrefix}}count_orgs_created_by(uuid);
DROP TABLE IF EXISTS {{.Schema}}.{{.TablePrefix}}limit_overrides;
DROP TABLE IF EXISTS {{.Schema}}.{{.TablePrefix}}plan_limits;
ALTER TABLE {{.Schema}}.{{.TablePrefix}}orgs DROP COLUMN IF EXISTS plan;

-- +goose StatementEnd
