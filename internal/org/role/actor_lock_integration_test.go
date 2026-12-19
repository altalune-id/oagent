//go:build integration

package role_test

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"golang.org/x/sync/errgroup"

	"altalune.id/oagent/apperror"
	"altalune.id/oagent/internal/kernel/authz"
	"altalune.id/oagent/internal/kernel/db"
	"altalune.id/oagent/internal/org/member"
	"altalune.id/oagent/internal/org/role"
	"altalune.id/oagent/scope"
)

type rolesBridge struct{ roles *role.Service }

func (b rolesBridge) Role(ctx context.Context, orgID, roleID uuid.UUID) (member.CustomRole, error) {
	r, err := b.roles.Get(ctx, orgID, roleID)
	if err != nil {
		return member.CustomRole{}, err
	}
	return member.CustomRole{PublicID: r.PublicID, Name: r.Name, Permissions: r.Permissions}, nil
}

func (b rolesBridge) HoldRole(ctx context.Context, orgID, roleID uuid.UUID) (member.CustomRole, error) {
	r, err := b.roles.Hold(ctx, orgID, roleID)
	if err != nil {
		return member.CustomRole{}, err
	}
	return member.CustomRole{PublicID: r.PublicID, Name: r.Name, Permissions: r.Permissions}, nil
}

// SECURITY: a role write reads its actor's membership FOR SHARE, so a demotion in flight finishes first and the write is judged by the new role.
func TestCreate_WaitsForAnActorDemotionAndIsRefused(t *testing.T) {
	f := newPGFixture(t)
	ctx := t.Context()
	org := f.org()
	unexpected := apperror.NewReporter(nil, false).Unexpected
	uow := db.NewTransactor(f.pool)
	members := member.NewService(member.NewStore(f.pool, f.schema, ""), uow, unexpected)
	roles := role.NewService(f.store, uow, unexpected).WithActors(members)
	members.WithRoles(rolesBridge{roles: roles})

	lead := f.save(org, "Lead", scope.RoleWrite, scope.AgentRead)
	actor := uuid.New()
	f.exec(`INSERT INTO `+f.schema+`.users (id, public_id, email, created_at, updated_at) VALUES ($1, $2, $3, now(), now())`, actor, "u"+actor.String()[:12], actor.String()[:8]+"@example.com")
	f.exec(`INSERT INTO `+f.schema+`.memberships (id, public_id, org_id, user_id, role, role_id, created_at) VALUES ($1, $2, $3, $4, 'custom', $5, now())`,
		uuid.New(), "m"+actor.String()[:12], org, actor, lead.ID)

	demoting, release := make(chan struct{}), make(chan struct{})
	created := make(chan error, 1)
	var g errgroup.Group
	g.Go(func() error {
		return db.RunInTx(in(ctx, org), f.pool, func(ctx context.Context) error {
			tx, _ := db.CurrentTx(ctx)
			if _, err := tx.ExecContext(ctx, `UPDATE `+f.schema+`.memberships SET role = 'member', role_id = NULL WHERE org_id = $1 AND user_id = $2`, org, actor); err != nil {
				return err
			}
			close(demoting)
			<-release
			return nil
		})
	})
	<-demoting
	g.Go(func() error {
		_, err := roles.Create(ctx, member.Requester{UserID: actor}, org, role.Input{Name: "Viewer", Permissions: []string{scope.AgentRead}})
		created <- err
		return nil
	})
	select {
	case err := <-created:
		close(release)
		_ = g.Wait()
		t.Fatalf("the role write did not wait for the demotion: %v", err)
	case <-time.After(300 * time.Millisecond):
	}
	close(release)
	require.NoError(t, g.Wait())
	err := <-created
	assert.True(t, authz.IsForbiddenError(err), "judged by the committed member role: %v", err)
}
