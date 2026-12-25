package widget_test

import (
	"testing"

	"connectrpc.com/connect"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	widgetv1 "altalune.id/oagent/gen/go/widget/v1"
	"altalune.id/oagent/internal/widget"
)

func TestControlPlane_GetWidgetSaysWhatTheServerAllows(t *testing.T) {
	for name, usable := range map[string]bool{"with a secret": true, "without one": false} {
		t.Run(name, func(t *testing.T) {
			e := newEdge()
			e.svc.WithSigningSecret(secretFor(usable)).
				WithServer(widget.ServerInfo{BaseURL: "https://chat.example.com", ScriptURL: "https://scripts.example.com/loader.js", PageEmbed: true, DirectLink: true})
			_, err := e.cp.CreateWidget(member(e.agent.OrgID), connect.NewRequest(&widgetv1.CreateWidgetRequest{AgentId: e.agentPub, Name: "Help"}))
			require.NoError(t, err)

			got, err := e.cp.GetWidget(member(e.agent.OrgID), connect.NewRequest(&widgetv1.GetWidgetRequest{AgentId: e.agentPub}))
			require.NoError(t, err)
			server := got.Msg.GetServer()
			assert.Equal(t, usable, server.GetCanSwitchOn())
			assert.Equal(t, "https://chat.example.com", server.GetBaseUrl())
			assert.Equal(t, "https://scripts.example.com/loader.js", server.GetScriptUrl())
			assert.True(t, server.GetPageEmbed())
			assert.True(t, server.GetDirectLink())
		})
	}
}
