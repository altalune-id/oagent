-- +goose NO TRANSACTION

-- NOTE: each block is its own implicit transaction: it locks one table, and its SET LOCAL ends with it.
-- +goose Up

-- +goose StatementBegin
SET LOCAL lock_timeout = '5s';
CREATE INDEX IF NOT EXISTS {{.TablePrefix}}messages_run_idx ON {{.Schema}}.{{.TablePrefix}}messages (run_id)
  WHERE run_id IS NOT NULL;
-- +goose StatementEnd

-- +goose StatementBegin
SET LOCAL lock_timeout = '5s';
CREATE INDEX IF NOT EXISTS {{.TablePrefix}}messages_speaker_idx ON {{.Schema}}.{{.TablePrefix}}messages (speaker_id)
  WHERE speaker_id IS NOT NULL;
-- +goose StatementEnd

-- +goose StatementBegin
SET LOCAL lock_timeout = '5s';
CREATE INDEX IF NOT EXISTS {{.TablePrefix}}threads_actor_idx ON {{.Schema}}.{{.TablePrefix}}threads (actor_end_user_id)
  WHERE actor_end_user_id IS NOT NULL;
-- +goose StatementEnd

-- +goose StatementBegin
SET LOCAL lock_timeout = '5s';
CREATE INDEX IF NOT EXISTS {{.TablePrefix}}end_user_identities_end_user_idx ON {{.Schema}}.{{.TablePrefix}}end_user_identities (end_user_id);
-- +goose StatementEnd

-- +goose StatementBegin
SET LOCAL lock_timeout = '5s';
CREATE INDEX IF NOT EXISTS {{.TablePrefix}}approvals_requester_idx ON {{.Schema}}.{{.TablePrefix}}approvals (requester_end_user_id)
  WHERE requester_end_user_id IS NOT NULL;
-- +goose StatementEnd

-- +goose Down

-- +goose StatementBegin
SET LOCAL lock_timeout = '5s';
DROP INDEX IF EXISTS {{.Schema}}.{{.TablePrefix}}approvals_requester_idx;
-- +goose StatementEnd

-- +goose StatementBegin
SET LOCAL lock_timeout = '5s';
DROP INDEX IF EXISTS {{.Schema}}.{{.TablePrefix}}end_user_identities_end_user_idx;
-- +goose StatementEnd

-- +goose StatementBegin
SET LOCAL lock_timeout = '5s';
DROP INDEX IF EXISTS {{.Schema}}.{{.TablePrefix}}threads_actor_idx;
-- +goose StatementEnd

-- +goose StatementBegin
SET LOCAL lock_timeout = '5s';
DROP INDEX IF EXISTS {{.Schema}}.{{.TablePrefix}}messages_speaker_idx;
-- +goose StatementEnd

-- +goose StatementBegin
SET LOCAL lock_timeout = '5s';
DROP INDEX IF EXISTS {{.Schema}}.{{.TablePrefix}}messages_run_idx;
-- +goose StatementEnd
