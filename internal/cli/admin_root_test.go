package cli_test

import (
	"bytes"
	"context"
	"log/slog"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"altalune.id/oagent/config"
	"altalune.id/oagent/internal/admin"
	"altalune.id/oagent/internal/boot"
	"altalune.id/oagent/internal/cli"
	"altalune.id/oagent/internal/kernel/limits"
)

type limitsApp struct {
	fakeApp
	target admin.Target
	key    string
	value  int64
	closed bool
}

func (a *limitsApp) SetLimit(_ context.Context, t admin.Target, key string, value int64) (limits.Def, int64, error) {
	a.target, a.key, a.value = t, key, value
	d, _ := limits.Lookup(limits.Key(key))
	return d, value, nil
}

func (a *limitsApp) Close(context.Context) error {
	a.closed = true
	return nil
}

func runAdminLimits(t *testing.T, app *limitsApp, args ...string) (string, bool, error) {
	t.Helper()
	booted := false
	bootFn := func(_ context.Context, _ config.Config, _ *slog.Logger, _ ...boot.Option) (cli.App, error) {
		booted = true
		return app, nil
	}
	buf := new(bytes.Buffer)
	root := cli.NewRootCmd(bootFn, nil)
	root.SetOut(buf)
	root.SetErr(buf)
	root.SetArgs(append([]string{"admin", "limits"}, args...))
	err := root.ExecuteContext(t.Context())
	if err != nil {
		cli.RenderError(root, err)
	}
	return buf.String(), booted, err
}

func TestAdminLimits_BootsTheServerGraph(t *testing.T) {
	setServeEnv(t)
	app := &limitsApp{}
	out, booted, err := runAdminLimits(t, app, "set", "org.projects", "7", "--org-id", "V1StGXR8Z5jdHi6BmyT2a", "--output", "text")
	require.NoError(t, err)
	assert.True(t, booted)
	assert.True(t, app.closed)
	assert.Equal(t, admin.Target{OrgID: "V1StGXR8Z5jdHi6BmyT2a"}, app.target)
	assert.Equal(t, int64(7), app.value)
	assert.Contains(t, out, "org.projects for org V1StGXR8Z5jdHi6BmyT2a is now 7")
}

// SECURITY: admin limits changes the database in the local config, so a remote flag must never be silently ignored.
func TestAdminLimits_RefusesRemoteFlags(t *testing.T) {
	for _, sub := range [][]string{{"list"}, {"set", "org.projects", "7", "--plan", "first"}, {"unset", "org.projects", "--plan", "first"}} {
		for _, flag := range []string{"url", "token", "token-file", "profile"} {
			t.Run(sub[0]+"/"+flag, func(t *testing.T) {
				setServeEnv(t)
				out, booted, err := runAdminLimits(t, &limitsApp{}, append(sub, "--"+flag, "x")...)
				require.Error(t, err)
				assert.False(t, booted, "the local database is never touched")
				assert.Equal(t, cli.ExitInvalidArg, cli.ExitCodeFor(err))
				assert.Contains(t, out, "admin limits "+sub[0]+" runs on the server with database access")
			})
		}
	}
}
