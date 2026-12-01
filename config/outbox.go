package config

import "time"

// OutboxConfig tunes the webhook outbox dispatch worker.
type OutboxConfig struct {
	IdlePoll time.Duration `yaml:"idlePoll" mapstructure:"idlePoll" validate:"omitempty,gte=1s"`
	// AllowPrivateHosts lets a production self-hosted deploy deliver webhooks to private or loopback addresses.
	AllowPrivateHosts bool `yaml:"allowPrivateHosts" mapstructure:"allowPrivateHosts"`
}

func (c *Config) validateOutbox() error {
	if c.Outbox.AllowPrivateHosts && c.Mode == ModeCloud {
		return &InvalidSettingError{Key: "outbox.allowPrivateHosts", Reason: "is for self-hosted oagent only"}
	}
	return nil
}
