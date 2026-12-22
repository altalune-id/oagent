package channel_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"altalune.id/oagent/internal/channel"
	"altalune.id/oagent/internal/oauthgrant"
	"altalune.id/oagent/internal/testutil/fakes"
)

func TestReleaser_SnapshotAndRelease(t *testing.T) {
	w := newTokenWorld(t)
	tok := w.bound(t)
	key := w.createKey(t)
	setup := w.createToken(t)
	rel := channel.NewReleaser(w.store, w.registrar)
	target := func(id [16]byte) oauthgrant.Target {
		return oauthgrant.Target{Kind: oauthgrant.TargetChannelConnection, ID: id}
	}

	data, err := rel.Snapshot(w.ctx, target(tok.ID))
	require.NoError(t, err)
	assert.JSONEq(t, `{"base_url":"https://wa.example","project":"`+wProject+`","endpoint_id":"`+wEndpoint+`"}`, string(data))

	require.NoError(t, rel.Release(w.ctx, data, "at-live"))
	assert.Equal(t, []fakes.DeletedWebhook{{BaseURL: "https://wa.example", Project: wProject, EndpointID: wEndpoint, Token: "at-live"}}, w.registrar.Removed)

	for name, id := range map[string][16]byte{"key row": key.ID, "setup row": setup.ID, "absent row": {1}} {
		data, err := rel.Snapshot(w.ctx, target(id))
		require.NoError(t, err, name)
		assert.Nil(t, data, name)
	}
}
