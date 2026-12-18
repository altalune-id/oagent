package role_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"connectrpc.com/connect"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	rolev1 "altalune.id/oagent/gen/go/role/v1"
	rolev1connect "altalune.id/oagent/gen/go/role/v1/rolev1connect"
	"altalune.id/oagent/internal/controlplane"
	"altalune.id/oagent/internal/kernel/session"
	"altalune.id/oagent/internal/org/role"
	"altalune.id/oagent/internal/testutil/fakes"
	"altalune.id/oagent/scope"
)

type cpFixture struct {
	*fixture
	t   *testing.T
	ids *fakes.PublicIDs
}

func newCPFixture(t *testing.T) *cpFixture {
	return &cpFixture{fixture: newFixture(t, true), t: t, ids: fakes.NewPublicIDs()}
}

func (f *cpFixture) client(p session.Principal) rolev1connect.RoleServiceClient {
	f.t.Helper()
	_, handler := rolev1connect.NewRoleServiceHandler(role.NewControlPlane(f.svc, f.ids),
		connect.WithInterceptors(controlplane.Wrap(nil), principalInterceptor(p)))
	ts := httptest.NewServer(handler)
	f.t.Cleanup(ts.Close)
	return rolev1connect.NewRoleServiceClient(http.DefaultClient, ts.URL)
}

func (f *cpFixture) seed(name string, perms ...string) (*role.Role, string) {
	f.t.Helper()
	r, err := f.svc.Create(context.Background(), f.owner, f.org, role.Input{Name: name, Permissions: perms})
	require.NoError(f.t, err)
	return r, f.ids.Role(r.ID, r.OrgID)
}

func principalInterceptor(p session.Principal) connect.UnaryInterceptorFunc {
	return func(next connect.UnaryFunc) connect.UnaryFunc {
		return func(ctx context.Context, req connect.AnyRequest) (connect.AnyResponse, error) {
			if p.Source != "" {
				ctx = session.PrincipalInto(ctx, p)
			}
			return next(ctx, req)
		}
	}
}

func personIn(userID, orgID uuid.UUID) session.Principal {
	return session.Principal{Source: session.SourceLocal, UserID: userID, ActiveOrgID: orgID, Scopes: []string{"*"}}
}

func TestRoleService_CreateListUpdateDelete(t *testing.T) {
	f := newCPFixture(t)
	orgPub := f.ids.Org(f.org)
	c := f.client(personIn(f.owner.UserID, f.org))
	ctx := context.Background()

	created, err := c.CreateRole(ctx, connect.NewRequest(&rolev1.CreateRoleRequest{
		OrgId: orgPub, Name: "Viewer", Description: "Reads", Permissions: []string{scope.AgentRead},
	}))
	require.NoError(t, err)
	got := created.Msg.GetRole()
	assert.Equal(t, orgPub, got.GetOrgId())
	assert.Equal(t, []string{scope.AgentRead}, got.GetPermissions())
	r, err := f.store.Find(ctx, f.org, func() uuid.UUID {
		list, _ := f.svc.List(ctx, f.org)
		return list[0].ID
	}())
	require.NoError(t, err)
	assert.Equal(t, r.PublicID, got.GetId(), "the public id goes on the wire")

	f.store.Holders[r.ID] = 2
	list, err := c.ListRoles(ctx, connect.NewRequest(&rolev1.ListRolesRequest{OrgId: orgPub}))
	require.NoError(t, err)
	require.Len(t, list.Msg.GetRoles(), 1)
	assert.Equal(t, int64(2), list.Msg.GetRoles()[0].GetMemberCount())

	f.ids.Role(r.ID, r.OrgID)
	upd, err := c.UpdateRole(ctx, connect.NewRequest(&rolev1.UpdateRoleRequest{Id: f.ids.Role(r.ID, r.OrgID), Name: "Reader", Permissions: []string{scope.ProjectRead}}))
	require.NoError(t, err)
	assert.Equal(t, "Reader", upd.Msg.GetRole().GetName())

	_, err = c.DeleteRole(ctx, connect.NewRequest(&rolev1.DeleteRoleRequest{Id: f.ids.Role(r.ID, r.OrgID)}))
	assert.Equal(t, connect.CodeFailedPrecondition, connect.CodeOf(err), "ROL003 while held")
	f.store.Holders[r.ID] = 0
	_, err = c.DeleteRole(ctx, connect.NewRequest(&rolev1.DeleteRoleRequest{Id: f.ids.Role(r.ID, r.OrgID)}))
	require.NoError(t, err)
}

func TestRoleService_KeysNeverWrite(t *testing.T) {
	f := newCPFixture(t)
	key := session.Principal{Source: session.SourceAPIKey, KeyID: uuid.New(), ActiveOrgID: f.org, AllProjects: true, Scopes: []string{"*"}}
	_, err := f.client(key).CreateRole(context.Background(), connect.NewRequest(&rolev1.CreateRoleRequest{
		OrgId: f.ids.Org(f.org), Name: "Viewer", Permissions: []string{scope.AgentRead},
	}))
	assert.Equal(t, connect.CodePermissionDenied, connect.CodeOf(err))
}
