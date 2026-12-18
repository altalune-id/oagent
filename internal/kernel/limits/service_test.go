package limits_test

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"altalune.id/oagent/apperror"
	"altalune.id/oagent/internal/kernel/db"
	"altalune.id/oagent/internal/kernel/limits"
)

type override struct {
	sub limits.Subject
	key limits.Key
}

type fakeStore struct {
	plan      map[limits.Key]int64
	overrides map[override]int64
	locked    []limits.Subject
	lockErr   error
	err       error
	setPlans  []limits.PlanEntry
	setOver   []limits.Override
	cleared   []limits.Key
}

func newFakeStore() *fakeStore {
	return &fakeStore{plan: map[limits.Key]int64{}, overrides: map[override]int64{}}
}

func (f *fakeStore) Resolve(_ context.Context, key limits.Key, sub limits.Subject) (int64, bool, error) {
	if f.err != nil {
		return 0, false, f.err
	}
	if v, ok := f.overrides[override{sub, key}]; ok {
		return v, true, nil
	}
	v, ok := f.plan[key]
	return v, ok, nil
}

func (f *fakeStore) Lock(_ context.Context, subs []limits.Subject) error {
	f.locked = append(f.locked, subs...)
	return f.lockErr
}

func (f *fakeStore) SetPlan(_ context.Context, plan string, key limits.Key, value int64, _ uuid.UUID) error {
	f.setPlans = append(f.setPlans, limits.PlanEntry{Plan: plan, Key: key, Value: value})
	return f.err
}

func (f *fakeStore) ClearPlan(_ context.Context, _ string, key limits.Key) error {
	f.cleared = append(f.cleared, key)
	return f.err
}

func (f *fakeStore) SetOverride(_ context.Context, sub limits.Subject, key limits.Key, value int64, _ uuid.UUID) error {
	f.setOver = append(f.setOver, limits.Override{Subject: sub, Key: key, Value: value})
	return f.err
}

func (f *fakeStore) ClearOverride(_ context.Context, _ limits.Subject, key limits.Key) error {
	f.cleared = append(f.cleared, key)
	return f.err
}

func (f *fakeStore) ListPlan(context.Context, string) ([]limits.PlanEntry, error) {
	return f.setPlans, f.err
}

func (f *fakeStore) ListOverrides(context.Context) ([]limits.Override, error) {
	return f.setOver, f.err
}

func org() limits.Subject { return limits.Subject{Kind: limits.SubjectOrg, ID: uuid.New()} }

func TestPlans_OnlyFirstAtLaunch(t *testing.T) {
	assert.Equal(t, []string{limits.DefaultPlan}, limits.Plans())
	assert.Equal(t, "first", limits.DefaultPlan)
}

func TestCatalogue_LaunchValues(t *testing.T) {
	want := map[limits.Key][3]any{
		limits.UserOrgsCreated: {limits.SubjectUser, int64(1), limits.Unlimited},
		limits.UserOrgsJoined:  {limits.SubjectUser, int64(5), limits.Unlimited},
		limits.OrgMembers:      {limits.SubjectOrg, int64(5), limits.Unlimited},
		limits.OrgProjects:     {limits.SubjectOrg, int64(4), limits.Unlimited},
		limits.OrgCustomRoles:  {limits.SubjectOrg, int64(10), limits.Unlimited},
		limits.ProjectAgents:   {limits.SubjectProject, int64(5), limits.Unlimited},
	}
	require.Len(t, limits.Catalogue(), len(want))
	for _, d := range limits.Catalogue() {
		w, ok := want[d.Key]
		require.True(t, ok, d.Key)
		assert.Equal(t, w[0], d.Subject, d.Key)
		assert.Equal(t, w[1], d.Cloud, d.Key)
		assert.Equal(t, w[2], d.SelfHosted, d.Key)
		assert.Equal(t, limits.Count, d.Kind, d.Key)
		got, ok := limits.Lookup(d.Key)
		require.True(t, ok)
		assert.Equal(t, d, got)
	}
	_, ok := limits.Lookup("nope")
	assert.False(t, ok)
}

func TestCheck_OverrideThenPlanThenDefault(t *testing.T) {
	ctx := t.Context()
	store := newFakeStore()
	svc := limits.NewService(store, limits.Config{Cloud: true, Contact: "help@example.com"})
	sub := org()

	require.NoError(t, svc.Check(ctx, limits.OrgProjects, sub, 3))
	err := svc.Check(ctx, limits.OrgProjects, sub, 4)
	re, ok := errors.AsType[*limits.ReachedError](err)
	require.True(t, ok, "the cloud default of 4 refuses the fifth")
	assert.Equal(t, int64(4), re.Max)
	assert.Equal(t, limits.ReasonLimit, re.Reason)
	assert.True(t, limits.IsReachedError(err))

	store.plan[limits.OrgProjects] = 6
	require.NoError(t, svc.Check(ctx, limits.OrgProjects, sub, 5), "the plan row beats the default")
	v, err := svc.Effective(ctx, limits.OrgProjects, sub)
	require.NoError(t, err)
	assert.Equal(t, int64(6), v)

	store.overrides[override{sub, limits.OrgProjects}] = 2
	require.Error(t, svc.Check(ctx, limits.OrgProjects, sub, 2), "the override beats the plan")
	require.NoError(t, svc.Check(ctx, limits.OrgProjects, org(), 5), "another org keeps the plan")

	store.overrides[override{sub, limits.OrgProjects}] = limits.Unlimited
	require.NoError(t, svc.Check(ctx, limits.OrgProjects, sub, 1_000_000))
}

func TestCheck_SelfhostedUnlimited(t *testing.T) {
	svc := limits.NewService(newFakeStore(), limits.Config{})
	for _, d := range limits.Catalogue() {
		require.NoError(t, svc.Check(t.Context(), d.Key, limits.Subject{Kind: d.Subject, ID: uuid.New()}, 1_000_000), d.Key)
	}
}

func TestCheck_UnknownKey(t *testing.T) {
	svc := limits.NewService(newFakeStore(), limits.Config{Cloud: true})
	err := svc.Check(t.Context(), "org.nope", org(), 0)
	it, ok := errors.AsType[*limits.InvalidTargetError](err)
	require.True(t, ok)
	assert.Equal(t, limits.TargetUnknownKey, it.Reason)
	_, err = svc.Effective(t.Context(), "org.nope", org())
	assert.True(t, limits.IsInvalidTargetError(err))
}

func TestCheck_StoreErrorWrapped(t *testing.T) {
	store := newFakeStore()
	boom := errors.New("boom")
	store.err = boom
	svc := limits.NewService(store, limits.Config{Cloud: true})
	require.ErrorIs(t, svc.Check(t.Context(), limits.OrgProjects, org(), 0), boom)
}

func TestLock_RefusesOutsideUnitOfWork(t *testing.T) {
	store := newFakeStore()
	svc := limits.NewService(store, limits.Config{Cloud: true})
	err := svc.Lock(t.Context(), org())
	_, ok := errors.AsType[*limits.NoUnitOfWorkError](err)
	require.True(t, ok)
	assert.Empty(t, store.locked)
}

func TestLock_SortsUserOrgProject(t *testing.T) {
	store := newFakeStore()
	svc := limits.NewService(store, limits.Config{Cloud: true})
	user := limits.Subject{Kind: limits.SubjectUser, ID: uuid.New()}
	o := org()
	project := limits.Subject{Kind: limits.SubjectProject, ID: uuid.New()}
	ctx := db.ContextWithTx(t.Context(), nil)
	require.NoError(t, svc.Lock(ctx, project, o, user))
	assert.Equal(t, []limits.Subject{user, o, project}, store.locked)

	boom := errors.New("boom")
	store.lockErr = boom
	require.ErrorIs(t, svc.Lock(ctx, o), boom)
}

func TestSet_ValidatesTarget(t *testing.T) {
	ctx := t.Context()
	store := newFakeStore()
	svc := limits.NewService(store, limits.Config{Cloud: true})
	reason := func(err error) limits.TargetReason {
		t.Helper()
		it, ok := errors.AsType[*limits.InvalidTargetError](err)
		require.True(t, ok, err)
		return it.Reason
	}
	user := limits.Subject{Kind: limits.SubjectUser, ID: uuid.New()}

	assert.Equal(t, limits.TargetUnknownKey, reason(svc.SetPlan(ctx, limits.DefaultPlan, "nope", 1, uuid.Nil)))
	assert.Equal(t, limits.TargetUnknownPlan, reason(svc.SetPlan(ctx, "pro", limits.OrgProjects, 1, uuid.Nil)))
	assert.Equal(t, limits.TargetUnknownPlan, reason(svc.ClearPlan(ctx, "pro", limits.OrgProjects)))
	assert.Equal(t, limits.TargetUnknownKey, reason(svc.ClearPlan(ctx, limits.DefaultPlan, "nope")))
	assert.Equal(t, limits.TargetUnknownPlan, reason(func() error { _, err := svc.ListPlan(ctx, "pro"); return err }()))
	assert.Equal(t, limits.TargetSubject, reason(svc.SetOverride(ctx, user, limits.OrgProjects, 1, uuid.Nil)))
	assert.Equal(t, limits.TargetSubject, reason(svc.ClearOverride(ctx, user, limits.OrgProjects)))
	assert.Equal(t, limits.TargetUnknownKey, reason(svc.SetOverride(ctx, user, "nope", 1, uuid.Nil)))
	assert.Empty(t, store.setPlans)
	assert.Empty(t, store.setOver)

	require.NoError(t, svc.SetPlan(ctx, limits.DefaultPlan, limits.OrgProjects, 7, uuid.Nil))
	require.NoError(t, svc.SetOverride(ctx, user, limits.UserOrgsJoined, limits.Unlimited, uuid.Nil))
	require.NoError(t, svc.ClearPlan(ctx, limits.DefaultPlan, limits.OrgProjects))
	require.NoError(t, svc.ClearOverride(ctx, user, limits.UserOrgsJoined))
	plan, err := svc.ListPlan(ctx, limits.DefaultPlan)
	require.NoError(t, err)
	assert.Equal(t, []limits.PlanEntry{{Plan: limits.DefaultPlan, Key: limits.OrgProjects, Value: 7}}, plan)
	overrides, err := svc.ListOverrides(ctx)
	require.NoError(t, err)
	assert.Equal(t, []limits.Override{{Subject: user, Key: limits.UserOrgsJoined, Value: limits.Unlimited}}, overrides)
}

func TestDefault_FollowsMode(t *testing.T) {
	cloud := limits.NewService(newFakeStore(), limits.Config{Cloud: true})
	self := limits.NewService(newFakeStore(), limits.Config{})
	v, err := cloud.Default(limits.OrgProjects)
	require.NoError(t, err)
	assert.Equal(t, int64(4), v)
	v, err = self.Default(limits.OrgProjects)
	require.NoError(t, err)
	assert.Equal(t, limits.Unlimited, v)
	_, err = cloud.Default("org.nope")
	assert.True(t, limits.IsInvalidTargetError(err))
}

func TestListPlan_UnknownPlanNamesIt(t *testing.T) {
	svc := limits.NewService(newFakeStore(), limits.Config{Cloud: true})
	_, err := svc.ListPlan(t.Context(), "pro")
	it, ok := errors.AsType[*limits.InvalidTargetError](err)
	require.True(t, ok)
	assert.Equal(t, "pro", it.Plan)
	ae, ok := apperror.AsAppError(err)
	require.True(t, ok)
	assert.Equal(t, "pro", ae.Meta()["plan"])
}
