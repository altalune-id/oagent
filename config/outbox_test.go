package config

import "testing"

func TestValidate_Outbox(t *testing.T) {
	for name, tc := range map[string]struct {
		mutate func(c *Config)
		check  func(t *testing.T, err error)
	}{
		"defaults ok":                   {mutate: func(*Config) {}, check: valid},
		"private hosts selfhosted prod": {mutate: func(c *Config) { c.Mode, c.Env, c.Outbox.AllowPrivateHosts = ModeSelfhosted, EnvProduction, true }, check: valid},
		"private hosts in cloud":        {mutate: func(c *Config) { c.Mode, c.Outbox.AllowPrivateHosts = ModeCloud, true }, check: invalidSetting("outbox.allowPrivateHosts")},
	} {
		t.Run(name, func(t *testing.T) {
			c := validConfig(t)
			tc.mutate(c)
			tc.check(t, c.validateOutbox())
		})
	}
}
