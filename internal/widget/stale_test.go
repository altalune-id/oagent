package widget_test

import (
	"testing"
	"time"

	"connectrpc.com/connect"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/protobuf/types/known/timestamppb"

	widgetv1 "altalune.id/oagent/gen/go/widget/v1"
	"altalune.id/oagent/internal/widget"
)

func TestControlPlane_AnEditorOpenedBeforeASwitchOffCannotSwitchItBackOn(t *testing.T) {
	e := newEdge()
	opened := e.create(t)
	req := func(enabled bool, seen *timestamppb.Timestamp) *connect.Request[widgetv1.UpdateWidgetRequest] {
		return connect.NewRequest(&widgetv1.UpdateWidgetRequest{
			Id: opened.GetId(), Name: "Help", AllowSigned: true, Enabled: enabled,
			AllowedOrigins: []string{"https://shop.example.com"}, ExpectedUpdatedAt: seen,
		})
	}

	off, err := e.cp.UpdateWidget(member(e.agent.OrgID), req(false, opened.GetUpdatedAt()))
	require.NoError(t, err)

	_, err = e.cp.UpdateWidget(member(e.agent.OrgID), req(true, opened.GetUpdatedAt()))
	require.Error(t, err)
	assert.True(t, widget.IsStaleError(err), "%v", err)
	assert.False(t, e.store.All()[0].Enabled)

	_, err = e.cp.UpdateWidget(member(e.agent.OrgID), req(true, off.Msg.GetWidget().GetUpdatedAt()))
	require.NoError(t, err)
}

func TestControlPlane_AnUpdateWithoutAnExpectedTimeStillWrites(t *testing.T) {
	e := newEdge()
	w := e.create(t)
	_, err := e.cp.UpdateWidget(member(e.agent.OrgID), connect.NewRequest(&widgetv1.UpdateWidgetRequest{Id: w.GetId(), Name: "Renamed"}))
	require.NoError(t, err)
}

func TestWidget_UpdateTimesHaveTheStoredPrecision(t *testing.T) {
	now := time.Date(2026, 1, 2, 3, 4, 5, 123456789, time.UTC)
	w, err := widget.New(widget.AgentRef{}, widget.Settings{Name: "w"}, now)
	require.NoError(t, err)
	assert.Equal(t, now.Truncate(time.Microsecond), w.CreatedAt)
	assert.Equal(t, now.Truncate(time.Microsecond), w.UpdatedAt)
}
