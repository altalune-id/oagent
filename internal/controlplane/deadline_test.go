package controlplane

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"connectrpc.com/connect"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"altalune.id/oagent/apperror"
	orgv1 "altalune.id/oagent/gen/go/org/v1"
	orgv1connect "altalune.id/oagent/gen/go/org/v1/orgv1connect"
	"altalune.id/oagent/internal/org"
	"altalune.id/oagent/internal/testutil/fakes"
)

type slowOrgStore struct {
	fakes.OrgStore
	wait time.Duration
}

func (s *slowOrgStore) Save(ctx context.Context, o *org.Org) error {
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-time.After(s.wait):
		return s.OrgStore.Save(ctx, o)
	}
}

func deadlineClient(t *testing.T, wait time.Duration, opts Options) (orgv1connect.OrgServiceClient, *int) {
	t.Helper()
	reported := 0
	unexpected := func(_ context.Context, msg string, err error, _ ...any) *apperror.AppError {
		reported++
		return apperror.New(apperror.CodeUnexpected, msg).WithCause(err)
	}
	domain := func(_ context.Context, msg string, err error, _ ...any) *apperror.AppError {
		return apperror.New(apperror.CodeUnexpected, msg).WithCause(err)
	}
	srv := New(Services{Orgs: org.NewService(&slowOrgStore{wait: wait}, fakes.Transactor{}, domain)}, unexpected, opts)
	ts := httptest.NewServer(srv.Handler(""))
	t.Cleanup(ts.Close)
	return orgv1connect.NewOrgServiceClient(http.DefaultClient, ts.URL+"/api"), &reported
}

func TestHandler_SlowCallIsCutAtTheDeadline(t *testing.T) {
	c, reported := deadlineClient(t, time.Minute, Options{RequestDeadline: 50 * time.Millisecond})
	start := time.Now()
	_, err := c.CreateOrg(context.Background(), connect.NewRequest(&orgv1.CreateOrgRequest{Slug: "acme", Name: "Acme"}))
	assert.Less(t, time.Since(start), 5*time.Second)
	assert.Equal(t, connect.CodeDeadlineExceeded, connect.CodeOf(err))
	assert.Zero(t, *reported, "the edge does not report a fired deadline again")
}

func TestHandler_ExemptCallIsNotCut(t *testing.T) {
	c, _ := deadlineClient(t, 150*time.Millisecond, Options{
		RequestDeadline: 50 * time.Millisecond,
		DeadlineExempt:  []string{orgv1connect.OrgServiceCreateOrgProcedure},
	})
	resp, err := c.CreateOrg(context.Background(), connect.NewRequest(&orgv1.CreateOrgRequest{Slug: "acme", Name: "Acme"}))
	require.NoError(t, err)
	assert.Equal(t, "acme", resp.Msg.GetOrg().GetSlug())
}

func TestHandler_NoDeadlineByDefault(t *testing.T) {
	c, _ := deadlineClient(t, 100*time.Millisecond, Options{})
	_, err := c.CreateOrg(context.Background(), connect.NewRequest(&orgv1.CreateOrgRequest{Slug: "acme", Name: "Acme"}))
	require.NoError(t, err)
}
