package boot

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"altalune.id/oagent/internal/agent"
	"altalune.id/oagent/internal/dataplane"
	"altalune.id/oagent/internal/testutil/fakes"
)

func TestDataPlaneAgents_ListedNamesEachPublishedAgent(t *testing.T) {
	id, project, at := uuid.New(), uuid.New(), time.Unix(1700000000, 0)
	store := &fakes.AgentStore{Agents: []*agent.Agent{
		{ID: id, PublicID: "live", ProjectID: project, CreatedAt: at, PublishedVersion: 1},
		{ID: uuid.New(), PublicID: "draft", ProjectID: project},
	}}

	got, err := dataPlaneAgents{store: store}.Listed(context.Background())

	require.NoError(t, err)
	assert.Equal(t, []dataplane.ListedAgent{{PublicID: "live", ID: id, ProjectID: project, CreatedAt: at}}, got)

	store.Err = errors.New("boom")
	_, err = dataPlaneAgents{store: store}.Listed(context.Background())
	assert.Error(t, err)
}
