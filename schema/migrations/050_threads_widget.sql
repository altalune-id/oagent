-- +goose Up
-- +goose StatementBegin

SET LOCAL lock_timeout = '5s';

ALTER TABLE {{.Schema}}.{{.TablePrefix}}threads
  ADD COLUMN widget_id UUID,
  ADD COLUMN visitor TEXT,
  DROP CONSTRAINT {{.TablePrefix}}threads_kind_check,
  ADD CONSTRAINT {{.TablePrefix}}threads_kind_check CHECK (kind IN ('dm', 'group', 'api', 'try', 'widget', 'openai')),
  ADD CONSTRAINT {{.TablePrefix}}threads_visitor_check CHECK (visitor IN ('anonymous', 'signed', 'oidc', 'preview')),
  ADD CONSTRAINT {{.TablePrefix}}threads_widget_visitor_shape CHECK ((kind = 'widget') = (visitor IS NOT NULL)),
  ADD CONSTRAINT {{.TablePrefix}}threads_widget_fkey FOREIGN KEY (org_id, project_id, widget_id)
    REFERENCES {{.Schema}}.{{.TablePrefix}}widgets (org_id, project_id, id) ON DELETE SET NULL (widget_id);

CREATE UNIQUE INDEX {{.TablePrefix}}threads_widget_actor_key_key ON {{.Schema}}.{{.TablePrefix}}threads (widget_id, actor_end_user_id, external_key)
  WHERE kind = 'widget';
CREATE INDEX {{.TablePrefix}}threads_prunable_idx ON {{.Schema}}.{{.TablePrefix}}threads (org_id, updated_at)
  WHERE kind = 'openai' OR visitor = 'anonymous';

-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin

SET LOCAL lock_timeout = '5s';

-- NOTE: Down drops every widget and openai thread, with its messages, runs, snapshot and approvals.
DELETE FROM {{.Schema}}.{{.TablePrefix}}threads WHERE kind IN ('widget', 'openai');
DROP INDEX IF EXISTS {{.Schema}}.{{.TablePrefix}}threads_prunable_idx;
DROP INDEX IF EXISTS {{.Schema}}.{{.TablePrefix}}threads_widget_actor_key_key;
ALTER TABLE {{.Schema}}.{{.TablePrefix}}threads
  DROP CONSTRAINT IF EXISTS {{.TablePrefix}}threads_widget_fkey,
  DROP CONSTRAINT IF EXISTS {{.TablePrefix}}threads_widget_visitor_shape,
  DROP CONSTRAINT IF EXISTS {{.TablePrefix}}threads_visitor_check,
  DROP CONSTRAINT IF EXISTS {{.TablePrefix}}threads_kind_check,
  ADD CONSTRAINT {{.TablePrefix}}threads_kind_check CHECK (kind IN ('dm', 'group', 'api', 'try')),
  DROP COLUMN IF EXISTS visitor,
  DROP COLUMN IF EXISTS widget_id;

-- +goose StatementEnd
