package config

import (
	"slices"
	"strings"
)

//nolint:gochecknoglobals,gosec // the sample secrets published in config.example.yml and compose.dev.yaml, not credentials in use.
var sampleStateSecrets = []string{
	"f8e6ed3aae2d359d0ecd41f884ffc71631bb16e10cc69205da1e7767aeab9074",
	"6f1c0a3e2b9d4f7a8c5e1d0b3a6f9c2e4d7b0a1c3e5f7a9b2d4c6e8f0a1b3c5d",
}

// StateSecretUsable reports whether http.stateSecret may sign widget tokens: it is set, and outside development not a published sample.
func (c Config) StateSecretUsable() bool {
	s := strings.TrimSpace(c.HTTP.StateSecret)
	sample := slices.ContainsFunc(sampleStateSecrets, func(v string) bool { return strings.EqualFold(s, v) })
	return s != "" && (c.Env == EnvDevelopment || !sample)
}
