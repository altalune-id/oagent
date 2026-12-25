package widget_test

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"altalune.id/oagent/apperror"
	"altalune.id/oagent/internal/kernel/tenant"
	"altalune.id/oagent/internal/testutil/fakes"
	"altalune.id/oagent/internal/widget"
)

type fixture struct {
	store   *fakes.WidgetStore
	agents  *fakes.WidgetAgents
	auditor *fakes.Auditor
	svc     *widget.Service
	agent   widget.AgentRef
	ctx     context.Context
}

func unexpected() apperror.UnexpectedFunc {
	return apperror.NewReporter(nil, false).Unexpected
}

func newFixture(secretUsable bool) *fixture {
	ref := widget.AgentRef{ID: uuid.New(), OrgID: uuid.New(), ProjectID: uuid.New()}
	f := &fixture{
		store:   &fakes.WidgetStore{},
		agents:  &fakes.WidgetAgents{Ref: ref, Published: true, CostCents: 10},
		auditor: &fakes.Auditor{},
		agent:   ref,
		ctx:     tenant.WithOrg(context.Background(), ref.OrgID),
	}
	f.svc = widget.NewService(f.store, fakes.Transactor{}, unexpected()).
		WithAgents(f.agents).WithAuditor(f.auditor).WithSigningSecret(secretFor(secretUsable))
	return f
}

func secretFor(usable bool) string {
	if !usable {
		return ""
	}
	return "a state secret that is long enough to be a real one"
}

func anonymous(enabled bool) widget.Settings {
	limit := int32(100)
	return widget.Settings{Name: "Help", Enabled: enabled, AllowAnonymous: true, DailyRunCap: &limit}
}

func signed(enabled bool) widget.Settings {
	return widget.Settings{Name: "Help", Enabled: enabled, AllowSigned: true}
}

func TestService_SwitchingOnNeedsAUsableSigningSecret(t *testing.T) {
	f := newFixture(false)
	_, err := f.svc.Create(f.ctx, f.agent, signed(true))
	assert.True(t, widget.IsSigningSecretUnsetError(err), "create: %v", err)
	assert.Empty(t, f.store.All())
	assert.Empty(t, f.auditor.Events)

	w, err := f.svc.Create(f.ctx, f.agent, signed(false))
	require.NoError(t, err, "a widget that stays off needs no secret")
	_, err = f.svc.Update(f.ctx, w.ID, signed(true))
	assert.True(t, widget.IsSigningSecretUnsetError(err), "update: %v", err)
	got, err := f.svc.Get(f.ctx, w.ID)
	require.NoError(t, err)
	assert.False(t, got.Enabled)

	got.Enabled = true
	require.NoError(t, f.store.Update(f.ctx, got))
	_, err = f.svc.Update(f.ctx, w.ID, signed(false))
	require.NoError(t, err, "turning a widget off always works")

	unwired := widget.NewService(&fakes.WidgetStore{}, fakes.Transactor{}, unexpected())
	_, err = unwired.Create(f.ctx, f.agent, signed(true))
	assert.True(t, widget.IsSigningSecretUnsetError(err), "unwired refuses: %v", err)
}

func TestService_AnonymousNeedsAPublishedAgentWithACostLimit(t *testing.T) {
	for name, tc := range map[string]struct {
		published bool
		cents     int32
		reason    widget.CostReason
	}{
		"never published": {false, 0, widget.CostNotPublished},
		"no cost limit":   {true, 0, widget.CostNoLimit},
	} {
		t.Run(name, func(t *testing.T) {
			f := newFixture(true)
			f.agents.Published, f.agents.CostCents = tc.published, tc.cents
			for _, enabled := range []bool{false, true} {
				_, err := f.svc.Create(f.ctx, f.agent, anonymous(enabled))
				var got *widget.CostLimitRequiredError
				require.ErrorAs(t, err, &got)
				assert.Equal(t, tc.reason, got.Reason)
			}
			assert.Empty(t, f.store.All())

			w, err := f.svc.Create(f.ctx, f.agent, signed(true))
			require.NoError(t, err, "signed users need no cost limit")
			for _, enabled := range []bool{false, true} {
				_, err = f.svc.Update(f.ctx, w.ID, anonymous(enabled))
				require.Error(t, err, "opening to anonymous, enabled=%v", enabled)
			}
		})
	}
}

func TestService_AnonymousIsRefusedWithoutAnAgentLookup(t *testing.T) {
	f := newFixture(true)
	svc := widget.NewService(f.store, fakes.Transactor{}, unexpected()).WithSigningSecret(secretFor(true))
	_, err := svc.Create(f.ctx, f.agent, anonymous(true))
	var got *widget.CostLimitRequiredError
	require.ErrorAs(t, err, &got)
	assert.Empty(t, f.store.All())
}

func TestService_AnonymousWidgetStaysSwitchableAfterTheLimitGoes(t *testing.T) {
	f := newFixture(true)
	w, err := f.svc.Create(f.ctx, f.agent, anonymous(true))
	require.NoError(t, err)
	f.agents.CostCents = 0

	_, err = f.svc.Update(f.ctx, w.ID, anonymous(true))
	assert.True(t, widget.IsCostLimitRequiredError(err), "a live anonymous widget is not saved as it is: %v", err)
	_, err = f.svc.Update(f.ctx, w.ID, anonymous(false))
	require.NoError(t, err, "switching off works")
	_, err = f.svc.Update(f.ctx, w.ID, anonymous(false))
	require.NoError(t, err)
	_, err = f.svc.Update(f.ctx, w.ID, anonymous(true))
	assert.True(t, widget.IsCostLimitRequiredError(err), "switching on again is refused: %v", err)
}

func TestService_SecondWidgetForAnAgentIsRefused(t *testing.T) {
	f := newFixture(true)
	_, err := f.svc.Create(f.ctx, f.agent, signed(false))
	require.NoError(t, err)
	_, err = f.svc.Create(f.ctx, f.agent, signed(false))
	assert.True(t, widget.IsAlreadyExistsError(err), "%v", err)
	assert.Len(t, f.store.All(), 1)
}

func TestService_EveryWriteIsAudited(t *testing.T) {
	f := newFixture(true)
	w, err := f.svc.Create(f.ctx, f.agent, signed(false))
	require.NoError(t, err)
	_, err = f.svc.Update(f.ctx, w.ID, signed(true))
	require.NoError(t, err)
	ended, err := f.svc.EndSessions(f.ctx, w.ID)
	require.NoError(t, err)
	assert.Equal(t, int32(1), ended.TokenEpoch)
	require.NoError(t, f.svc.Delete(f.ctx, w.ID))

	var actions []string
	for _, e := range f.auditor.Events {
		actions = append(actions, e.Action)
		assert.Equal(t, f.agent.OrgID, e.OrgID)
		assert.Equal(t, f.agent.ProjectID, e.ProjectID)
		assert.Equal(t, "widget", e.TargetKind)
		assert.Equal(t, w.PublicID, e.TargetID)
		assert.Equal(t, "Help", e.Detail["name"])
	}
	assert.Equal(t, []string{"widget.created", "widget.updated", "widget.sessions_ended", "widget.deleted"}, actions)
}

func TestService_TheAuditSaysWhoMayChatAndFromWhere(t *testing.T) {
	f := newFixture(true)
	_, err := f.svc.Create(f.ctx, f.agent, widget.Settings{Name: "Help"})
	require.NoError(t, err)
	assert.Equal(t, map[string]string{
		"name": "Help", "enabled": "false", "allow_anonymous": "false", "allow_signed": "false", "direct_link": "false",
		"allowed_origins": "", "daily_run_cap": "",
	}, f.auditor.Events[0].Detail)

	w := f.auditor.Events[0]
	limit := int32(7)
	id := f.store.All()[0].ID
	_, err = f.svc.Update(f.ctx, id, widget.Settings{
		Name: "Help", AllowSigned: true, DirectLink: true, DailyRunCap: &limit,
		AllowedOrigins: []string{"https://a.example.com", "https://b.example.com"},
	})
	require.NoError(t, err)
	got := f.auditor.Events[1]
	assert.Equal(t, w.TargetID, got.TargetID)
	assert.Equal(t, "true", got.Detail["allow_signed"])
	assert.Equal(t, "true", got.Detail["direct_link"])
	assert.Equal(t, "7", got.Detail["daily_run_cap"])
	assert.Equal(t, "https://a.example.com https://b.example.com", got.Detail["allowed_origins"])
}

func TestService_AFailedAuditFailsTheWrite(t *testing.T) {
	f := newFixture(true)
	w, err := f.svc.Create(f.ctx, f.agent, signed(false))
	require.NoError(t, err)
	f.auditor.Err = errors.New("audit down")
	_, err = f.svc.Update(f.ctx, w.ID, signed(true))
	require.Error(t, err)
	_, err = f.svc.EndSessions(f.ctx, w.ID)
	require.Error(t, err)
	require.Error(t, f.svc.Delete(f.ctx, w.ID))

	fresh := newFixture(true)
	fresh.auditor.Err = errors.New("audit down")
	_, err = fresh.svc.Create(fresh.ctx, fresh.agent, signed(false))
	require.Error(t, err)
}

func TestService_UpdateKeepsTheEpoch(t *testing.T) {
	f := newFixture(true)
	w, err := f.svc.Create(f.ctx, f.agent, signed(false))
	require.NoError(t, err)
	_, err = f.svc.EndSessions(f.ctx, w.ID)
	require.NoError(t, err)
	got, err := f.svc.Update(f.ctx, w.ID, signed(false))
	require.NoError(t, err)
	assert.Equal(t, int32(1), got.TokenEpoch)
}

func TestService_ANewAnonymousWidgetTakesTheRecommendedCapWhenNoneIsSent(t *testing.T) {
	f := newFixture(true)
	in := anonymous(false)
	in.DailyRunCap = nil
	w, err := f.svc.Create(f.ctx, f.agent, in)
	require.NoError(t, err)
	require.NotNil(t, w.DailyRunCap)
	assert.Equal(t, int32(widget.RecommendedDailyRunCap), *w.DailyRunCap)
}

func TestService_AnUpdateOfAnAnonymousWidgetStillHasToSayTheCap(t *testing.T) {
	f := newFixture(true)
	w, err := f.svc.Create(f.ctx, f.agent, anonymous(false))
	require.NoError(t, err)
	in := anonymous(false)
	in.DailyRunCap = nil
	_, err = f.svc.Update(f.ctx, w.ID, in)
	ae, ok := apperror.AsAppError(err)
	require.True(t, ok, "got %v", err)
	assert.Equal(t, "daily_run_cap", ae.Meta()["field"])
}

func TestService_OnlyALeftOutCapTakesTheDefault(t *testing.T) {
	f := newFixture(true)
	w, err := f.svc.Create(f.ctx, f.agent, signed(false))
	require.NoError(t, err)
	assert.Nil(t, w.DailyRunCap, "a widget with no anonymous visitors has no cap to default")
}
