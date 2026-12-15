package config

import (
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
	"gopkg.in/yaml.v3"
)

func readRepoFile(t *testing.T, name string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("..", name))
	require.NoError(t, err)
	return string(b)
}

func TestCompose_KeysAreConfigKeys(t *testing.T) {
	known := map[string]bool{EnvPrefix + "_VERSION": true, EnvPrefix + "_PORT": true}
	for _, k := range WalkEnvKeys(EnvPrefix) {
		known[k.Key] = true
	}
	keyRef := regexp.MustCompile(EnvPrefix + `_[A-Z0-9_]+`)
	for _, name := range []string{"compose.yaml", "compose.env.example"} {
		for _, key := range keyRef.FindAllString(readRepoFile(t, name), -1) {
			if !known[key] {
				t.Errorf("%s names %s, which is not a config key", name, key)
			}
		}
	}
}

func TestCompose_QuickStartPassesValidation(t *testing.T) {
	var doc struct {
		Services map[string]struct {
			Environment map[string]string `yaml:"environment"`
		} `yaml:"services"`
	}
	require.NoError(t, yaml.Unmarshal([]byte(readRepoFile(t, "compose.yaml")), &doc))
	app, ok := doc.Services["oagent"]
	require.True(t, ok, "compose.yaml has no oagent service")

	require.Contains(t, app.Environment, "POSTGRES_PASSWORD", "env_file must not hand the Postgres superuser password to oagent")
	require.Empty(t, app.Environment["POSTGRES_PASSWORD"])

	quickStart := map[string]string{
		"OAGENT_AUTH_GENESIS_PASSWORD":  "quick-start-owner-password",
		"OAGENT_MAIL_FROM":              "oagent <noreply@example.com>",
		"OAGENT_MAIL_SMTP_HOST":         "smtp.example.com",
		"OAGENT_HTTP_STATE_SECRET":      strings.Repeat("ab", 32),
		"OAGENT_SECRETS_ENCRYPTION_KEY": strings.Repeat("cd", 32),
		"OAGENT_RUNTIME_TOKEN":          strings.Repeat("ef", 32),
		"POSTGRES_PASSWORD":             strings.Repeat("01", 32),
		"DB_MIGRATOR_PASSWORD":          strings.Repeat("23", 32),
		"DB_SERVICE_PASSWORD":           strings.Repeat("45", 32),
	}
	ref := regexp.MustCompile(`\$\{(\w+)(?::([-?])([^}]*))?\}`)
	envFile := map[string]string{}
	for line := range strings.Lines(readRepoFile(t, "compose.env.example")) {
		if k, v, ok := strings.Cut(strings.TrimSpace(line), "="); ok && !strings.HasPrefix(k, "#") {
			envFile[k] = v
		}
	}
	maps.Copy(envFile, quickStart)
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	for k, v := range envFile {
		t.Setenv(k, v)
	}
	for key, raw := range app.Environment {
		value := ref.ReplaceAllStringFunc(raw, func(m string) string {
			sub := ref.FindStringSubmatch(m)
			if v, ok := envFile[sub[1]]; ok && v != "" {
				return v
			}
			if sub[2] == "?" {
				t.Fatalf("compose.yaml requires %s, which the quick start does not set", sub[1])
			}
			return sub[3]
		})
		t.Setenv(key, value)
	}

	c, err := Load(missingPath(t))
	require.NoError(t, err)
	require.Equal(t, ModeSelfhosted, c.Mode)
	require.True(t, c.Env.IsProduction())
	require.Equal(t, "postgres://oagent_service:"+quickStart["DB_SERVICE_PASSWORD"]+"@postgres:5432/oagent?sslmode=disable", c.Postgres.DSN)
	require.Equal(t, "postgres://oagent_migrator:"+quickStart["DB_MIGRATOR_PASSWORD"]+"@postgres:5432/oagent?sslmode=disable", c.Postgres.Migrator.DSN)
	require.Equal(t, "oagent_owner", c.Postgres.Migrator.Role)
}
