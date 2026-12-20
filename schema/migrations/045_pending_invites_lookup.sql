-- +goose Up
-- +goose StatementBegin

-- SECURITY: lists the live invites addressed to one email in every org, for the signed-in person that email belongs to; public columns only, never the token hash.
CREATE FUNCTION {{.Schema}}.{{.TablePrefix}}list_pending_invites_for_email(p_email text)
RETURNS TABLE (public_id text, org_public_id text, org_name text, role text, role_name text, inviter_name text, expires_at timestamptz, created_at timestamptz)
LANGUAGE sql STABLE
SECURITY DEFINER
SET search_path = {{.Schema}}, pg_catalog, pg_temp
AS $$
  SELECT i.public_id, o.public_id, o.name, i.role, COALESCE(r.name, ''),
         COALESCE(NULLIF(btrim(u.name), ''), u.email, ''), i.expires_at, i.created_at
  FROM {{.Schema}}.{{.TablePrefix}}invites i
  JOIN {{.Schema}}.{{.TablePrefix}}orgs o ON o.id = i.org_id
  LEFT JOIN {{.Schema}}.{{.TablePrefix}}roles r ON r.org_id = i.org_id AND r.id = i.role_id
  LEFT JOIN {{.Schema}}.{{.TablePrefix}}users u ON u.id = i.invited_by
  WHERE i.email = lower(btrim(p_email))
    AND NOT i.draft AND i.accepted_at IS NULL AND i.revoked_at IS NULL AND i.expires_at > now()
  ORDER BY i.created_at, i.public_id;
$$;

REVOKE ALL ON FUNCTION {{.Schema}}.{{.TablePrefix}}list_pending_invites_for_email(text) FROM PUBLIC;

-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin

DROP FUNCTION IF EXISTS {{.Schema}}.{{.TablePrefix}}list_pending_invites_for_email(text);

-- +goose StatementEnd
