//go:build integration

package boot

import (
	"os"
	"regexp"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"altalune.id/oagent/apperror"
	"altalune.id/oagent/config"
	"altalune.id/oagent/internal/agent"
	"altalune.id/oagent/internal/widget"
)

func publishedWidgetAgent(t *testing.T, g grantScope, costCents int32) widget.AgentRef {
	t.Helper()
	p := g.provider(t, "p")
	a := g.agentUsing(t, "bot", agent.Config{ProviderID: p.ID, Model: "m", MaxCostCents: costCents})
	_, _, _, err := g.agents.Publish(g.ctx, a.ID, uuid.Nil)
	require.NoError(t, err)
	return widget.AgentRef{ID: a.ID, OrgID: g.orgID, ProjectID: g.projectID}
}

func TestWidgets_ThePublishedSampleSecretCannotSwitchOneOnInProduction(t *testing.T) {
	raw, err := os.ReadFile("../../config.example.yml")
	require.NoError(t, err)
	sample := regexp.MustCompile(`(?m)^\s*stateSecret:\s*"([^"]+)"`).FindSubmatch(raw)
	require.NotNil(t, sample)
	f := startAPIFixture(t, nil, func(cfg *config.Config) {
		cfg.Env = config.EnvProduction
		cfg.HTTP.StateSecret = string(sample[1])
	})
	g := newGrantScope(t, f)
	ref := publishedWidgetAgent(t, g, 10)

	_, err = f.svcs.Widgets.Create(g.ctx, ref, widget.Settings{Name: "Help", AllowSigned: true, Enabled: true})
	assert.Equal(t, apperror.CodeWidgetSigningSecretUnset, codeOfErr(err), "got %v", err)
	_, err = f.svcs.Widgets.Create(g.ctx, ref, widget.Settings{Name: "Help", AllowSigned: true})
	require.NoError(t, err, "a widget that stays off can be saved")
}

func TestWidgets_AnonymousVisitorsNeedAPublishedCostLimit(t *testing.T) {
	f := newAPIFixture(t)
	anonymous := widget.Settings{Name: "Help", AllowAnonymous: true, Enabled: true, DailyRunCap: new(int32(5))}

	g := newGrantScope(t, f)
	_, err := f.svcs.Widgets.Create(g.ctx, publishedWidgetAgent(t, g, 0), anonymous)
	assert.Equal(t, apperror.CodeWidgetCostLimitRequired, codeOfErr(err), "no cost limit: %v", err)

	g = newGrantScope(t, f)
	_, err = f.svcs.Widgets.Create(g.ctx, publishedWidgetAgent(t, g, 1), anonymous)
	require.NoError(t, err, "the smallest limit is a limit")
}
