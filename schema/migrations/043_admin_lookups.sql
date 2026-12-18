-- +goose Up
-- +goose StatementBegin

-- SECURITY: lists every org with public columns only, for staff in the admin portal, across every tenant.
CREATE FUNCTION {{.Schema}}.{{.TablePrefix}}admin_list_orgs()
RETURNS TABLE (
  public_id      text,
  slug           text,
  name           text,
  plan           text,
  is_system      boolean,
  created_at     timestamptz,
  member_count   bigint,
  project_count  bigint,
  last_active_at timestamptz
)
LANGUAGE sql STABLE
SECURITY DEFINER
SET search_path = {{.Schema}}, pg_catalog, pg_temp
AS $$
  SELECT o.public_id, o.slug, o.name, o.plan, o.is_system, o.created_at,
    (SELECT count(*) FROM {{.Schema}}.{{.TablePrefix}}memberships m WHERE m.org_id = o.id),
    (SELECT count(*) FROM {{.Schema}}.{{.TablePrefix}}projects p WHERE p.org_id = o.id),
    (SELECT max(u.last_sign_in_at) FROM {{.Schema}}.{{.TablePrefix}}memberships m
       JOIN {{.Schema}}.{{.TablePrefix}}users u ON u.id = m.user_id WHERE m.org_id = o.id)
  FROM {{.Schema}}.{{.TablePrefix}}orgs o
  ORDER BY o.created_at, o.public_id;
$$;

REVOKE ALL ON FUNCTION {{.Schema}}.{{.TablePrefix}}admin_list_orgs() FROM PUBLIC;

-- SECURITY: lists every user with public columns only (never a hash or an identity link), for staff in the admin portal.
CREATE FUNCTION {{.Schema}}.{{.TablePrefix}}admin_list_users()
RETURNS TABLE (
  public_id       text,
  email           text,
  name            text,
  created_at      timestamptz,
  last_sign_in_at timestamptz,
  suspended_at    timestamptz,
  org_count       bigint,
  staff           boolean
)
LANGUAGE sql STABLE
SECURITY DEFINER
SET search_path = {{.Schema}}, pg_catalog, pg_temp
AS $$
  SELECT u.public_id, u.email, u.name, u.created_at, u.last_sign_in_at, u.suspended_at,
    (SELECT count(*) FROM {{.Schema}}.{{.TablePrefix}}memberships m WHERE m.user_id = u.id),
    EXISTS (SELECT 1 FROM {{.Schema}}.{{.TablePrefix}}memberships m
      JOIN {{.Schema}}.{{.TablePrefix}}orgs o ON o.id = m.org_id
      WHERE m.user_id = u.id AND o.is_system AND m.role IN ('owner', 'admin'))
  FROM {{.Schema}}.{{.TablePrefix}}users u
  ORDER BY u.created_at, u.public_id;
$$;

REVOKE ALL ON FUNCTION {{.Schema}}.{{.TablePrefix}}admin_list_users() FROM PUBLIC;

-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin

DROP FUNCTION IF EXISTS {{.Schema}}.{{.TablePrefix}}admin_list_users();
DROP FUNCTION IF EXISTS {{.Schema}}.{{.TablePrefix}}admin_list_orgs();

-- +goose StatementEnd
