package controlplane

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"connectrpc.com/connect"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	orgv1 "altalune.id/oagent/gen/go/org/v1"
	orgv1connect "altalune.id/oagent/gen/go/org/v1/orgv1connect"
	"altalune.id/oagent/internal/org"
	"altalune.id/oagent/internal/testutil/fakes"
)

func TestHandler_RefusesOversizedGzipBodyBeforeDecoding(t *testing.T) {
	srv := New(Services{Orgs: org.NewService(&fakes.OrgStore{}, fakes.Transactor{}, nil)}, nil, Options{})
	ts := httptest.NewServer(srv.Handler(""))
	t.Cleanup(ts.Close)
	c := orgv1connect.NewOrgServiceClient(http.DefaultClient, ts.URL+"/api", connect.WithSendGzip())

	_, err := c.CreateOrg(context.Background(), connect.NewRequest(&orgv1.CreateOrgRequest{Slug: "acme", Name: strings.Repeat("a", rpcReadMaxBytes+1)}))
	assert.Equal(t, connect.CodeResourceExhausted, connect.CodeOf(err))

	resp, err := c.CreateOrg(context.Background(), connect.NewRequest(&orgv1.CreateOrgRequest{Slug: "acme", Name: "Acme"}))
	require.NoError(t, err)
	assert.Equal(t, "acme", resp.Msg.GetOrg().GetSlug())
}
