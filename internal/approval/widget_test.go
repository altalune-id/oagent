package approval_test

import (
	"testing"

	"connectrpc.com/connect"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	approvalv1 "altalune.id/oagent/gen/go/approval/v1"
	"altalune.id/oagent/internal/approval"
)

func TestChannelOf_Widget(t *testing.T) {
	assert.Equal(t, approval.ChannelWidget, approval.ChannelOf("widget"))
	assert.Equal(t, approval.ChannelAPI, approval.ChannelOf("openai"))
}

// SECURITY: a website visitor's approval is that visitor's to answer; a console member answering it would act as them.
func TestDecideApproval_RefusesAWidgetConversationsApproval(t *testing.T) {
	w := newCPWorld(t)
	a, err := w.svc.Create(w.ctx, approval.CreateInput{
		OrgID: w.org, ProjectID: w.project, AgentID: w.agent, RunID: w.run, ThreadID: uuid.New(), ThreadKind: "widget",
		Calls: []approval.Call{expenseCall()},
	})
	require.NoError(t, err)

	_, err = w.cp.DecideApproval(w.person(), connect.NewRequest(&approvalv1.DecideApprovalRequest{Id: a.PublicID, Approved: true}))

	require.True(t, approval.IsAnsweredByAppError(err), "%v", err)
	got, err := w.store.Get(w.ctx, a.ID)
	require.NoError(t, err)
	assert.Equal(t, approval.StatusPending, got.Status, "the refusal decides nothing")
	assert.Empty(t, w.kicks.threads)
}
