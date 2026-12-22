package channel_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"altalune.id/oagent/internal/channel"
	"altalune.id/oagent/internal/oauthgrant"
)

func TestIngest_DropsWhenGrantNotOK(t *testing.T) {
	w := newTokenWorld(t)
	c := w.bound(t)
	asked := w.grants.TokenCalls
	g := channel.NewIngest(channel.IngestParams{Service: w.svc, Store: w.store})

	for name, view := range map[string]*oauthgrant.View{
		"reconnect needed": {Status: oauthgrant.StatusReconnectNeeded},
		"no grant":         nil,
	} {
		w.grants.View = view
		_, ok, err := g.Resolve(w.ctx, c.PublicID)
		require.NoError(t, err, name)
		assert.False(t, ok, name)
	}

	w.grants.View = &oauthgrant.View{Status: oauthgrant.StatusOK}
	got, ok, err := g.Resolve(w.ctx, c.PublicID)
	require.NoError(t, err)
	assert.True(t, ok)
	assert.NotEmpty(t, got.Secrets)
	assert.Equal(t, asked, w.grants.TokenCalls, "an inbound delivery never asks for a token")
}

func TestIngest_KeyConnectionNeedsNoGrant(t *testing.T) {
	w := newTokenWorld(t)
	c := w.createKey(t)
	_, err := w.svc.SetSecret(w.ctx, c.ID, "whsec_k", false)
	require.NoError(t, err)
	g := channel.NewIngest(channel.IngestParams{Service: w.svc, Store: w.store})

	_, ok, err := g.Resolve(w.ctx, c.PublicID)
	require.NoError(t, err)
	assert.True(t, ok)
	assert.Zero(t, w.grants.FindCalls)
}
