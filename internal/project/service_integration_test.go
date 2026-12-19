//go:build integration

package project_test

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"altalune.id/oagent/apperror"
	"altalune.id/oagent/internal/kernel/db"
	"altalune.id/oagent/internal/kernel/tenant"
	"altalune.id/oagent/internal/org"
	"altalune.id/oagent/internal/project"
)

func TestCreate_JoinsOuterUnitOfWork(t *testing.T) {
	for _, tc := range []struct {
		name    string
		hookErr error
		want    int
	}{
		{name: "hook fails", hookErr: errors.New("after create failed"), want: 0},
		{name: "hook succeeds", want: 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newProjectFixture(t)
			unexpected := apperror.NewReporter(nil, false).Unexpected
			uow := db.NewTransactor(f.pool)
			projects := project.NewService(f.projects, uow, unexpected)
			var orgID uuid.UUID
			orgs := org.NewService(f.orgs, uow, unexpected).
				WithCreation(true).
				WithAfterCreate(func(ctx context.Context, o *org.Org) error {
					orgID = o.ID
					if _, err := projects.Create(ctx, project.CreateRequest{OrgID: o.ID, Slug: project.DefaultSlug, Name: "Default"}); err != nil {
						return err
					}
					return tc.hookErr
				})

			_, err := orgs.Create(t.Context(), org.CreateRequest{Slug: "acme", Name: "Acme"})
			if tc.hookErr != nil {
				require.Error(t, err)
			} else {
				require.NoError(t, err)
			}

			require.NotEqual(t, uuid.Nil, orgID)
			got, err := f.projects.List(tenant.Into(t.Context(), tenant.Context{OrgID: orgID}), orgID)
			require.NoError(t, err)
			assert.Len(t, got, tc.want)
		})
	}
}
