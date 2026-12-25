package config_test

import (
	"os"
	"regexp"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"altalune.id/oagent/config"
)

func published(t *testing.T, path, pattern string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	require.NoError(t, err)
	m := regexp.MustCompile(pattern).FindSubmatch(b)
	require.NotNil(t, m, path)
	return string(m[1])
}

func TestStateSecretUsable(t *testing.T) {
	sample := published(t, "../config.example.yml", `(?m)^\s*stateSecret:\s*"([^"]+)"`)
	compose := published(t, "../compose.dev.yaml", `(?m)^\s*OAGENT_HTTP_STATE_SECRET:\s*"([^"]+)"`)
	own := "0123456789012345678901234567890123456789"
	for name, tc := range map[string]struct {
		secret string
		env    config.Env
		want   bool
	}{
		"unset":                         {"", config.EnvProduction, false},
		"unset in development":          {"", config.EnvDevelopment, false},
		"own":                           {own, config.EnvProduction, true},
		"example sample":                {sample, config.EnvProduction, false},
		"padded sample":                 {"  " + sample + "\n", config.EnvProduction, false},
		"upper-case sample":             {strings.ToUpper(compose), config.EnvProduction, false},
		"only spaces":                   {"   ", config.EnvDevelopment, false},
		"example sample with no env":    {sample, "", false},
		"compose sample":                {compose, config.EnvProduction, false},
		"example sample in development": {sample, config.EnvDevelopment, true},
	} {
		t.Run(name, func(t *testing.T) {
			c := config.Config{Env: tc.env, HTTP: config.HTTPConfig{StateSecret: tc.secret}}
			assert.Equal(t, tc.want, c.StateSecretUsable())
		})
	}
}
