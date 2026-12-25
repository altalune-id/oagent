//go:build integration

package agent_test

import (
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"altalune.id/oagent/internal/agent"
)

func TestPostgres_ListPublishedIsTheOrgsPublishedAgents(t *testing.T) {
	f := newPgFixture(t)
	orgID, projectID := f.seedScope(t)
	ctx := in(orgID)
	second := f.seedProject(t, orgID)
	otherOrg, otherProject := f.seedScope(t)

	published := func(org, project uuid.UUID, slug string) *agent.Agent {
		a := newAgent(t, org, project, slug)
		require.NoError(t, f.store.Save(in(org), a))
		f.publish(t, in(org), a, agent.Config{ProviderID: uuid.New(), Model: "gpt-4o"})
		return a
	}
	one := published(orgID, projectID, "one")
	two := published(orgID, second, "two")
	published(otherOrg, otherProject, "foreign")
	require.NoError(t, f.store.Save(ctx, newAgent(t, orgID, projectID, "unpublished")))

	got, err := f.store.ListPublished(ctx)

	require.NoError(t, err)
	require.Len(t, got, 2)
	assert.Equal(t, []string{one.PublicID, two.PublicID}, []string{got[0].PublicID, got[1].PublicID})
	assert.Equal(t, one.ID, got[0].ID)
	assert.Equal(t, second, got[1].ProjectID)
	assert.False(t, got[0].CreatedAt.IsZero())
}
