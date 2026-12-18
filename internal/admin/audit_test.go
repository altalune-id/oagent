package admin_test

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"altalune.id/oagent/apperror"
	"altalune.id/oagent/internal/admin"
	"altalune.id/oagent/internal/kernel/audit"
	"altalune.id/oagent/internal/kernel/limits"
	"altalune.id/oagent/internal/kernel/tenant"
	"altalune.id/oagent/internal/testutil/fakes"
)

type systemOrg uuid.UUID

func (s systemOrg) SystemOrgID(context.Context) (uuid.UUID, error) { return uuid.UUID(s), nil }

func TestSetLimit_AuditsUnderSystemOrg(t *testing.T) {
	sys := uuid.New()
	a := &fakes.Auditor{}
	svc := newAdmin().WithAuditor(a, fakes.Transactor{}, systemOrg(sys))
	ctx := t.Context()

	_, _, err := svc.SetLimit(ctx, admin.Target{UserID: userPublic}, string(limits.UserOrgsJoined), 7)
	require.NoError(t, err)
	assert.Equal(t, audit.Event{OrgID: sys, Action: "limit.set", TargetKind: "user", TargetID: userPublic,
		Detail: map[string]string{"key": string(limits.UserOrgsJoined), "from": "5", "value": "7"}}, a.Last())
	assert.Equal(t, sys, a.Orgs[0].OrgID, "the edit's unit of work is scoped to the system org")

	_, _, err = svc.UnsetLimit(ctx, admin.Target{Plan: limits.DefaultPlan}, string(limits.OrgProjects))
	require.NoError(t, err)
	assert.Equal(t, audit.Event{OrgID: sys, Action: "limit.cleared", TargetKind: "plan", TargetID: limits.DefaultPlan,
		Detail: map[string]string{"key": string(limits.OrgProjects)}}, a.Last())

	_, _, err = svc.SetLimit(ctx, admin.Target{OrgID: orgPublic}, string(limits.OrgProjects), -1)
	require.NoError(t, err)
	assert.Equal(t, "org", a.Last().TargetKind)
	assert.Equal(t, "-1", a.Last().Detail["value"])
	assert.Equal(t, "4", a.Last().Detail["from"], "an override starts from the value that applied")

	_, _, err = svc.SetLimit(ctx, admin.Target{Plan: limits.DefaultPlan}, string(limits.OrgProjects), 9)
	require.NoError(t, err)
	assert.Equal(t, "4", a.Last().Detail["from"], "an unset plan value starts from the default")
	_, _, err = svc.SetLimit(ctx, admin.Target{Plan: limits.DefaultPlan}, string(limits.OrgProjects), 12)
	require.NoError(t, err)
	assert.Equal(t, "9", a.Last().Detail["from"])
	assert.Equal(t, tenant.Context{OrgID: sys}, a.Orgs[2])
}

func TestSetLimit_AuditFailureLeavesNoEdit(t *testing.T) {
	a := &fakes.Auditor{Err: errors.New("audit down")}
	svc := newAdmin().WithAuditor(a, fakes.Transactor{}, systemOrg(uuid.New()))
	_, _, err := svc.SetLimit(t.Context(), admin.Target{UserID: userPublic}, string(limits.UserOrgsJoined), 7)
	require.ErrorIs(t, err, a.Err)

	_, _, err = newAdmin().WithAuditor(a, fakes.Transactor{}, systemOrg(uuid.Nil)).SetLimit(t.Context(), admin.Target{Plan: limits.DefaultPlan}, string(limits.OrgProjects), 1)
	require.True(t, admin.IsNoSystemOrgError(err), "no system org, no unaudited edit: %v", err)
	ae, ok := apperror.AsAppError(err)
	require.True(t, ok)
	assert.Equal(t, apperror.CodeInstallRequired, ae.Code(), "an operator sees install is needed, not GEN900")
}
