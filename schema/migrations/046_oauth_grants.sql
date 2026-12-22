-- +goose Up
-- +goose StatementBegin

ALTER TABLE {{.Schema}}.{{.TablePrefix}}mcp_servers
  ADD COLUMN catalog_id TEXT,
  DROP CONSTRAINT {{.TablePrefix}}mcp_servers_auth_kind_check,
  ADD CONSTRAINT {{.TablePrefix}}mcp_servers_auth_kind_check CHECK (auth_kind IN ('none', 'bearer', 'header', 'oauth')),
  DROP CONSTRAINT {{.TablePrefix}}mcp_servers_auth_sealed_shape,
  ADD CONSTRAINT {{.TablePrefix}}mcp_servers_auth_sealed_shape CHECK ((auth_kind IN ('none', 'oauth')) = (auth_sealed IS NULL)),
  ADD CONSTRAINT {{.TablePrefix}}mcp_servers_catalog_shape CHECK ((auth_kind = 'oauth') = (catalog_id IS NOT NULL)),
  ADD CONSTRAINT {{.TablePrefix}}mcp_servers_catalog_id_format CHECK (catalog_id ~ '^[a-z0-9][a-z0-9-]{0,31}$');

CREATE UNIQUE INDEX {{.TablePrefix}}mcp_servers_project_catalog_key
  ON {{.Schema}}.{{.TablePrefix}}mcp_servers (project_id, catalog_id)
  WHERE catalog_id IS NOT NULL;

CREATE TABLE {{.Schema}}.{{.TablePrefix}}oauth_grants (
  id                UUID PRIMARY KEY,
  org_id            UUID NOT NULL,
  project_id        UUID NOT NULL,
  target_kind       TEXT NOT NULL,
  target_id         UUID NOT NULL,
  issuer            TEXT NOT NULL,
  resource          TEXT NOT NULL,
  client_id         TEXT NOT NULL,
  scopes            TEXT NOT NULL,
  permission        TEXT NOT NULL,
  subject           TEXT NOT NULL,
  email             TEXT NOT NULL DEFAULT '',
  -- SECURITY: sealed with an AAD bound to the org and the grant row.
  refresh_sealed    BYTEA,
  access_sealed     BYTEA,
  access_expires_at TIMESTAMPTZ,
  status            TEXT NOT NULL,
  last_error        TEXT,
  connected_by      UUID NOT NULL,
  created_at        TIMESTAMPTZ NOT NULL,
  updated_at        TIMESTAMPTZ NOT NULL,
  CONSTRAINT {{.TablePrefix}}oauth_grants_target_kind_check CHECK (target_kind IN ('mcp_server', 'channel_connection')),
  CONSTRAINT {{.TablePrefix}}oauth_grants_status_check CHECK (status IN ('ok', 'reconnect_needed')),
  CONSTRAINT {{.TablePrefix}}oauth_grants_tokens_shape CHECK ((status = 'ok') = (refresh_sealed IS NOT NULL)),
  CONSTRAINT {{.TablePrefix}}oauth_grants_access_shape CHECK (status = 'ok' OR (access_sealed IS NULL AND access_expires_at IS NULL)),
  CONSTRAINT {{.TablePrefix}}oauth_grants_last_error_shape CHECK ((status = 'ok') = (last_error IS NULL)),
  CONSTRAINT {{.TablePrefix}}oauth_grants_last_error_check CHECK (last_error IN ('invalid_grant', 'disconnected', 'member_removed', 'permission_lost', 'url_changed', 'issuer_changed')),
  CONSTRAINT {{.TablePrefix}}oauth_grants_target_key UNIQUE (target_kind, target_id),
  CONSTRAINT {{.TablePrefix}}oauth_grants_org_project_fkey FOREIGN KEY (org_id, project_id)
    REFERENCES {{.Schema}}.{{.TablePrefix}}projects (org_id, id) ON DELETE CASCADE
);

CREATE INDEX {{.TablePrefix}}oauth_grants_org_connected_by_idx
  ON {{.Schema}}.{{.TablePrefix}}oauth_grants (org_id, connected_by)
  WHERE status = 'ok';

CREATE TABLE {{.Schema}}.{{.TablePrefix}}oauth_pending (
  id              UUID PRIMARY KEY,
  org_id          UUID NOT NULL,
  project_id      UUID NOT NULL,
  user_id         UUID NOT NULL REFERENCES {{.Schema}}.{{.TablePrefix}}users (id) ON DELETE CASCADE,
  -- SECURITY: sha256 of the console session id and of state; the raw values never touch the database.
  session_hash    BYTEA NOT NULL,
  state_hash      BYTEA NOT NULL,
  verifier_sealed BYTEA NOT NULL,
  nonce           TEXT NOT NULL,
  issuer          TEXT NOT NULL,
  client_id       TEXT NOT NULL,
  resource        TEXT NOT NULL,
  scopes          TEXT NOT NULL,
  permission      TEXT NOT NULL,
  target_kind     TEXT NOT NULL,
  target_ref      TEXT NOT NULL,
  return_path     TEXT NOT NULL,
  expires_at      TIMESTAMPTZ NOT NULL,
  created_at      TIMESTAMPTZ NOT NULL,
  CONSTRAINT {{.TablePrefix}}oauth_pending_state_hash_key UNIQUE (state_hash),
  CONSTRAINT {{.TablePrefix}}oauth_pending_hash_length CHECK (length(session_hash) = 32 AND length(state_hash) = 32),
  CONSTRAINT {{.TablePrefix}}oauth_pending_target_kind_check CHECK (target_kind IN ('mcp_server', 'channel_connection')),
  CONSTRAINT {{.TablePrefix}}oauth_pending_target_ref_length CHECK (length(target_ref) BETWEEN 1 AND 64),
  CONSTRAINT {{.TablePrefix}}oauth_pending_return_path_shape CHECK (return_path LIKE '/%' AND return_path NOT LIKE '//%'),
  CONSTRAINT {{.TablePrefix}}oauth_pending_org_project_fkey FOREIGN KEY (org_id, project_id)
    REFERENCES {{.Schema}}.{{.TablePrefix}}projects (org_id, id) ON DELETE CASCADE
);

CREATE INDEX {{.TablePrefix}}oauth_pending_org_expires_idx
  ON {{.Schema}}.{{.TablePrefix}}oauth_pending (org_id, expires_at);

ALTER TABLE {{.Schema}}.{{.TablePrefix}}oauth_grants ENABLE ROW LEVEL SECURITY;
ALTER TABLE {{.Schema}}.{{.TablePrefix}}oauth_grants FORCE ROW LEVEL SECURITY;
CREATE POLICY {{.TablePrefix}}oauth_grants_tenant ON {{.Schema}}.{{.TablePrefix}}oauth_grants
  FOR ALL
  USING (org_id = {{.Schema}}.{{.TablePrefix}}current_org_id())
  WITH CHECK (org_id = {{.Schema}}.{{.TablePrefix}}current_org_id());

ALTER TABLE {{.Schema}}.{{.TablePrefix}}oauth_pending ENABLE ROW LEVEL SECURITY;
ALTER TABLE {{.Schema}}.{{.TablePrefix}}oauth_pending FORCE ROW LEVEL SECURITY;
CREATE POLICY {{.TablePrefix}}oauth_pending_tenant ON {{.Schema}}.{{.TablePrefix}}oauth_pending
  FOR ALL
  USING (org_id = {{.Schema}}.{{.TablePrefix}}current_org_id())
  WITH CHECK (org_id = {{.Schema}}.{{.TablePrefix}}current_org_id());

-- SECURITY: the callback has no org until it finds its pending row; this returns only the ids and the console path to read it under RLS.
CREATE FUNCTION {{.Schema}}.{{.TablePrefix}}resolve_oauth_pending_by_state(p_state_hash bytea)
RETURNS TABLE (id uuid, org_id uuid, return_path text)
LANGUAGE sql STABLE
SECURITY DEFINER
SET search_path = {{.Schema}}, pg_catalog, pg_temp
AS $$
  SELECT p.id, p.org_id, p.return_path
  FROM {{.Schema}}.{{.TablePrefix}}oauth_pending p
  WHERE p.state_hash = p_state_hash
  LIMIT 1;
$$;

REVOKE ALL ON FUNCTION {{.Schema}}.{{.TablePrefix}}resolve_oauth_pending_by_state(bytea) FROM PUBLIC;

-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin

DROP FUNCTION IF EXISTS {{.Schema}}.{{.TablePrefix}}resolve_oauth_pending_by_state(bytea);
DROP TABLE IF EXISTS {{.Schema}}.{{.TablePrefix}}oauth_pending;
DROP TABLE IF EXISTS {{.Schema}}.{{.TablePrefix}}oauth_grants;
-- NOTE: an OAuth server has no credential the restored checks accept, so it is dropped.
DELETE FROM {{.Schema}}.{{.TablePrefix}}mcp_servers WHERE auth_kind = 'oauth';
DROP INDEX IF EXISTS {{.Schema}}.{{.TablePrefix}}mcp_servers_project_catalog_key;
ALTER TABLE {{.Schema}}.{{.TablePrefix}}mcp_servers
  DROP CONSTRAINT {{.TablePrefix}}mcp_servers_catalog_id_format,
  DROP CONSTRAINT {{.TablePrefix}}mcp_servers_catalog_shape,
  DROP CONSTRAINT {{.TablePrefix}}mcp_servers_auth_sealed_shape,
  ADD CONSTRAINT {{.TablePrefix}}mcp_servers_auth_sealed_shape CHECK ((auth_kind = 'none') = (auth_sealed IS NULL)),
  DROP CONSTRAINT {{.TablePrefix}}mcp_servers_auth_kind_check,
  ADD CONSTRAINT {{.TablePrefix}}mcp_servers_auth_kind_check CHECK (auth_kind IN ('none', 'bearer', 'header')),
  DROP COLUMN catalog_id;

-- +goose StatementEnd
