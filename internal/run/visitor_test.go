package run_test

import (
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"altalune.id/oagent/apperror"
	"altalune.id/oagent/internal/kernel/runtime"
	"altalune.id/oagent/internal/run"
	"altalune.id/oagent/internal/testutil/fakes"
)

func (f *svcFixture) visitedBy(visitor string) {
	f.store.Kinds = map[uuid.UUID]string{f.thread: run.ThreadKindWidget}
	f.store.Widgets = map[uuid.UUID]uuid.UUID{f.thread: uuid.New()}
	f.store.Visitors = map[uuid.UUID]string{f.thread: visitor}
}

func newVisitorSvc(t *testing.T, visitor string) *svcFixture {
	t.Helper()
	f := newSvc(t)
	f.version.MCPServers[0].Tools[0].Visitors = true
	f.version.MaxCostCents = 50
	f.version.Web = run.WebTools{Search: true, HTTP: true, HTTPHosts: []string{"api.example.com"}, TimeoutMs: 20000, MaxCalls: 5}
	f.svc.WithWebTools(&fakes.RunWebTools{Search: run.WebSearchProvider{Kind: "brave", APIKey: "k", PricePerCallMicros: 5000}})
	f.visitedBy(visitor)
	return f
}

func sentTools(req runtime.TurnRequest) []string {
	out := []string{}
	for _, srv := range req.MCPServers {
		for _, tool := range srv.Tools {
			out = append(out, srv.Name+"/"+tool.Name)
		}
	}
	return out
}

// SECURITY: the visitor rules come from the thread at every turn build, so a run the reconciler picks up again gets them too.
func TestTurn_AnonymousToolsHoldAfterReclaim(t *testing.T) {
	f := newVisitorSvc(t, run.VisitorAnonymous)
	delete(f.servers.Servers, f.gated)
	f.say(t, "hello")
	first := f.execute(t, fakes.RuntimeReply{Stream: cut(stream(t, "plain_reply"))})
	require.Equal(t, run.StatusInterrupted, first.Status)

	k := &kicks{}
	require.NoError(t, job(t, run.Jobs(f.store, k, time.Second), "run-reconcile").Run(f.ctx))
	require.Equal(t, []run.Kick{f.kick()}, k.got)
	r := f.execute(t, fakes.RuntimeReply{Stream: stream(t, "plain_reply")})
	require.Equal(t, first.ID, r.ID)
	require.Equal(t, int32(2), r.Attempt)

	require.Len(t, f.rt.Requests, 2)
	for i, req := range f.rt.Requests {
		assert.Equal(t, []string{"yasaku/record_expense"}, sentTools(req), "request %d", i)
		require.NotNil(t, req.Web, "request %d", i)
		assert.Nil(t, req.Web.HTTP, "request %d", i)
		assert.NotNil(t, req.Web.Search, "request %d", i)
	}
}

func TestTurn_VisitorRulesByVisitor(t *testing.T) {
	for visitor, restricted := range map[string]bool{run.VisitorAnonymous: true, "oidc": true, "preview": true, "": true, run.VisitorSigned: false} {
		t.Run("visitor "+visitor, func(t *testing.T) {
			f := newVisitorSvc(t, visitor)
			f.say(t, "hello")
			r := f.execute(t, fakes.RuntimeReply{Stream: stream(t, "plain_reply")})
			require.Equal(t, run.StatusCompleted, r.Status)
			req := f.rt.LastRequest()
			require.NotNil(t, req.Web)
			if restricted {
				assert.Equal(t, []string{"yasaku/record_expense"}, sentTools(req))
				assert.Nil(t, req.Web.HTTP)
				return
			}
			assert.Equal(t, []string{"yasaku/record_expense", "yasaku/delete_all", "danger/wipe"}, sentTools(req))
			assert.NotNil(t, req.Web.HTTP)
		})
	}
}

// SECURITY: anyone can be an anonymous visitor, so a run without a cost cap never starts for one.
func TestTurn_AnonymousRunWithoutACostCapIsRefused(t *testing.T) {
	for visitor, want := range map[string]run.Status{run.VisitorAnonymous: run.StatusFailed, run.VisitorSigned: run.StatusCompleted, "preview": run.StatusCompleted} {
		t.Run(visitor, func(t *testing.T) {
			f := newVisitorSvc(t, visitor)
			f.version.MaxCostCents = 0
			f.say(t, "hello")
			r := f.execute(t, fakes.RuntimeReply{Stream: stream(t, "plain_reply")})
			assert.Equal(t, want, r.Status)
			if want == run.StatusFailed {
				assert.Equal(t, string(apperror.CodeAgentInvalidGrant), r.ErrorCode)
				assert.Empty(t, f.rt.Requests)
			}
		})
	}
}

func TestTurn_WidgetThreadsNeverRemember(t *testing.T) {
	for _, visitor := range []string{run.VisitorAnonymous, run.VisitorSigned} {
		t.Run(visitor, func(t *testing.T) {
			f := newMemSvc(t)
			f.visitedBy(visitor)
			f.version.MaxCostCents = 50
			f.speak(t, f.person, "when can you call me?")
			r := f.execute(t, fakes.RuntimeReply{Stream: stream(t, "plain_reply")})
			require.Equal(t, run.StatusCompleted, r.Status)
			assert.Nil(t, f.rt.LastRequest().Memory)
			assert.Nil(t, f.rt.LastRequest().Guardrails)
		})
	}
}
