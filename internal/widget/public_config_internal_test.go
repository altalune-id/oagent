package widget

import (
	"encoding/json"
	"os"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/protobuf/encoding/protojson"

	widgetv1 "altalune.id/oagent/gen/go/widget/v1"
)

// NOTE: the console's preview builds the public config itself, and its test reads the same file.
func TestPublicConfig_MatchesWhatTheConsolePreviewBuilds(t *testing.T) {
	raw, err := os.ReadFile("testdata/public_config.json")
	require.NoError(t, err)
	var golden struct {
		Input  json.RawMessage `json:"input"`
		Public json.RawMessage `json:"public"`
	}
	require.NoError(t, json.Unmarshal(raw, &golden))
	var in widgetv1.WidgetConfig
	require.NoError(t, protojson.Unmarshal(golden.Input, &in))

	got, err := json.Marshal(configFrom(&in).Effective())
	require.NoError(t, err)
	assert.JSONEq(t, string(golden.Public), string(got))
}
