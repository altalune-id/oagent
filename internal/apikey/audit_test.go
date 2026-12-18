package apikey_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"altalune.id/oagent/internal/apikey"
	"altalune.id/oagent/internal/kernel/audit"
	"altalune.id/oagent/internal/testutil/fakes"
	"altalune.id/oagent/scope"
)

func TestAPIKeyCreate_Audits(t *testing.T) {
	store := &fakes.APIKeyStore{}
	a := &fakes.Auditor{}
	orgID := uuid.New()
	k, _, err := newService(store, stubProjects{ids: []uuid.UUID{knownProject}}).WithAuditor(a, fakes.Transactor{}).Create(context.Background(), apikey.CreateRequest{
		OrgID: orgID, ProjectID: knownProject, Kind: apikey.KindProject, Name: "ci", Scopes: []string{scope.AgentRead}, ExpiresAt: future(),
	})
	require.NoError(t, err)
	assert.Equal(t, audit.Event{OrgID: orgID, ProjectID: knownProject, Action: "apikey.created", TargetKind: "api_key", TargetID: k.SecretHint,
		Detail: map[string]string{"name": "ci", "kind": "project"}}, a.Last())
}

func TestAPIKeyRevoke_Audits(t *testing.T) {
	orgID := uuid.New()
	k, _, err := apikey.NewScheme("").MintOrg(orgID, "deploy", nil, apikey.ProjectGrant{All: true}, future(), time.Now().UTC())
	require.NoError(t, err)
	a := &fakes.Auditor{}
	svc := newService(&fakes.APIKeyStore{Key: k}, stubProjects{}).WithAuditor(a, fakes.Transactor{})
	require.NoError(t, svc.Revoke(context.Background(), orgID, k.ID, uuid.Nil, true))
	assert.Equal(t, audit.Event{OrgID: orgID, Action: "apikey.revoked", TargetKind: "api_key", TargetID: k.SecretHint,
		Detail: map[string]string{"name": "deploy", "kind": "org"}}, a.Last())
}

func TestAPIKeyAudit_FailureFailsTheChange(t *testing.T) {
	a := &fakes.Auditor{Err: errors.New("audit down")}
	_, _, err := newService(&fakes.APIKeyStore{}, stubProjects{}).WithAuditor(a, fakes.Transactor{}).Create(context.Background(), apikey.CreateRequest{
		OrgID: uuid.New(), Kind: apikey.KindOrg, Name: "deploy", AllProjects: true, ExpiresAt: future(),
	})
	require.Error(t, err)
}
