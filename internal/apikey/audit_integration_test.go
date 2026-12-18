//go:build integration

package apikey_test

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"altalune.id/oagent/apperror"
	"altalune.id/oagent/internal/apikey"
	"altalune.id/oagent/internal/kernel/audit"
	"altalune.id/oagent/internal/kernel/db"
	"altalune.id/oagent/internal/testutil/fakes"
)

func TestAPIKeyAudit_FailedWriteRollsBackTheKey(t *testing.T) {
	f := newPgFixture(t)
	orgID := f.seedOrg(t)
	svc := apikey.NewService(f.store, apikey.NewScheme(""), nil, apperror.NewReporter(nil, false).Unexpected)
	uow := db.NewTransactor(f.pool)
	req := apikey.CreateRequest{OrgID: orgID, Kind: apikey.KindOrg, Name: "deploy", AllProjects: true, ExpiresAt: expiry()}

	_, _, err := svc.WithAuditor(&fakes.Auditor{Err: errors.New("audit down")}, uow).Create(t.Context(), req)
	require.Error(t, err)
	assert.Zero(t, f.count(t, `SELECT count(*) FROM `+f.schema+`.api_keys WHERE org_id = $1`, orgID), "the key rolled back with the audit row")

	w := audit.NewWriter(f.pool, f.schema, "")
	k, _, err := svc.WithAuditor(w, uow).Create(t.Context(), req)
	require.NoError(t, err)
	require.NoError(t, svc.Revoke(context.Background(), orgID, k.ID, uuid.Nil, true))
	got, _, err := w.List(t.Context(), orgID, audit.Cursor{}, 10)
	require.NoError(t, err)
	require.Len(t, got, 2)
	assert.Equal(t, []string{"apikey.revoked", "apikey.created"}, []string{got[0].Action, got[1].Action})
}
