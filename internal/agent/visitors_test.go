package agent

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"altalune.id/oagent/apperror"
	agentv1 "altalune.id/oagent/gen/go/agent/v1"
)

func visitorTool() Tool {
	return Tool{Name: "list_wallets", Visitors: true, LabelRunning: "Looking up", LabelDone: "Found"}
}

func visitorConfig(t Tool) Config {
	return Config{Model: "m", MCPServers: []MCPGrant{{ServerID: uuid.New(), Tools: []Tool{t}}}}
}

func TestVisitors_RoundTripsThroughProtoAndJSON(t *testing.T) {
	pb := configToProto(visitorConfig(visitorTool()))
	got := pb.GetMcpServers()[0].GetTools()[0]
	assert.True(t, got.GetVisitors())
	assert.Equal(t, "Looking up", got.GetLabelRunning())
	assert.Equal(t, "Found", got.GetLabelDone())
	assert.Equal(t, []Tool{visitorTool()}, toolsFromProto([]*agentv1.AgentTool{got}))

	raw, err := json.Marshal(visitorTool())
	require.NoError(t, err)
	assert.JSONEq(t, `{"name":"list_wallets","visitors":true,"label_running":"Looking up","label_done":"Found"}`, string(raw))
	plain, err := json.Marshal(Tool{Name: "search"})
	require.NoError(t, err)
	assert.JSONEq(t, `{"name":"search"}`, string(plain), "a tool without them stores as before")
}

func TestVisitors_AChangeAloneCounts(t *testing.T) {
	for name, edit := range map[string]func(*Tool){
		"visitors":      func(tl *Tool) { tl.Visitors = false },
		"label_running": func(tl *Tool) { tl.LabelRunning = "Reading" },
		"label_done":    func(tl *Tool) { tl.LabelDone = "" },
	} {
		changed := visitorTool()
		edit(&changed)
		assert.False(t, visitorTool().Equal(changed), name)
		assert.False(t, visitorConfig(visitorTool()).Equal(visitorConfig(changed)), name)
	}
}

// SECURITY: visitors have nobody to approve a call, so a tool that asks, even conditionally, is never open to them.
func TestVisitors_Validate(t *testing.T) {
	require.NoError(t, visitorConfig(visitorTool()).Validate())
	exact := visitorTool()
	exact.LabelRunning, exact.LabelDone = strings.Repeat("é", 60), strings.Repeat("x", 60)
	require.NoError(t, visitorConfig(exact).Validate())

	for name, tc := range map[string]struct {
		edit   func(*Tool)
		field  string
		reason apperror.FieldReason
	}{
		"with approval":     {func(tl *Tool) { tl.RequireApproval = true }, "config.mcp_servers.tools.visitors", apperror.FieldInvalid},
		"with free_when":    {func(tl *Tool) { tl.FreeWhen = []FreeCondition{{Arg: "a", Absent: true}} }, "config.mcp_servers.tools.visitors", apperror.FieldInvalid},
		"long running text": {func(tl *Tool) { tl.LabelRunning = strings.Repeat("x", 61) }, "config.mcp_servers.tools.label_running", apperror.FieldTooLong},
		"long done text":    {func(tl *Tool) { tl.LabelDone = strings.Repeat("x", 61) }, "config.mcp_servers.tools.label_done", apperror.FieldTooLong},
	} {
		tool := visitorTool()
		tc.edit(&tool)
		ae, ok := apperror.AsAppError(visitorConfig(tool).Validate())
		require.True(t, ok, name)
		require.NotEmpty(t, ae.Violations(), name)
		assert.Equal(t, tc.field, ae.Violations()[0].Field, name)
		assert.Equal(t, tc.reason, ae.Violations()[0].Reason, name)
	}
}

// SECURITY: opening a tool to visitors hands it to anyone on the website, so it widens a bound grant.
func TestWidens_Visitors(t *testing.T) {
	closed := MCPGrant{Tools: []Tool{{Name: "list_wallets"}}}
	open := MCPGrant{Tools: []Tool{visitorTool()}}
	assert.True(t, widens(closed, open))
	assert.False(t, widens(open, closed), "closing it narrows")
	relabeled := MCPGrant{Tools: []Tool{visitorTool()}}
	relabeled.Tools[0].LabelDone = "Done"
	assert.False(t, widens(open, relabeled))
}
