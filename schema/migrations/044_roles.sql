-- +goose Up
-- +goose StatementBegin

CREATE TABLE {{.Schema}}.{{.TablePrefix}}roles (
  id          UUID PRIMARY KEY,
  public_id   TEXT NOT NULL UNIQUE,
  org_id      UUID NOT NULL REFERENCES {{.Schema}}.{{.TablePrefix}}orgs (id) ON DELETE CASCADE,
  name        TEXT NOT NULL,
  description TEXT NOT NULL DEFAULT '',
  permissions TEXT[] NOT NULL,
  created_at  TIMESTAMPTZ NOT NULL,
  updated_at  TIMESTAMPTZ NOT NULL,
  UNIQUE (org_id, id)
);

CREATE UNIQUE INDEX {{.TablePrefix}}roles_org_name_idx
  ON {{.Schema}}.{{.TablePrefix}}roles (org_id, lower(name));

ALTER TABLE {{.Schema}}.{{.TablePrefix}}roles ENABLE ROW LEVEL SECURITY;
ALTER TABLE {{.Schema}}.{{.TablePrefix}}roles FORCE ROW LEVEL SECURITY;
CREATE POLICY {{.TablePrefix}}roles_tenant ON {{.Schema}}.{{.TablePrefix}}roles
  FOR ALL
  USING (org_id = {{.Schema}}.{{.TablePrefix}}current_org_id())
  WITH CHECK (org_id = {{.Schema}}.{{.TablePrefix}}current_org_id());

ALTER TABLE {{.Schema}}.{{.TablePrefix}}memberships
  DROP CONSTRAINT {{.TablePrefix}}memberships_role_check,
  ADD COLUMN role_id UUID,
  ADD CONSTRAINT {{.TablePrefix}}memberships_role_check CHECK (role IN ('owner', 'admin', 'member', 'custom')),
  ADD CONSTRAINT {{.TablePrefix}}memberships_role_custom CHECK ((role = 'custom') = (role_id IS NOT NULL)),
  ADD CONSTRAINT {{.TablePrefix}}memberships_role_fk FOREIGN KEY (org_id, role_id)
    REFERENCES {{.Schema}}.{{.TablePrefix}}roles (org_id, id);

CREATE INDEX {{.TablePrefix}}memberships_role_idx
  ON {{.Schema}}.{{.TablePrefix}}memberships (org_id, role_id) WHERE role_id IS NOT NULL;

ALTER TABLE {{.Schema}}.{{.TablePrefix}}invites
  DROP CONSTRAINT {{.TablePrefix}}invites_role_check,
  ADD COLUMN role_id UUID,
  ADD CONSTRAINT {{.TablePrefix}}invites_role_check CHECK (role IN ('owner', 'admin', 'member', 'custom')),
  ADD CONSTRAINT {{.TablePrefix}}invites_role_custom CHECK ((role = 'custom') = (role_id IS NOT NULL)),
  ADD CONSTRAINT {{.TablePrefix}}invites_role_fk FOREIGN KEY (org_id, role_id)
    REFERENCES {{.Schema}}.{{.TablePrefix}}roles (org_id, id);

CREATE INDEX {{.TablePrefix}}invites_role_idx
  ON {{.Schema}}.{{.TablePrefix}}invites (org_id, role_id) WHERE role_id IS NOT NULL;

DROP FUNCTION IF EXISTS {{.Schema}}.{{.TablePrefix}}resolve_invite_by_public_id(text);
DROP FUNCTION IF EXISTS {{.Schema}}.{{.TablePrefix}}resolve_invite_by_token_hash(text);

-- SECURITY: resolves an invite before any tenant scope exists; the row names the org. The hash only matches, it is never returned.
CREATE FUNCTION {{.Schema}}.{{.TablePrefix}}resolve_invite_by_token_hash(p_hash text)
RETURNS TABLE (id uuid, public_id text, org_id uuid, email text, role text, draft boolean, invited_by uuid, expires_at timestamptz, accepted_at timestamptz, accepted_by uuid, revoked_at timestamptz, created_at timestamptz, updated_at timestamptz, role_id uuid)
LANGUAGE sql STABLE
SECURITY DEFINER
SET search_path = {{.Schema}}, pg_catalog, pg_temp
AS $$
  SELECT i.id, i.public_id, i.org_id, i.email, i.role, i.draft, i.invited_by, i.expires_at, i.accepted_at, i.accepted_by, i.revoked_at, i.created_at, i.updated_at, i.role_id
  FROM {{.Schema}}.{{.TablePrefix}}invites i
  WHERE i.token_hash = p_hash
  LIMIT 1;
$$;

-- SECURITY: resolves an invite by its public id before any tenant scope exists; the row names the org.
CREATE FUNCTION {{.Schema}}.{{.TablePrefix}}resolve_invite_by_public_id(p_public_id text)
RETURNS TABLE (id uuid, public_id text, org_id uuid, email text, role text, draft boolean, invited_by uuid, expires_at timestamptz, accepted_at timestamptz, accepted_by uuid, revoked_at timestamptz, created_at timestamptz, updated_at timestamptz, role_id uuid)
LANGUAGE sql STABLE
SECURITY DEFINER
SET search_path = {{.Schema}}, pg_catalog, pg_temp
AS $$
  SELECT i.id, i.public_id, i.org_id, i.email, i.role, i.draft, i.invited_by, i.expires_at, i.accepted_at, i.accepted_by, i.revoked_at, i.created_at, i.updated_at, i.role_id
  FROM {{.Schema}}.{{.TablePrefix}}invites i
  WHERE i.public_id = p_public_id
  LIMIT 1;
$$;

REVOKE ALL ON FUNCTION {{.Schema}}.{{.TablePrefix}}resolve_invite_by_token_hash(text) FROM PUBLIC;
REVOKE ALL ON FUNCTION {{.Schema}}.{{.TablePrefix}}resolve_invite_by_public_id(text) FROM PUBLIC;

-- SECURITY: resolves a role by its public id before any tenant scope exists; the row names the org.
CREATE FUNCTION {{.Schema}}.{{.TablePrefix}}resolve_role_by_public_id(p_public_id text)
RETURNS TABLE (id uuid, org_id uuid)
LANGUAGE sql STABLE
SECURITY DEFINER
SET search_path = {{.Schema}}, pg_catalog, pg_temp
AS $$
  SELECT r.id, r.org_id FROM {{.Schema}}.{{.TablePrefix}}roles r WHERE r.public_id = p_public_id LIMIT 1;
$$;

REVOKE ALL ON FUNCTION {{.Schema}}.{{.TablePrefix}}resolve_role_by_public_id(text) FROM PUBLIC;

-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin

DROP FUNCTION IF EXISTS {{.Schema}}.{{.TablePrefix}}resolve_role_by_public_id(text);
DROP FUNCTION IF EXISTS {{.Schema}}.{{.TablePrefix}}resolve_invite_by_public_id(text);
DROP FUNCTION IF EXISTS {{.Schema}}.{{.TablePrefix}}resolve_invite_by_token_hash(text);

-- SECURITY: resolves an invite before any tenant scope exists; the row names the org. The hash only matches, it is never returned.
CREATE FUNCTION {{.Schema}}.{{.TablePrefix}}resolve_invite_by_token_hash(p_hash text)
RETURNS TABLE (id uuid, public_id text, org_id uuid, email text, role text, draft boolean, invited_by uuid, expires_at timestamptz, accepted_at timestamptz, accepted_by uuid, revoked_at timestamptz, created_at timestamptz, updated_at timestamptz)
LANGUAGE sql STABLE
SECURITY DEFINER
SET search_path = {{.Schema}}, pg_catalog, pg_temp
AS $$
  SELECT i.id, i.public_id, i.org_id, i.email, i.role, i.draft, i.invited_by, i.expires_at, i.accepted_at, i.accepted_by, i.revoked_at, i.created_at, i.updated_at
  FROM {{.Schema}}.{{.TablePrefix}}invites i
  WHERE i.token_hash = p_hash
  LIMIT 1;
$$;

-- SECURITY: resolves an invite by its public id before any tenant scope exists; the row names the org.
CREATE FUNCTION {{.Schema}}.{{.TablePrefix}}resolve_invite_by_public_id(p_public_id text)
RETURNS TABLE (id uuid, public_id text, org_id uuid, email text, role text, draft boolean, invited_by uuid, expires_at timestamptz, accepted_at timestamptz, accepted_by uuid, revoked_at timestamptz, created_at timestamptz, updated_at timestamptz)
LANGUAGE sql STABLE
SECURITY DEFINER
SET search_path = {{.Schema}}, pg_catalog, pg_temp
AS $$
  SELECT i.id, i.public_id, i.org_id, i.email, i.role, i.draft, i.invited_by, i.expires_at, i.accepted_at, i.accepted_by, i.revoked_at, i.created_at, i.updated_at
  FROM {{.Schema}}.{{.TablePrefix}}invites i
  WHERE i.public_id = p_public_id
  LIMIT 1;
$$;

REVOKE ALL ON FUNCTION {{.Schema}}.{{.TablePrefix}}resolve_invite_by_token_hash(text) FROM PUBLIC;
REVOKE ALL ON FUNCTION {{.Schema}}.{{.TablePrefix}}resolve_invite_by_public_id(text) FROM PUBLIC;

-- NOTE: custom-role members and invites cannot satisfy the restored check and are dropped.
DELETE FROM {{.Schema}}.{{.TablePrefix}}memberships WHERE role = 'custom';
DELETE FROM {{.Schema}}.{{.TablePrefix}}invites WHERE role = 'custom';

DROP INDEX IF EXISTS {{.Schema}}.{{.TablePrefix}}invites_role_idx;
ALTER TABLE {{.Schema}}.{{.TablePrefix}}invites
  DROP CONSTRAINT {{.TablePrefix}}invites_role_fk,
  DROP CONSTRAINT {{.TablePrefix}}invites_role_custom,
  DROP CONSTRAINT {{.TablePrefix}}invites_role_check,
  DROP COLUMN role_id,
  ADD CONSTRAINT {{.TablePrefix}}invites_role_check CHECK (role IN ('owner', 'admin', 'member'));

DROP INDEX IF EXISTS {{.Schema}}.{{.TablePrefix}}memberships_role_idx;
ALTER TABLE {{.Schema}}.{{.TablePrefix}}memberships
  DROP CONSTRAINT {{.TablePrefix}}memberships_role_fk,
  DROP CONSTRAINT {{.TablePrefix}}memberships_role_custom,
  DROP CONSTRAINT {{.TablePrefix}}memberships_role_check,
  DROP COLUMN role_id,
  ADD CONSTRAINT {{.TablePrefix}}memberships_role_check CHECK (role IN ('owner', 'admin', 'member'));

DROP TABLE IF EXISTS {{.Schema}}.{{.TablePrefix}}roles;

-- +goose StatementEnd
