package cli

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/spf13/cobra"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"altalune.id/oagent/config"
	"altalune.id/oagent/internal/apiclient"
	"altalune.id/oagent/internal/auth"
)

func profileRoot(t *testing.T, cfg *config.Config, args ...string) *cobra.Command {
	t.Helper()
	root := &cobra.Command{Use: "x", SilenceUsage: true, SilenceErrors: true}
	root.PersistentFlags().String("url", "", "")
	root.PersistentFlags().String("token", "", "")
	root.PersistentFlags().String("token-file", "", "")
	root.PersistentFlags().String("profile", "", "")
	leaf := &cobra.Command{Use: "y", RunE: func(*cobra.Command, []string) error { return nil }}
	root.AddCommand(leaf)
	root.SetArgs(args)
	ctx := context.Background()
	if cfg != nil {
		ctx = context.WithValue(ctx, ctxKeyRuntime, &runtime{cfg: cfg})
	}
	require.NoError(t, root.ExecuteContext(ctx))
	return leaf
}

func clearCLIEnv(t *testing.T) {
	t.Helper()
	for _, k := range []string{"OAGENT_URL", "OAGENT_TOKEN", "OAGENT_PROFILE"} {
		t.Setenv(k, "")
	}
}

func TestProfileName(t *testing.T) {
	clearCLIEnv(t)
	assert.Equal(t, "default", profileName(profileRoot(t, nil, "y")))
	t.Setenv("OAGENT_PROFILE", "env")
	assert.Equal(t, "env", profileName(profileRoot(t, nil, "y")))
	assert.Equal(t, "flag", profileName(profileRoot(t, nil, "y", "--profile", "flag")))
}

func TestResolveURL_Order(t *testing.T) {
	cfg := &config.Config{HTTP: config.HTTPConfig{BaseURL: "http://cfg"}}
	p := &profile{URL: "http://profile"}
	tests := []struct {
		name string
		env  string
		args []string
		cfg  *config.Config
		p    *profile
		want string
	}{
		{name: "flag wins", env: "http://env", args: []string{"--url", "http://flag"}, cfg: cfg, p: p, want: "http://flag"},
		{name: "env beats profile", env: "http://env", cfg: cfg, p: p, want: "http://env"},
		{name: "profile beats config", cfg: cfg, p: p, want: "http://profile"},
		{name: "config without profile", cfg: cfg, want: "http://cfg"},
		{name: "default", want: DefaultURL},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			clearCLIEnv(t)
			t.Setenv("OAGENT_URL", tt.env)
			cmd := profileRoot(t, tt.cfg, append([]string{"y"}, tt.args...)...)
			assert.Equal(t, tt.want, resolveURL(cmd, tt.p))
		})
	}
}

func TestResolveCredential(t *testing.T) {
	now := time.Now()
	live := &profile{URL: "http://a", Session: "sess", ExpiresAt: now.Add(time.Hour)}
	tokenFile := filepath.Join(t.TempDir(), "tok")
	require.NoError(t, os.WriteFile(tokenFile, []byte("oagent_file\n"), 0o600))

	tests := []struct {
		name string
		env  string
		args []string
		url  string
		p    *profile
		want apiclient.Credential
	}{
		{name: "token flag beats everything", env: "oagent_env", args: []string{"--token", "oagent_flag", "--token-file", tokenFile}, url: "http://b", p: live, want: apiclient.Credential{Token: "oagent_flag"}},
		{name: "token file beats env", env: "oagent_env", args: []string{"--token-file", tokenFile}, url: "http://a", p: live, want: apiclient.Credential{Token: "oagent_file"}},
		{name: "env token beats profile", env: "oagent_env", url: "http://a", p: live, want: apiclient.Credential{Token: "oagent_env"}},
		{name: "profile session on its own url", url: "http://a", p: live, want: apiclient.Credential{Session: "sess"}},
		{name: "trailing slash is the same url", url: "http://a/", p: live, want: apiclient.Credential{Session: "sess"}},
		{name: "no profile is anonymous", url: "http://a"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			clearCLIEnv(t)
			t.Setenv("OAGENT_TOKEN", tt.env)
			cmd := profileRoot(t, nil, append([]string{"y"}, tt.args...)...)
			got, err := resolveCredential(cmd, tt.url, tt.p, now, tokenSource{})
			require.NoError(t, err)
			assert.Equal(t, tt.want, got)
		})
	}
}

func TestResolveCredential_OtherURLIsRefused(t *testing.T) {
	clearCLIEnv(t)
	p := &profile{URL: "http://a", Session: "sess", ExpiresAt: time.Now().Add(time.Hour)}
	got, err := resolveCredential(profileRoot(t, nil, "y", "--profile", "dev"), "http://b", p, time.Now(), tokenSource{})
	require.True(t, IsProfileHostMismatchError(err), "%v", err)
	assert.Empty(t, got)
	assert.Contains(t, err.Error(), "oagent auth login --url http://b --profile dev")
}

func TestResolveCredential_ExpiredIsRefused(t *testing.T) {
	clearCLIEnv(t)
	p := &profile{URL: "http://a", Session: "sess", ExpiresAt: time.Now().Add(-time.Minute)}
	got, err := resolveCredential(profileRoot(t, nil, "y"), "http://a", p, time.Now(), tokenSource{})
	require.True(t, IsSessionExpiredError(err), "%v", err)
	assert.Empty(t, got)
	assert.Contains(t, err.Error(), "oagent auth login")
}

func sessionConfig(t *testing.T, path string) *config.Config {
	t.Helper()
	cfg := &config.Config{}
	cfg.CLI.SessionFile = path
	return cfg
}

func TestSave_SignInAgainRevokesTheOldRefreshToken(t *testing.T) {
	clearCLIEnv(t)
	f := newTokenFixture(t)
	f.signedIn(t, "default")
	cmd := profileRoot(t, sessionConfig(t, f.store.path), "y")

	err := sessionProfiles{httpClient: f.client}.Save(cmd, auth.CLISession{URL: testAppURL, Session: "sid", ExpiresAt: time.Now().Add(time.Hour)})
	require.NoError(t, err)

	assert.Equal(t, 1, f.idp.Revocations())
	p := f.profile(t, "default")
	assert.Equal(t, "sid", p.Session)
	assert.Nil(t, p.Token)
}

func TestLogout_RevokesTheRefreshTokenThenRemovesTheProfile(t *testing.T) {
	clearCLIEnv(t)
	f := newTokenFixture(t)
	f.signedIn(t, "default")
	cmd := profileRoot(t, sessionConfig(t, f.store.path), "y")

	require.NoError(t, sessionProfiles{httpClient: f.client}.Remove(cmd))

	assert.Equal(t, 1, f.idp.Revocations())
	got, err := f.store.load("default")
	require.NoError(t, err)
	assert.Nil(t, got)
}

func TestLogout_StillRemovesTheProfileWhenRevocationFails(t *testing.T) {
	clearCLIEnv(t)
	f := newTokenFixture(t)
	f.signedIn(t, "default")
	f.traffic.revokeErr.Store(true)
	cmd := profileRoot(t, sessionConfig(t, f.store.path), "y")
	var errOut bytes.Buffer
	cmd.SetErr(&errOut)

	require.NoError(t, sessionProfiles{httpClient: f.client}.Remove(cmd))

	assert.Contains(t, errOut.String(), "warn: the refresh token was not revoked")
	got, err := f.store.load("default")
	require.NoError(t, err)
	assert.Nil(t, got)
}

func TestSetPrincipal_NeverWritesTokens(t *testing.T) {
	clearCLIEnv(t)
	f := newTokenFixture(t)
	f.signedIn(t, "default")
	cmd := profileRoot(t, sessionConfig(t, f.store.path), "y")
	sp := sessionProfiles{httpClient: f.client}

	require.NoError(t, f.store.edit(t.Context(), func(m map[string]profile) (bool, error) {
		p := m["default"]
		rotated := *p.Token
		rotated.Access, rotated.Refresh = "rotated-access", "rotated-refresh"
		p.Token = &rotated
		m["default"] = p
		return true, nil
	}))

	require.NoError(t, sp.SetPrincipal(cmd, testAppURL+"/", auth.CLIPrincipal{Email: "new@example.test", ActiveOrgSlug: "acme"}))
	p := f.profile(t, "default")
	assert.Equal(t, "rotated-access", p.Token.Access)
	assert.Equal(t, "rotated-refresh", p.Token.Refresh)
	assert.Equal(t, "new@example.test", p.Principal.Email)
	assert.Equal(t, "acme", p.Principal.ActiveOrgSlug)

	require.NoError(t, sp.SetPrincipal(cmd, "https://other.example.test", auth.CLIPrincipal{Email: "other@example.test"}))
	assert.Equal(t, "new@example.test", f.profile(t, "default").Principal.Email)
}
