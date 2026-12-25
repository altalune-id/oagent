package widget_test

import (
	"context"
	"testing"

	"buf.build/go/protovalidate"
	"connectrpc.com/connect"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/protobuf/proto"

	widgetv1 "altalune.id/oagent/gen/go/widget/v1"
	"altalune.id/oagent/internal/kernel/session"
	"altalune.id/oagent/internal/widget"
)

type edge struct {
	*fixture
	cp       *widget.WidgetService
	agentPub string
	refs     widgetRefs
}

type widgetRefs struct{ org, project string }

func (r widgetRefs) OrgPublicID(context.Context, uuid.UUID) (string, error) { return r.org, nil }
func (r widgetRefs) ProjectPublicID(context.Context, uuid.UUID) (string, error) {
	return r.project, nil
}
func (widgetRefs) UserPublicID(context.Context, uuid.UUID) (string, error) {
	return "userpublicid000000001", nil
}

func newEdge() *edge {
	f := newFixture(true)
	f.agents.Public = "agentagentagentagentX"
	refs := widgetRefs{org: "orgorgorgorgorgorgorg", project: "prjprjprjprjprjprjprj"}
	return &edge{fixture: f, cp: widget.NewControlPlane(f.svc, f.agents, refs), agentPub: f.agents.Public, refs: refs}
}

func member(orgID uuid.UUID) context.Context {
	return session.PrincipalInto(context.Background(), session.Principal{
		Source: session.SourceLocal, UserID: uuid.New(), ActiveOrgID: orgID, Scopes: []string{"*"},
	})
}

func (e *edge) create(t *testing.T) *widgetv1.Widget {
	t.Helper()
	resp, err := e.cp.CreateWidget(member(e.agent.OrgID), connect.NewRequest(&widgetv1.CreateWidgetRequest{
		AgentId: e.agentPub, Name: "Help", AllowSigned: true, Enabled: true,
		AllowedOrigins: []string{"https://shop.example.com"},
	}))
	require.NoError(t, err)
	return resp.Msg.GetWidget()
}

func TestControlPlane_WidgetHoldsPublicIDsAndEffectiveConfig(t *testing.T) {
	e := newEdge()
	w := e.create(t)
	assert.Equal(t, e.refs.org, w.GetOrgId())
	assert.Equal(t, e.refs.project, w.GetProjectId())
	assert.Equal(t, e.agentPub, w.GetAgentId())
	assert.Len(t, w.GetId(), 21)
	assert.Equal(t, widgetv1.WidgetLayout_WIDGET_LAYOUT_UNSPECIFIED, w.GetConfig().GetLayout())
	assert.Equal(t, widgetv1.WidgetLayout_WIDGET_LAYOUT_BUBBLE, w.GetEffectiveConfig().GetLayout())

	got, err := e.cp.GetWidget(member(e.agent.OrgID), connect.NewRequest(&widgetv1.GetWidgetRequest{AgentId: e.agentPub}))
	require.NoError(t, err)
	assert.Equal(t, w.GetId(), got.Msg.GetWidget().GetId())
	assert.Equal(t, int32(widget.RecommendedDailyRunCap), got.Msg.GetDefaults().GetDailyRunCap())

	usage, err := e.cp.GetWidgetUsage(member(e.agent.OrgID), connect.NewRequest(&widgetv1.GetWidgetUsageRequest{Id: w.GetId()}))
	require.NoError(t, err)
	assert.Zero(t, usage.Msg.GetRuns())
	assert.Nil(t, usage.Msg.DailyRunCap)
	assert.Regexp(t, `^\d{4}-\d\d-\d\d$`, usage.Msg.GetDay())
	assert.True(t, usage.Msg.GetResetsAt().AsTime().After(e.store.Now()))
}

func TestControlPlane_AnAgentAndANameMakeAWidgetThatIsOff(t *testing.T) {
	e := newEdge()
	ctx := member(e.agent.OrgID)
	resp, err := e.cp.CreateWidget(ctx, connect.NewRequest(&widgetv1.CreateWidgetRequest{AgentId: e.agentPub, Name: "Help"}))
	require.NoError(t, err)
	w := resp.Msg.GetWidget()
	assert.False(t, w.GetEnabled() || w.GetAllowAnonymous() || w.GetAllowSigned() || w.GetDirectLink())
	assert.Empty(t, w.GetAllowedOrigins())
	assert.Nil(t, w.DailyRunCap)
	assert.Equal(t, resp.Msg.GetDefaults().GetConfig().String(), w.GetEffectiveConfig().String())
	assert.Equal(t, int32(widget.RecommendedDailyRunCap), resp.Msg.GetDefaults().GetDailyRunCap())

	updated, err := e.cp.UpdateWidget(ctx, connect.NewRequest(&widgetv1.UpdateWidgetRequest{Id: w.GetId(), Name: "Help"}))
	require.NoError(t, err)
	assert.Equal(t, resp.Msg.GetDefaults().String(), updated.Msg.GetDefaults().String())
}

func TestControlPlane_ConfigSurvivesTheRoundTrip(t *testing.T) {
	e := newEdge()
	radius, offset := int32(0), int32(7)
	in := &widgetv1.WidgetConfig{
		Layout: widgetv1.WidgetLayout_WIDGET_LAYOUT_PANEL, Side: widgetv1.WidgetSide_WIDGET_SIDE_LEFT,
		LauncherText: "Ask", EdgeOffset: &offset,
		Theme: &widgetv1.WidgetTheme{
			Light:  &widgetv1.WidgetPalette{Accent: "#111111", Surface: "#222222", Text: "#333333"},
			Dark:   &widgetv1.WidgetPalette{Accent: "#444444", Surface: "#555555", Text: "#666666"},
			Radius: &radius, Font: widgetv1.WidgetFont_WIDGET_FONT_SYSTEM,
		},
		Texts: map[string]*widgetv1.WidgetTexts{
			"id-ID": {Title: "Bantuan", Greeting: "Halo", Lead: "Tanya", Suggestions: []string{"Di mana pesanan saya?"}},
		},
		LogoUrl:    "https://cdn.example.com/logo.png",
		PrivacyUrl: "https://example.com/p", ContactUrl: "mailto:help@example.com", SignInUrl: "https://example.com/in",
	}
	resp, err := e.cp.CreateWidget(member(e.agent.OrgID), connect.NewRequest(&widgetv1.CreateWidgetRequest{
		AgentId: e.agentPub, Name: "Help", DirectLink: true, Config: in,
	}))
	require.NoError(t, err)
	assert.Equal(t, in.String(), resp.Msg.GetWidget().GetConfig().String())
	assert.Equal(t, in.String(), resp.Msg.GetWidget().GetEffectiveConfig().String())
	assert.True(t, resp.Msg.GetWidget().GetDirectLink())
}

func (e *edge) calls(ctx context.Context, widgetID string) map[string]error {
	out := map[string]error{}
	_, out["GetWidget"] = e.cp.GetWidget(ctx, connect.NewRequest(&widgetv1.GetWidgetRequest{AgentId: e.agentPub}))
	_, out["CreateWidget"] = e.cp.CreateWidget(ctx, connect.NewRequest(&widgetv1.CreateWidgetRequest{AgentId: e.agentPub, Name: "Hack"}))
	_, out["UpdateWidget"] = e.cp.UpdateWidget(ctx, connect.NewRequest(&widgetv1.UpdateWidgetRequest{Id: widgetID, Name: "Hack"}))
	_, out["EndWidgetSessions"] = e.cp.EndWidgetSessions(ctx, connect.NewRequest(&widgetv1.EndWidgetSessionsRequest{Id: widgetID}))
	_, out["GetWidgetUsage"] = e.cp.GetWidgetUsage(ctx, connect.NewRequest(&widgetv1.GetWidgetUsageRequest{Id: widgetID}))
	_, out["CreatePreviewSession"] = e.cp.CreatePreviewSession(ctx, connect.NewRequest(&widgetv1.CreatePreviewSessionRequest{Id: widgetID}))
	_, out["DeleteWidget"] = e.cp.DeleteWidget(ctx, connect.NewRequest(&widgetv1.DeleteWidgetRequest{Id: widgetID}))
	return out
}

func TestControlPlane_OutOfReachAnswersAsAMissingWidget(t *testing.T) {
	e := newEdge()
	w := e.create(t)
	stored := *e.store.All()[0]
	key := func(p session.Principal) context.Context {
		p.Source, p.KeyID = session.SourceAPIKey, uuid.New()
		return session.PrincipalInto(context.Background(), p)
	}
	for name, ctx := range map[string]context.Context{
		"no principal":          context.Background(),
		"member of another org": member(uuid.New()),
		"key of another org":    key(session.Principal{ActiveOrgID: uuid.New(), AllProjects: true}),
		"key of another project": key(session.Principal{
			ActiveOrgID: e.agent.OrgID, ProjectIDs: []uuid.UUID{uuid.New()},
		}),
		"key of another agent": key(session.Principal{
			ActiveOrgID: e.agent.OrgID, ProjectIDs: []uuid.UUID{e.agent.ProjectID}, ResourceIDs: []uuid.UUID{uuid.New()},
		}),
	} {
		t.Run(name, func(t *testing.T) {
			for rpc, err := range e.calls(ctx, w.GetId()) {
				assert.Equal(t, &widget.NotFoundError{}, err, rpc)
			}
			assert.Equal(t, []*widget.Widget{&stored}, e.store.All())
		})
	}

	missing := newEdge()
	for rpc, err := range missing.calls(member(missing.agent.OrgID), "widgetwidgetwidgetwid") {
		if rpc == "CreateWidget" {
			continue
		}
		assert.Equal(t, &widget.NotFoundError{}, err, "missing widget: %s", rpc)
	}
}

func TestControlPlane_AKeyOfTheAgentReachesItsWidget(t *testing.T) {
	e := newEdge()
	w := e.create(t)
	ctx := session.PrincipalInto(context.Background(), session.Principal{
		Source: session.SourceAPIKey, KeyID: uuid.New(), ActiveOrgID: e.agent.OrgID,
		ProjectIDs: []uuid.UUID{e.agent.ProjectID}, ResourceIDs: []uuid.UUID{e.agent.ID},
	})
	calls := e.calls(ctx, w.GetId())
	assert.Error(t, calls["CreatePreviewSession"], "a key is no person to preview as")
	for _, rpc := range []string{"GetWidget", "UpdateWidget", "EndWidgetSessions", "GetWidgetUsage", "DeleteWidget"} {
		assert.NoError(t, calls[rpc], rpc)
	}
}

func TestControlPlane_UnknownAgentAnswersAsAMissingWidget(t *testing.T) {
	e := newEdge()
	_, err := e.cp.CreateWidget(member(e.agent.OrgID), connect.NewRequest(&widgetv1.CreateWidgetRequest{AgentId: "nopenopenopenopenopen", Name: "x"}))
	assert.Equal(t, &widget.NotFoundError{}, err)
	_, err = e.cp.GetWidget(member(e.agent.OrgID), connect.NewRequest(&widgetv1.GetWidgetRequest{AgentId: e.agent.ID.String()}))
	assert.Equal(t, &widget.NotFoundError{}, err)
}

func TestControlPlane_APreviewSessionActsAsTheMember(t *testing.T) {
	e := newEdge()
	w := e.create(t)

	resp, err := e.cp.CreatePreviewSession(member(e.agent.OrgID), connect.NewRequest(&widgetv1.CreatePreviewSessionRequest{Id: w.GetId()}))

	require.NoError(t, err)
	assert.Equal(t, int32(900), resp.Msg.GetExpiresIn())
	claims, err := e.svc.Verify(context.Background(), w.GetId(), resp.Msg.GetToken())
	require.NoError(t, err)
	assert.Equal(t, widget.VisitorPreview, claims.Kind)
	assert.Equal(t, "person:userpublicid000000001", claims.Value)
}

func TestWidgetRequests_AZeroCapIsRefusedAndNotReadAsLeftOut(t *testing.T) {
	zero := int32(0)
	for name, req := range map[string]proto.Message{
		"create": &widgetv1.CreateWidgetRequest{AgentId: "agentagentagentagent3", Name: "Help", AllowAnonymous: true, DailyRunCap: &zero},
		"update": &widgetv1.UpdateWidgetRequest{Id: "wgtwgtwgtwgtwgtwgtwg2", Name: "Help", AllowAnonymous: true, DailyRunCap: &zero},
	} {
		t.Run(name, func(t *testing.T) {
			assert.ErrorContains(t, protovalidate.Validate(req), "daily_run_cap")
		})
	}
}
