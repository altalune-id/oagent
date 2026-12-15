package limits_test

import (
	"fmt"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"altalune.id/oagent/apperror"
	"altalune.id/oagent/internal/kernel/limits"
)

func TestReachedError_ToAppError(t *testing.T) {
	svc := limits.NewService(newFakeStore(), limits.Config{Cloud: true, Contact: "help@example.com"})
	err := svc.Check(t.Context(), limits.UserOrgsJoined, limits.Subject{Kind: limits.SubjectUser}, 5)
	require.Error(t, err)
	ae, ok := apperror.AsAppError(fmt.Errorf("wrapped: %w", err))
	require.True(t, ok)
	assert.Equal(t, apperror.CodeLimitReached, ae.Code())
	assert.Equal(t, map[string]string{"max": "5", "reason": "user_orgs_joined"}, ae.Meta())
	assert.Contains(t, ae.Message(), "help@example.com")
	assert.Contains(t, err.Error(), "user.orgs_joined")
}

func TestInvalidTargetError_ToAppError(t *testing.T) {
	e := &limits.InvalidTargetError{Key: "org.nope", Reason: limits.TargetUnknownKey}
	ae, ok := apperror.AsAppError(e)
	require.True(t, ok)
	assert.Equal(t, apperror.CodeLimitInvalidTarget, ae.Code())
	assert.Equal(t, map[string]string{"key": "org.nope", "reason": "unknown_key"}, ae.Meta())
	ae, _ = apperror.AsAppError(&limits.InvalidTargetError{Key: limits.OrgProjects, Plan: "pro", Reason: limits.TargetUnknownPlan})
	assert.Equal(t, map[string]string{"key": "org.projects", "plan": "pro", "reason": "unknown_plan"}, ae.Meta())
	assert.Contains(t, e.Error(), "org.nope")
}

func TestNoUnitOfWorkError_IsUnexpected(t *testing.T) {
	_, ok := apperror.AsAppError(&limits.NoUnitOfWorkError{})
	assert.False(t, ok, "no code: it maps to GEN900")
	assert.NotEmpty(t, (&limits.NoUnitOfWorkError{}).Error())
}
