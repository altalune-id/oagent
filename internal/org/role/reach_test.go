package role_test

import (
	"context"
	"testing"

	"connectrpc.com/connect"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	rolev1 "altalune.id/oagent/gen/go/role/v1"
	"altalune.id/oagent/internal/kernel/session"
	"altalune.id/oagent/scope"
)

// SECURITY: a role of another org answers the same not-found as an unknown id, and nothing changes.
func TestRoleReach_IDOnlyRPCs(t *testing.T) {
	f := newCPFixture(t)
	r, pub := f.seed("Viewer", scope.AgentRead)
	other := uuid.New()
	f.ids.Org(other)
	ctx := context.Background()

	for name, p := range map[string]session.Principal{
		"person of another org": personIn(f.owner.UserID, other),
		"key of another org":    {Source: session.SourceAPIKey, KeyID: uuid.New(), ActiveOrgID: other, AllProjects: true, Scopes: []string{"*"}},
		"no principal":          {},
	} {
		t.Run(name, func(t *testing.T) {
			c := f.client(p)
			for _, id := range []string{pub, r.ID.String()} {
				_, err := c.UpdateRole(ctx, connect.NewRequest(&rolev1.UpdateRoleRequest{Id: id, Name: "Mine", Permissions: []string{scope.OrgWrite}}))
				assert.Contains(t, []connect.Code{connect.CodeNotFound, connect.CodeInvalidArgument}, connect.CodeOf(err), "update %s", id)
				_, err = c.DeleteRole(ctx, connect.NewRequest(&rolev1.DeleteRoleRequest{Id: id}))
				assert.Contains(t, []connect.Code{connect.CodeNotFound, connect.CodeInvalidArgument}, connect.CodeOf(err), "delete %s", id)
			}
			_, err := c.UpdateRole(ctx, connect.NewRequest(&rolev1.UpdateRoleRequest{Id: pub, Name: "Mine", Permissions: []string{scope.OrgWrite}}))
			assert.Equal(t, connect.CodeNotFound, connect.CodeOf(err), "the public id of another org's role")
			_, err = c.ListRoles(ctx, connect.NewRequest(&rolev1.ListRolesRequest{OrgId: f.ids.Org(f.org)}))
			assert.Equal(t, connect.CodeNotFound, connect.CodeOf(err), "list")
		})
	}
	got, err := f.svc.Get(ctx, f.org, r.ID)
	require.NoError(t, err)
	assert.Equal(t, "Viewer", got.Name)
	assert.Empty(t, f.store.Deleted)
}
