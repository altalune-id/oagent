package channel

import (
	"context"
	"errors"
	"go/ast"
	"go/parser"
	"go/token"
	"path/filepath"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"altalune.id/oagent/apperror"
	"altalune.id/oagent/internal/oauthgrant"
	"altalune.id/oagent/sealer"
)

func TestDeviceKey_OpensTheSealedKey(t *testing.T) {
	key, err := sealer.GenerateKey()
	require.NoError(t, err)
	sl, err := sealer.New(key)
	require.NoError(t, err)
	c := &Connection{ID: uuid.New(), OrgID: uuid.New()}
	c.DeviceKeySealed, err = seal(sl, c, slotDeviceKey, "owk_device")
	require.NoError(t, err)
	got, err := (&Service{sealer: sl}).deviceKey(t.Context(), c)
	require.NoError(t, err)
	assert.Equal(t, "owk_device", got)

	_, err = (&Service{sealer: sealer.Disabled()}).deviceKey(t.Context(), c)
	assert.True(t, IsSecretsUnavailableError(err), "the caller still sees the same error: %v", err)
}

// SECURITY: a second place that opens the device key would skip whatever the one resolution point does.
func TestDeviceKey_IsTheOnlyPlaceTheKeyIsOpened(t *testing.T) {
	files, err := filepath.Glob("*.go")
	require.NoError(t, err)
	openers := map[string]int{}
	for _, f := range files {
		if strings.HasSuffix(f, "_test.go") {
			continue
		}
		file, err := parser.ParseFile(token.NewFileSet(), f, nil, 0)
		require.NoError(t, err)
		for _, d := range file.Decls {
			fn, ok := d.(*ast.FuncDecl)
			if !ok || fn.Body == nil {
				continue
			}
			ast.Inspect(fn.Body, func(n ast.Node) bool {
				call, ok := n.(*ast.CallExpr)
				if !ok {
					return true
				}
				if id, ok := call.Fun.(*ast.Ident); !ok || id.Name != "open" {
					return true
				}
				for _, arg := range call.Args {
					if a, ok := arg.(*ast.Ident); ok && a.Name == "slotDeviceKey" {
						openers[fn.Name.Name]++
					}
				}
				return true
			})
		}
	}
	assert.Equal(t, map[string]int{"deviceKey": 1}, openers)
}

type stubGrants struct {
	token     string
	err       error
	targets   []oauthgrant.Target
	resources []string
}

func (g *stubGrants) AccessToken(_ context.Context, t oauthgrant.Target, resource string) (string, error) {
	g.targets, g.resources = append(g.targets, t), append(g.resources, resource)
	return g.token, g.err
}

func (*stubGrants) Find(context.Context, oauthgrant.Target) (*oauthgrant.View, error) {
	return nil, nil
}
func (*stubGrants) Revoke(context.Context, oauthgrant.Target, oauthgrant.Reason) error { return nil }
func (*stubGrants) Delete(context.Context, oauthgrant.Target) error                    { return nil }

func tokenConn() *Connection {
	return &Connection{ID: uuid.New(), OrgID: uuid.New(), BaseURL: "https://wa.example", CredentialKind: CredentialToken}
}

// SECURITY: a second place that asks the grant for a token would skip whatever the one resolution point does.
func TestDeviceKey_IsTheOnlyPlaceAGrantTokenIsRequested(t *testing.T) {
	assert.Equal(t, map[string]int{"deviceKey": 1}, callersOf(t, "AccessToken"))
}

func callersOf(t *testing.T, name string) map[string]int {
	t.Helper()
	files, err := filepath.Glob("*.go")
	require.NoError(t, err)
	out := map[string]int{}
	for _, f := range files {
		if strings.HasSuffix(f, "_test.go") {
			continue
		}
		file, err := parser.ParseFile(token.NewFileSet(), f, nil, 0)
		require.NoError(t, err)
		for _, d := range file.Decls {
			fn, ok := d.(*ast.FuncDecl)
			if !ok || fn.Body == nil {
				continue
			}
			ast.Inspect(fn.Body, func(n ast.Node) bool {
				if call, ok := n.(*ast.CallExpr); ok {
					switch f := call.Fun.(type) {
					case *ast.Ident:
						if f.Name == name {
							out[fn.Name.Name]++
						}
					case *ast.SelectorExpr:
						if f.Sel.Name == name {
							out[fn.Name.Name]++
						}
					}
				}
				return true
			})
		}
	}
	return out
}

func TestDeviceKey_TokenAsksTheGrant(t *testing.T) {
	g := &stubGrants{token: "at-1"}
	c := tokenConn()
	got, err := (&Service{grants: g}).deviceKey(t.Context(), c)
	require.NoError(t, err)
	assert.Equal(t, "at-1", got)
	assert.Equal(t, []oauthgrant.Target{{Kind: oauthgrant.TargetChannelConnection, ID: c.ID}}, g.targets)
	assert.Equal(t, []string{"https://wa.example/api"}, g.resources)
}

func TestDeviceKey_ReconnectNeeded(t *testing.T) {
	cause := &oauthgrant.ReconnectNeededError{Reason: oauthgrant.ReasonURLChanged}
	_, err := (&Service{grants: &stubGrants{err: cause}}).deviceKey(t.Context(), tokenConn())
	e, ok := errors.AsType[*ReconnectNeededError](err)
	require.True(t, ok, "%v", err)
	assert.Equal(t, "url_changed", e.Reason)
	app := e.ToAppError()
	assert.Equal(t, apperror.CodeConnectionReconnectNeeded, app.Code())
	assert.Equal(t, "url_changed", app.Meta()["reason"])

	_, err = (&Service{}).deviceKey(t.Context(), tokenConn())
	e, ok = errors.AsType[*ReconnectNeededError](err)
	require.True(t, ok, "no grants at all reads as an ended sign-in: %v", err)
	assert.Equal(t, "issuer_changed", e.Reason)
}

func TestDeviceKey_TransientIsTokenUnavailable(t *testing.T) {
	var reported []error
	for _, cause := range []error{&oauthgrant.BusyError{}, errors.New("refresh failed")} {
		svc := &Service{
			grants: &stubGrants{err: cause}, sealer: sealer.Disabled(),
			unexpected: func(_ context.Context, _ string, err error, _ ...any) *apperror.AppError {
				reported = append(reported, err)
				return nil
			},
		}
		_, err := svc.OpenSecrets(t.Context(), tokenConn())
		require.True(t, IsTokenUnavailableError(err), "%v", err)
		e, _ := errors.AsType[*TokenUnavailableError](err)
		assert.Equal(t, apperror.CodeConnectionTokenUnavailable, e.ToAppError().Code())
	}
	assert.Empty(t, reported, "an expected error never reaches the unexpected reporter")
}
