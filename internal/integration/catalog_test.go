package integration_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"altalune.id/oagent/internal/integration"
)

func TestNewStaticCatalog_KeepsConfiguredOnly(t *testing.T) {
	c := integration.NewStaticCatalog(map[string]string{"yasaku": "https://yasaku.example.com/mcp", "unknown": "https://x.example.com/mcp"})
	require.Len(t, c.Listings(), 1)
	l, ok := c.Listing("yasaku")
	require.True(t, ok)
	assert.Equal(t, "https://yasaku.example.com/mcp", l.URL)
	assert.Equal(t, "yasaku", l.ToolPrefix)
	assert.Equal(t, []string{"yasaku:read", "yasaku:write", "offline_access"}, l.Scopes)
	_, ok = c.Listing("unknown")
	assert.False(t, ok)

	assert.Empty(t, integration.NewStaticCatalog(map[string]string{"yasaku": ""}).Listings())
	assert.Empty(t, integration.NewStaticCatalog(nil).Listings())
}
