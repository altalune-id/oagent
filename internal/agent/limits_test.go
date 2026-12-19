package agent_test

import (
	"errors"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"altalune.id/oagent/internal/agent"
	"altalune.id/oagent/internal/kernel/limits"
	"altalune.id/oagent/internal/testutil/fakes"
)

func TestCreate_RefusesAtProjectAgents(t *testing.T) {
	for _, slug := range []string{"bot", ""} {
		store := &fakes.AgentStore{InProject: 5}
		lim := &fakes.Limits{Max: map[limits.Key]int64{limits.ProjectAgents: 5}}
		pub := &fakes.Publisher{}
		svc := agent.NewService(store, fakes.Transactor{}, testUnexpected()).WithLimits(lim).WithPublisher(pub)
		project := uuid.New()

		_, err := svc.Create(t.Context(), agent.CreateRequest{OrgID: uuid.New(), ProjectID: project, Slug: slug, Name: "Bot"})
		re, ok := errors.AsType[*limits.ReachedError](err)
		require.True(t, ok, "slug %q: %v", slug, err)
		assert.Equal(t, limits.ProjectAgents, re.Key)
		assert.Nil(t, store.Saved)
		assert.Empty(t, pub.Events(), "no event for a refused create")
		assert.Equal(t, []limits.Subject{{Kind: limits.SubjectProject, ID: project}}, lim.Locked)

		store.InProject = 4
		_, err = svc.Create(t.Context(), agent.CreateRequest{OrgID: uuid.New(), ProjectID: project, Slug: slug, Name: "Bot"})
		require.NoError(t, err)
	}
}
