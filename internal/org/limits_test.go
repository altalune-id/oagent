package org_test

import (
	"context"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"altalune.id/oagent/internal/kernel/limits"
	"altalune.id/oagent/internal/org"
	"altalune.id/oagent/internal/testutil/fakes"
)

type staffSet map[uuid.UUID]bool

func (s staffSet) IsStaff(_ context.Context, userID uuid.UUID) (bool, error) { return s[userID], nil }

func TestCreate_RefusesSecondCreatedOrg(t *testing.T) {
	creator := uuid.New()
	store := &fakes.OrgStore{Created: map[uuid.UUID]int64{creator: 1}}
	lim := &fakes.Limits{Max: map[limits.Key]int64{limits.UserOrgsCreated: 1}}
	svc := org.NewService(store, fakes.Transactor{}, testUnexpected()).WithLimits(lim).WithStaffLookup(staffSet{})

	for _, slug := range []string{"acme", ""} {
		_, err := svc.Create(t.Context(), org.CreateRequest{Slug: slug, Name: "Acme", CreatedBy: creator})
		require.True(t, limits.IsReachedError(err), "slug %q: %v", slug, err)
	}
	assert.Nil(t, store.Saved, "nothing is saved")
	assert.Contains(t, lim.Locked, limits.Subject{Kind: limits.SubjectUser, ID: creator})

	other := uuid.New()
	_, err := svc.Create(t.Context(), org.CreateRequest{Slug: "first", Name: "First", CreatedBy: other})
	require.NoError(t, err, "a person under the limit creates")
}

func TestCreate_StaffExempt(t *testing.T) {
	staff := uuid.New()
	store := &fakes.OrgStore{Created: map[uuid.UUID]int64{staff: 3}}
	lim := &fakes.Limits{Max: map[limits.Key]int64{limits.UserOrgsCreated: 1}}
	svc := org.NewService(store, fakes.Transactor{}, testUnexpected()).WithLimits(lim).WithStaffLookup(staffSet{staff: true})

	_, err := svc.Create(t.Context(), org.CreateRequest{Slug: "acme", Name: "Acme", CreatedBy: staff})
	require.NoError(t, err)
	assert.NotContains(t, lim.Checked, limits.UserOrgsCreated)
}

func TestCreate_NoCreatorIsNotCounted(t *testing.T) {
	lim := &fakes.Limits{Max: map[limits.Key]int64{limits.UserOrgsCreated: 0}}
	svc := org.NewService(&fakes.OrgStore{}, fakes.Transactor{}, testUnexpected()).WithLimits(lim)
	_, err := svc.Create(t.Context(), org.CreateRequest{Slug: "acme", Name: "Acme"})
	require.NoError(t, err)
	assert.Empty(t, lim.Checked)
}
