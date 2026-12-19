-- +goose Up
-- +goose StatementBegin

ALTER TABLE {{.Schema}}.{{.TablePrefix}}users
  ADD COLUMN last_sign_in_at TIMESTAMPTZ,
  ADD COLUMN suspended_at TIMESTAMPTZ;

-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin

ALTER TABLE {{.Schema}}.{{.TablePrefix}}users
  DROP COLUMN IF EXISTS suspended_at,
  DROP COLUMN IF EXISTS last_sign_in_at;

-- +goose StatementEnd
