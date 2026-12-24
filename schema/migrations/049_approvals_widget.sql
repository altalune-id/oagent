-- +goose Up
-- +goose StatementBegin

SET LOCAL lock_timeout = '5s';

ALTER TABLE {{.Schema}}.{{.TablePrefix}}approvals
  DROP CONSTRAINT {{.TablePrefix}}approvals_channel_check,
  DROP CONSTRAINT {{.TablePrefix}}approvals_decided_via_check,
  ADD CONSTRAINT {{.TablePrefix}}approvals_channel_check CHECK (channel IN ('whatsapp', 'api', 'console', 'widget')),
  ADD CONSTRAINT {{.TablePrefix}}approvals_decided_via_check CHECK (decided_via IN ('console', 'mcp', 'whatsapp', 'api', 'widget'));

-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin

SET LOCAL lock_timeout = '5s';

ALTER TABLE {{.Schema}}.{{.TablePrefix}}approvals
  DROP CONSTRAINT IF EXISTS {{.TablePrefix}}approvals_channel_check,
  DROP CONSTRAINT IF EXISTS {{.TablePrefix}}approvals_decided_via_check,
  ADD CONSTRAINT {{.TablePrefix}}approvals_channel_check CHECK (channel IN ('whatsapp', 'api', 'console')),
  ADD CONSTRAINT {{.TablePrefix}}approvals_decided_via_check CHECK (decided_via IN ('console', 'mcp', 'whatsapp', 'api'));

-- +goose StatementEnd
