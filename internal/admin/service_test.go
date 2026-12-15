package admin_test

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"altalune.id/oagent/internal/admin"
	"altalune.id/oagent/internal/kernel/limits"
)

const projectPublic = "P1StGXR8Z5jdHi6BmyT2a"

type failingRefs struct{ refs }

func (failingRefs) UserID(context.Context, string) (uuid.UUID, bool, error) {
	return uuid.Nil, false, errors.New("db down")
}

func TestService_ProjectAndSelfhosted(t *testing.T) {
	r := refs{
		orgs: map[string]uuid.UUID{}, users: map[string]uuid.UUID{},
		projects: map[string]uuid.UUID{projectPublic: uuid.New()},
	}
	svc := admin.NewService(limits.NewService(newMemStore(), limits.Config{}), r)
	ctx := t.Context()

	_, v, err := svc.SetLimit(ctx, admin.Target{ProjectID: projectPublic}, string(limits.ProjectAgents), 3)
	require.NoError(t, err)
	assert.Equal(t, int64(3), v)
	l, err := svc.ListLimits(ctx, "")
	require.NoError(t, err)
	assert.Equal(t, limits.DefaultPlan, l.Plan)
	require.Len(t, l.Overrides, 1)
	assert.Equal(t, projectPublic, l.Overrides[0].SubjectID)
	for _, row := range l.Limits {
		assert.Equal(t, limits.Unlimited, row.Default, "self-hosted defaults are unlimited")
	}

	_, v, err = svc.UnsetLimit(ctx, admin.Target{ProjectID: projectPublic}, string(limits.ProjectAgents))
	require.NoError(t, err)
	assert.Equal(t, limits.Unlimited, v)

	_, _, err = svc.UnsetLimit(ctx, admin.Target{OrgID: "nope"}, "org.nope")
	assert.True(t, limits.IsInvalidTargetError(err))
	_, _, err = svc.UnsetLimit(ctx, admin.Target{}, string(limits.OrgProjects))
	assert.True(t, limits.IsInvalidTargetError(err), "no target")
	_, err = svc.ListLimits(ctx, "pro")
	assert.True(t, limits.IsInvalidTargetError(err))
}

func TestService_UnknownTargets(t *testing.T) {
	svc := newAdmin()
	ctx := t.Context()
	for _, target := range []admin.Target{{UserID: "nope"}, {ProjectID: "nope"}, {OrgID: "nope"}} {
		_, _, err := svc.UnsetLimit(ctx, target, string(limits.OrgProjects))
		assert.True(t, admin.IsTargetNotFoundError(err), "%+v: %v", target, err)
		assert.NotEmpty(t, err.Error())
	}

	broken := admin.NewService(limits.NewService(newMemStore(), limits.Config{}), failingRefs{})
	_, _, err := broken.SetLimit(ctx, admin.Target{UserID: userPublic}, string(limits.UserOrgsJoined), 1)
	require.EqualError(t, err, "db down")
	assert.False(t, admin.IsTargetNotFoundError(err))
}
