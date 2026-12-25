package agent

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"altalune.id/oagent/apperror"
	agentv1 "altalune.id/oagent/gen/go/agent/v1"
	"altalune.id/oagent/internal/kernel/toolcard"
)

func cardTool() Tool {
	t := visitorTool()
	t.Card = &toolcard.Template{
		Layout: toolcard.Table, Title: "Wallets", Rows: "/wallets", Empty: "No wallets",
		Fields:  []toolcard.Field{{Label: "Balance", Path: "/balance", Kind: toolcard.Money, CurrencyPath: "/currency"}},
		Actions: []toolcard.Action{{Label: "Open", Path: "/url", Hosts: []string{"app.example.com"}}},
	}
	return t
}

func TestCard_RoundTripsThroughProtoAndJSON(t *testing.T) {
	pb := configToProto(visitorConfig(cardTool())).GetMcpServers()[0].GetTools()[0]
	assert.Equal(t, "table", pb.GetCard().GetLayout())
	assert.Equal(t, []Tool{cardTool()}, toolsFromProto([]*agentv1.AgentTool{pb}))

	raw, err := json.Marshal(cardTool())
	require.NoError(t, err)
	var back Tool
	require.NoError(t, json.Unmarshal(raw, &back))
	assert.Equal(t, cardTool(), back)
}

func TestCard_AChangeAloneCounts(t *testing.T) {
	without := visitorTool()
	changed := cardTool()
	changed.Card.Fields[0].Path = "/secret"
	for name, other := range map[string]Tool{"removed": without, "changed": changed} {
		assert.False(t, cardTool().Equal(other), name)
		assert.False(t, visitorConfig(cardTool()).Equal(visitorConfig(other)), name)
	}
	assert.True(t, cardTool().Equal(cardTool()))
}

func TestCard_Validate(t *testing.T) {
	require.NoError(t, visitorConfig(cardTool()).Validate())
	bad := cardTool()
	bad.Card.Fields[0].Path = "balance"
	ae, ok := apperror.AsAppError(visitorConfig(bad).Validate())
	require.True(t, ok)
	require.NotEmpty(t, ae.Violations())
	assert.Equal(t, "config.mcp_servers.tools.card.fields.path", ae.Violations()[0].Field)
	assert.Equal(t, apperror.FieldInvalidFormat, ae.Violations()[0].Reason)
	assert.Equal(t, bad.Name, ae.Meta()["name"])
}

// SECURITY: a card sends values of a tool's result to the browser, so adding or changing one widens a bound grant.
func TestWidens_Card(t *testing.T) {
	without := MCPGrant{Tools: []Tool{visitorTool()}}
	with := MCPGrant{Tools: []Tool{cardTool()}}
	assert.True(t, widens(without, with), "adding")
	more := MCPGrant{Tools: []Tool{cardTool()}}
	more.Tools[0].Card.Fields = append(more.Tools[0].Card.Fields, toolcard.Field{Label: "Owner", Path: "/owner", Kind: toolcard.Text})
	assert.True(t, widens(with, more), "changing")
	assert.False(t, widens(with, with))
	assert.False(t, widens(with, without), "removing narrows")
}
