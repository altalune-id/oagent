package widget_test

import (
	"bytes"
	"context"
	"encoding/json"
	"log/slog"
	"maps"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	sdkmetric "go.opentelemetry.io/otel/sdk/metric"
	"go.opentelemetry.io/otel/sdk/metric/metricdata"

	"altalune.id/oagent/internal/widget"
)

func refusalLines(t *testing.T, buf *bytes.Buffer) []map[string]any {
	t.Helper()
	var out []map[string]any
	for line := range strings.Lines(buf.String()) {
		var m map[string]any
		require.NoError(t, json.Unmarshal([]byte(line), &m))
		delete(m, "time")
		out = append(out, m)
	}
	return out
}

func TestStartSession_EachRefusalIsLoggedOnceWithItsReason(t *testing.T) {
	long := "https://" + strings.Repeat("a", 2000) + ".example"
	for name, tc := range map[string]struct {
		edit   func(*widget.Settings)
		key    string
		origin string
		want   map[string]any
	}{
		"unlisted origin": {
			origin: "https://evil.example", want: map[string]any{"reason": "origin", "origin": "https://evil.example"},
		},
		"long origin":   {origin: long, want: map[string]any{"reason": "origin", "origin": long[:widget.MaxOriginLen]}},
		"null origin":   {origin: "null", want: map[string]any{"reason": "origin", "origin": "null"}},
		"switched off":  {edit: func(s *widget.Settings) { s.Enabled = false }, want: map[string]any{"reason": "disabled"}},
		"anonymous off": {edit: func(s *widget.Settings) { s.AllowAnonymous = false }, want: map[string]any{"reason": "anonymous_off"}},
		"unknown":       {key: "abcdefghijklmnopqrstu", want: map[string]any{"reason": "unknown", "widget": "abcdefghijklmnopqrstu"}},
		"not an id":     {key: strings.Repeat("x", 4000), want: map[string]any{"reason": "unknown", "widget": ""}},
	} {
		t.Run(name, func(t *testing.T) {
			var buf bytes.Buffer
			f := newFixture(true)
			w := openWidget(t, f, tc.edit)
			f.svc.WithLogger(slog.New(slog.NewJSONHandler(&buf, nil)))
			key, from := tc.key, tc.origin
			if key == "" {
				key = w.PublicID
			}
			if from == "" {
				from = origin
			}

			_, err := f.svc.StartSession(f.ctx, key, widget.SessionRequest{Origin: from, Actor: "actor-canary"})

			require.True(t, widget.IsNotFoundError(err), "got %v", err)
			want := map[string]any{"level": "INFO", "msg": "widget: session refused", "widget": key}
			maps.Copy(want, tc.want)
			assert.Equal(t, []map[string]any{want}, refusalLines(t, &buf))
		})
	}
}

func TestStartSession_RefusalsAreCountedByReasonAlone(t *testing.T) {
	reader := sdkmetric.NewManualReader()
	f := newFixture(true)
	f.svc.WithMeter(sdkmetric.NewMeterProvider(sdkmetric.WithReader(reader)).Meter("test"))
	w := openWidget(t, f, nil)
	for range 2 {
		_, err := f.svc.StartSession(f.ctx, w.PublicID, widget.SessionRequest{Origin: "https://evil.example"})
		require.Error(t, err)
	}

	var got metricdata.ResourceMetrics
	require.NoError(t, reader.Collect(context.Background(), &got))
	var points []metricdata.DataPoint[int64]
	for _, scope := range got.ScopeMetrics {
		for _, m := range scope.Metrics {
			if m.Name == "widget.sessions_refused" {
				points = append(points, m.Data.(metricdata.Sum[int64]).DataPoints...)
			}
		}
	}
	require.Len(t, points, 1)
	assert.EqualValues(t, 2, points[0].Value)
	attrs := points[0].Attributes.ToSlice()
	require.Len(t, attrs, 1)
	assert.Equal(t, "reason", string(attrs[0].Key))
	assert.Equal(t, "origin", attrs[0].Value.AsString())
}

func TestLogout_ASessionTokenOutweighsAnotherVisitorsSecret(t *testing.T) {
	f := newFixture(true)
	w := openWidget(t, f, nil)
	mine, err := start(f, w, widget.SessionRequest{})
	require.NoError(t, err)
	theirs, err := start(f, w, widget.SessionRequest{})
	require.NoError(t, err)
	want, err := f.svc.Departing(f.ctx, w.PublicID, mine.Token, "")
	require.NoError(t, err)

	got, err := f.svc.Departing(f.ctx, w.PublicID, mine.Token, theirs.Visitor)

	require.NoError(t, err)
	assert.Equal(t, want, got)
}

func TestLogout_AnUnknownWidgetNamesNobody(t *testing.T) {
	f := newFixture(true)
	secret := "wvs_" + strings.Repeat("A", 43)
	for _, key := range []string{"abcdefghijklmnopqrstu", "nope"} {
		got, err := f.svc.Departing(f.ctx, key, "", secret)
		require.NoError(t, err, key)
		assert.Nil(t, got, key)
	}
}
