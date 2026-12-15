package config

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestLoad_ComplianceDefaults(t *testing.T) {
	c := validConfig(t)
	assert.Empty(t, c.Compliance.TermsURL)
	assert.Empty(t, c.Compliance.PrivacyURL)
}

func TestLoad_ComplianceFromEnv(t *testing.T) {
	t.Setenv("OAGENT_COMPLIANCE_TERMS_URL", "https://example.com/terms")
	t.Setenv("OAGENT_COMPLIANCE_PRIVACY_URL", "https://example.com/privacy")
	c := validConfig(t)
	assert.Equal(t, "https://example.com/terms", c.Compliance.TermsURL)
	assert.Equal(t, "https://example.com/privacy", c.Compliance.PrivacyURL)
}

func TestValidate_ComplianceURLs(t *testing.T) {
	c := validConfig(t)
	c.Compliance.TermsURL = "not a url"
	require.Error(t, c.Validate())

	c = validConfig(t)
	c.Compliance.PrivacyURL = "::"
	require.Error(t, c.Validate())
}

func TestLoad_RequireAcceptance(t *testing.T) {
	assert.False(t, validConfig(t).Compliance.RequireAcceptance)
	t.Setenv("OAGENT_COMPLIANCE_REQUIRE_ACCEPTANCE", "true")
	assert.True(t, validConfig(t).Compliance.RequireAcceptance)
}

func TestValidate_TermsUpdatedAt(t *testing.T) {
	c := validConfig(t)
	c.Compliance.TermsUpdatedAt = "2026-10-01"
	require.NoError(t, c.Validate())
	assert.Equal(t, time.Date(2026, 10, 1, 0, 0, 0, 0, time.UTC), c.Compliance.TermsUpdated())

	c.Compliance.TermsUpdatedAt = "1 Oct 2026"
	require.Error(t, c.Validate())

	c.Compliance.TermsUpdatedAt = time.Now().UTC().AddDate(0, 0, 2).Format(time.DateOnly)
	err := c.Validate()
	require.Error(t, err, "a future date would send everyone back to /welcome forever")
	assert.Contains(t, err.Error(), "compliance.termsUpdatedAt")

	c.Compliance.TermsUpdatedAt = ""
	require.NoError(t, c.Validate())
	assert.True(t, c.Compliance.TermsUpdated().IsZero())
}

func TestLoad_TermsUpdatedAtFromEnv(t *testing.T) {
	t.Setenv("OAGENT_COMPLIANCE_TERMS_UPDATED_AT", "2026-09-30")
	assert.Equal(t, "2026-09-30", validConfig(t).Compliance.TermsUpdatedAt)
}

func TestLoad_ContactEmailFromEnv(t *testing.T) {
	assert.Empty(t, validConfig(t).Compliance.ContactEmail)
	t.Setenv("OAGENT_COMPLIANCE_CONTACT_EMAIL", "help@example.com")
	assert.Equal(t, "help@example.com", validConfig(t).Compliance.ContactEmail)
}

func TestValidate_ContactEmail(t *testing.T) {
	cloud := func(mutate func(c *Config)) error {
		c := validConfig(t)
		oidcOn(c)
		c.Mode = ModeCloud
		mutate(c)
		return c.Validate()
	}
	for name, tc := range map[string]struct {
		mutate func(c *Config)
		check  func(t *testing.T, err error)
	}{
		"cloud built-in pages without a contact": {func(*Config) {}, missingSetting("compliance.contactEmail")},
		"cloud built-in privacy page only":       {func(c *Config) { c.Compliance.TermsURL = "https://example.com/terms" }, missingSetting("compliance.contactEmail")},
		"cloud with a contact":                   {func(c *Config) { c.Compliance.ContactEmail = "help@example.com" }, valid},
		"cloud external pages": {func(c *Config) {
			c.Compliance.TermsURL, c.Compliance.PrivacyURL = "https://example.com/terms", "https://example.com/privacy"
		}, valid},
	} {
		t.Run(name, func(t *testing.T) { tc.check(t, cloud(tc.mutate)) })
	}

	c := validConfig(t)
	require.NoError(t, c.Validate(), "selfhosted may leave it unset")
	c.Compliance.ContactEmail = "not an email"
	invalidSetting("compliance.contactEmail")(t, c.Validate())
}
