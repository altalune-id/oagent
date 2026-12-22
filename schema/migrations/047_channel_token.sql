-- +goose Up
-- +goose StatementBegin

ALTER TABLE {{.Schema}}.{{.TablePrefix}}channel_connections
  ADD COLUMN credential_kind TEXT NOT NULL DEFAULT 'key',
  ADD COLUMN webhook_endpoint_id TEXT,
  ALTER COLUMN device_key_sealed DROP NOT NULL,
  DROP CONSTRAINT {{.TablePrefix}}channel_connections_status_check,
  ADD CONSTRAINT {{.TablePrefix}}channel_connections_status_check CHECK (status IN ('active', 'disabled', 'setup')),
  ADD CONSTRAINT {{.TablePrefix}}channel_connections_credential_kind_check CHECK (credential_kind IN ('key', 'token')),
  -- SECURITY: a key connection always holds a sealed key; a token connection never does.
  ADD CONSTRAINT {{.TablePrefix}}channel_connections_credential_shape CHECK ((credential_kind = 'key') = (device_key_sealed IS NOT NULL)),
  ADD CONSTRAINT {{.TablePrefix}}channel_connections_setup_shape CHECK (status <> 'setup' OR credential_kind = 'token'),
  ADD CONSTRAINT {{.TablePrefix}}channel_connections_webhook_endpoint_shape CHECK (webhook_endpoint_id IS NULL OR credential_kind = 'token'),
  ADD CONSTRAINT {{.TablePrefix}}channel_connections_webhook_endpoint_format CHECK (webhook_endpoint_id ~ '^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$');

-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin

-- NOTE: a token connection has no key the restored checks accept, so it is dropped.
DELETE FROM {{.Schema}}.{{.TablePrefix}}channel_connections WHERE credential_kind = 'token';
ALTER TABLE {{.Schema}}.{{.TablePrefix}}channel_connections
  DROP CONSTRAINT {{.TablePrefix}}channel_connections_webhook_endpoint_format,
  DROP CONSTRAINT {{.TablePrefix}}channel_connections_webhook_endpoint_shape,
  DROP CONSTRAINT {{.TablePrefix}}channel_connections_setup_shape,
  DROP CONSTRAINT {{.TablePrefix}}channel_connections_credential_shape,
  DROP CONSTRAINT {{.TablePrefix}}channel_connections_credential_kind_check,
  DROP CONSTRAINT {{.TablePrefix}}channel_connections_status_check,
  ADD CONSTRAINT {{.TablePrefix}}channel_connections_status_check CHECK (status IN ('active', 'disabled')),
  ALTER COLUMN device_key_sealed SET NOT NULL,
  DROP COLUMN webhook_endpoint_id,
  DROP COLUMN credential_kind;

-- +goose StatementEnd
