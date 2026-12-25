package config

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"altalune.id/oagent/password"
)

func valid(t *testing.T, err error) {
	t.Helper()
	assert.NoError(t, err)
}

func devConsole(c *Config) {
	c.Env = EnvDevelopment
	c.Mail.Driver = MailDriverConsole
}

func redisFeature(c *Config) {
	c.RateLimit.Driver = RateLimitDriverRedis
	c.RateLimit.Auth.Enabled = true
	c.Redis.URL = "redis://localhost:6379/0"
}

func TestValidate_EveryRule(t *testing.T) {
	type rule struct {
		name   string
		mutate func(c *Config)
		check  func(t *testing.T, err error)
	}
	rules := []rule{
		{"mode selfhosted", func(c *Config) { c.Mode = ModeSelfhosted }, valid},
		{"mode unknown", func(c *Config) { c.Mode = "bogus" }, invalidSetting("mode")},
		{"mode empty", func(c *Config) { c.Mode = "" }, missingSetting("mode")},
		{"env development", func(c *Config) { c.Env = EnvDevelopment }, valid},
		{"env unknown", func(c *Config) { c.Env = "staging" }, invalidSetting("env")},
		{"http.addr set", func(c *Config) { c.HTTP.Addr = ":1" }, valid},
		{"http.addr empty", func(c *Config) { c.HTTP.Addr = "" }, missingSetting("http.addr")},
		{"http.baseURL not a url", func(c *Config) { c.HTTP.BaseURL = "not a url" }, invalidSetting("http.baseURL")},
		{"http.baseURL empty with smtp", func(c *Config) { c.HTTP.BaseURL = "" }, missingSetting("http.baseURL")},
		{"http.baseURL empty with console", func(c *Config) { devConsole(c); c.HTTP.BaseURL = "" }, valid},
		{"http.trustedProxyHops 2", func(c *Config) { c.HTTP.TrustedProxyHops = 2 }, valid},
		{"http.trustedProxyHops negative", func(c *Config) { c.HTTP.TrustedProxyHops = -1 }, invalidSetting("http.trustedProxyHops")},
		{"http.clientIPHeader X-Real-Ip", func(c *Config) { c.HTTP.ClientIPHeader = "X-Real-Ip" }, valid},
		{"http.clientIPHeader not a header name", func(c *Config) { c.HTTP.ClientIPHeader = "X Real:Ip" }, invalidSetting("http.clientIPHeader")},
		{"http.stateSecret short", func(c *Config) { c.HTTP.StateSecret = "short" }, invalidSetting("http.stateSecret")},
		{"http.stateSecret empty in production", func(c *Config) { c.HTTP.StateSecret = "" }, missingSetting("http.stateSecret")},
		{"http.stateSecret empty in development", func(c *Config) { c.Env = EnvDevelopment; c.HTTP.StateSecret = "" }, valid},
		{"widget.embedHost a host", func(c *Config) { c.Widget.EmbedHost = "chat.example.com" }, valid},
		{"widget.embedHost a URL", func(c *Config) { c.Widget.EmbedHost = "https://chat.example.com" }, invalidSetting("widget.embedHost")},
		{"install.token 32", func(c *Config) { c.Install.Token = testStateSecret[:32] }, valid},
		{"install.token short", func(c *Config) { c.Install.Token = testStateSecret[:31] }, invalidSetting("install.token")},
		{"postgres.dsn empty", func(c *Config) { c.Postgres.DSN = "" }, missingSetting("postgres.dsn")},
		{"postgres.maxOpenConns 0", func(c *Config) { c.Postgres.MaxOpenConns = 0 }, valid},
		{"postgres.maxOpenConns negative", func(c *Config) { c.Postgres.MaxOpenConns = -1 }, invalidSetting("postgres.maxOpenConns")},
		{"postgres.maxIdleConns negative", func(c *Config) { c.Postgres.MaxIdleConns = -1 }, invalidSetting("postgres.maxIdleConns")},
		{"postgres.reader.maxOpenConns negative", func(c *Config) { c.Postgres.Reader.MaxOpenConns = -1 }, invalidSetting("postgres.reader.maxOpenConns")},
		{"postgres.reader.maxIdleConns negative", func(c *Config) { c.Postgres.Reader.MaxIdleConns = -1 }, invalidSetting("postgres.reader.maxIdleConns")},
		{"postgres.health.interval negative", func(c *Config) { c.Postgres.Health.Interval = -time.Second }, invalidSetting("postgres.health.interval")},
		{"postgres.health.timeout negative", func(c *Config) { c.Postgres.Health.Timeout = -time.Second }, invalidSetting("postgres.health.timeout")},
		{"scheduler.shutdownGrace negative", func(c *Config) { c.Scheduler.ShutdownGrace = -time.Second }, invalidSetting("scheduler.shutdownGrace")},
		{"nats.connectTimeout negative", func(c *Config) { c.NATS.ConnectTimeout = -time.Second }, invalidSetting("nats.connectTimeout")},
		{"telemetry.otlp.protocol grpc", func(c *Config) { c.Telemetry.OTLP.Protocol = "grpc" }, valid},
		{"telemetry.otlp.protocol unknown", func(c *Config) { c.Telemetry.OTLP.Protocol = "udp" }, invalidSetting("telemetry.otlp.protocol")},
		{"telemetry.tracing.sampleRatio 1", func(c *Config) { c.Telemetry.Tracing.SampleRatio = 1 }, valid},
		{"telemetry.tracing.sampleRatio above 1", func(c *Config) { c.Telemetry.Tracing.SampleRatio = 1.5 }, invalidSetting("telemetry.tracing.sampleRatio")},
		{"telemetry.tracing.sampleRatio negative", func(c *Config) { c.Telemetry.Tracing.SampleRatio = -0.1 }, invalidSetting("telemetry.tracing.sampleRatio")},
		{"compliance.termsURL", func(c *Config) { c.Compliance.TermsURL = "https://example.com/terms" }, valid},
		{"compliance.termsURL not a url", func(c *Config) { c.Compliance.TermsURL = "terms" }, invalidSetting("compliance.termsURL")},
		{"compliance.privacyURL not a url", func(c *Config) { c.Compliance.PrivacyURL = "privacy" }, invalidSetting("compliance.privacyURL")},
		{"compliance.termsUpdatedAt past", func(c *Config) { c.Compliance.TermsUpdatedAt = "2020-01-01" }, valid},
		{"compliance.termsUpdatedAt not a date", func(c *Config) { c.Compliance.TermsUpdatedAt = "2020-13-01" }, invalidSetting("compliance.termsUpdatedAt")},
		{"compliance.contactEmail", func(c *Config) { c.Compliance.ContactEmail = "help@example.com" }, valid},
		{"compliance.contactEmail not an email", func(c *Config) { c.Compliance.ContactEmail = "help" }, invalidSetting("compliance.contactEmail")},
		{"compliance.termsUpdatedAt future", func(c *Config) { c.Compliance.TermsUpdatedAt = "2999-01-01" }, invalidSetting("compliance.termsUpdatedAt")},
		{"auth.mode unknown", func(c *Config) { c.Auth.Mode = "oidc" }, invalidSetting("auth.mode")},
		{"auth.mode empty", func(c *Config) { c.Auth.Mode = "" }, missingSetting("auth.mode")},
		{"auth.sessionTTL 1h", func(c *Config) { c.Auth.SessionTTL = time.Hour }, valid},
		{"auth.sessionTTL 720h", func(c *Config) { c.Auth.SessionTTL = 720 * time.Hour }, valid},
		{"auth.sessionTTL short", func(c *Config) { c.Auth.SessionTTL = 30 * time.Minute }, invalidSetting("auth.sessionTTL")},
		{"auth.sessionTTL long", func(c *Config) { c.Auth.SessionTTL = 721 * time.Hour }, invalidSetting("auth.sessionTTL")},
		{"auth.basic missing", func(c *Config) { c.Auth.Mode = AuthModeBasic }, missingSetting("auth.basic.user, auth.basic.password")},
		{"auth.basic weak password", func(c *Config) {
			c.Auth.Mode = AuthModeBasic
			c.Auth.Basic = BasicConfig{User: "ops", Password: "short"}
		}, func(t *testing.T, err error) { assert.True(t, password.IsPolicyError(err), "got %v", err) }},
		{"auth.basic in cloud", func(c *Config) {
			c.Mode = ModeCloud
			c.Auth.Mode = AuthModeBasic
			c.Auth.Basic = BasicConfig{User: "ops", Password: "s3cret-pass-phrase"}
		}, func(t *testing.T, err error) { assert.True(t, IsAuthModeError(err), "got %v", err) }},
		{"auth.genesis.email not an email", func(c *Config) {
			c.Auth.Genesis = GenesisConfig{Email: "root", Password: "long-enough-phrase"}
		}, invalidSetting("auth.genesis.email")},
		{"auth.genesis half", func(c *Config) { c.Auth.Genesis.Email = "root@example.com" }, missingSetting("auth.genesis.email, auth.genesis.password")},
		{"secrets.encryptionKey empty in production", func(c *Config) { c.Secrets.EncryptionKey = "" }, missingSetting("secrets.encryptionKey")},
		{"secrets.encryptionKey not a key", func(c *Config) { c.Secrets.EncryptionKey = "zz" }, invalidSetting("secrets.encryptionKey")},
		{"secrets.encryptionKey not a key with console in development", func(c *Config) {
			devConsole(c)
			c.Secrets.EncryptionKey = "zz"
		}, valid},
		{"mail.idlePoll under one second", func(c *Config) { c.Mail.IdlePoll = time.Millisecond }, invalidSetting("mail.idlePoll")},
		{"mail.idlePoll ten minutes", func(c *Config) { c.Mail.IdlePoll = 10 * time.Minute }, valid},
		{"outbox.idlePoll under one second", func(c *Config) { c.Outbox.IdlePoll = time.Millisecond }, invalidSetting("outbox.idlePoll")},
		{"channel.replyIdlePoll under the 15s tick", func(c *Config) { c.Channel.ReplyIdlePoll = 14 * time.Second }, invalidSetting("channel.replyIdlePoll")},
		{"channel.replyIdlePoll at the 15s tick", func(c *Config) { c.Channel.ReplyIdlePoll = 15 * time.Second }, valid},
		{"channel.replyIdlePoll ten minutes", func(c *Config) { c.Channel.ReplyIdlePoll = 10 * time.Minute }, valid},
		{"outbox.idlePoll ten minutes", func(c *Config) { c.Outbox.IdlePoll = 10 * time.Minute }, valid},
		{"mail.driver unknown", func(c *Config) { c.Mail.Driver = "fax" }, invalidSetting("mail.driver")},
		{"mail.driver empty", func(c *Config) { c.Mail.Driver = "" }, invalidSetting("mail.driver")},
		{"mail.driver console in production", func(c *Config) { c.Mail.Driver = MailDriverConsole }, invalidSetting("mail.driver")},
		{"mail.driver console in development", devConsole, valid},
		{"mail.from not an address", func(c *Config) { c.Mail.From = "not an address" }, invalidSetting("mail.from")},
		{"mail.from not an address with console", func(c *Config) { devConsole(c); c.Mail.From = "nope" }, invalidSetting("mail.from")},
		{"mail.from empty with smtp", func(c *Config) { c.Mail.From = "" }, missingSetting("mail.from")},
		{"mail.from empty with console", func(c *Config) { devConsole(c); c.Mail.From = "" }, valid},
		{"mail.smtp.host empty", func(c *Config) { c.Mail.SMTP.Host = "" }, missingSetting("mail.smtp.host")},
		{"mail.smtp.port 25", func(c *Config) { c.Mail.SMTP.Port = 25 }, valid},
		{"mail.smtp.port 0", func(c *Config) { c.Mail.SMTP.Port = 0 }, invalidSetting("mail.smtp.port")},
		{"mail.smtp.port 65536", func(c *Config) { c.Mail.SMTP.Port = 65536 }, invalidSetting("mail.smtp.port")},
		{"mail.smtp.port 0 with console", func(c *Config) { devConsole(c); c.Mail.SMTP.Port = 0 }, valid},
		{"mail.smtp.timeout 2m", func(c *Config) { c.Mail.SMTP.Timeout = 2 * time.Minute }, valid},
		{"mail.smtp.timeout 0", func(c *Config) { c.Mail.SMTP.Timeout = 0 }, invalidSetting("mail.smtp.timeout")},
		{"mail.smtp.timeout 3m", func(c *Config) { c.Mail.SMTP.Timeout = 3 * time.Minute }, invalidSetting("mail.smtp.timeout")},
		{"mail.smtp.tls implicit", func(c *Config) { c.Mail.SMTP.TLS = MailTLSImplicit }, valid},
		{"mail.smtp.tls unknown", func(c *Config) { c.Mail.SMTP.TLS = "ssl" }, invalidSetting("mail.smtp.tls")},
		{"mail.smtp.tls none in production", func(c *Config) { c.Mail.SMTP.TLS = MailTLSNone }, invalidSetting("mail.smtp.tls")},
		{"mail.smtp.tls none in development", func(c *Config) { c.Env = EnvDevelopment; c.Mail.SMTP.TLS = MailTLSNone }, valid},
		{"mail.smtp.tls unknown with console", func(c *Config) { devConsole(c); c.Mail.SMTP.TLS = "ssl" }, valid},
		{"mail.resend.apiKey empty", func(c *Config) { c.Mail.Driver = MailDriverResend }, missingSetting("mail.resend.apiKey")},
		{"rateLimit.driver unknown", func(c *Config) { c.RateLimit.Driver = "disk" }, invalidSetting("rateLimit.driver")},
		{"storage.driver off", func(c *Config) { c.Storage.Driver = "" }, valid},
		{"storage.driver unknown", func(c *Config) { c.Storage.Driver = "gcs" }, invalidSetting("storage.driver")},
		{"storage.driver memory in production", func(c *Config) { c.Storage.Driver = StorageDriverMemory }, invalidSetting("storage.driver")},
		{"storage.app bad", func(c *Config) { useS3(c); c.Storage.App = "A B" }, invalidSetting("storage.app")},
		{"storage.upload.urlTTL zero", func(c *Config) { useS3(c); c.Storage.Upload.URLTTL = 0 }, invalidSetting("storage.upload.urlTTL")},
		{"storage.upload.pendingTTL short", func(c *Config) { useS3(c); c.Storage.Upload.PendingTTL = time.Second }, invalidSetting("storage.upload.pendingTTL")},
		{"s3 used ok", useS3, valid},
		{"s3.endpoint empty", func(c *Config) { useS3(c); c.S3.Endpoint = "" }, missingSetting("s3.endpoint")},
		{"s3.endpoint bad", func(c *Config) { useS3(c); c.S3.Endpoint = "ftp://x" }, invalidSetting("s3.endpoint")},
		{"s3.timeout zero", func(c *Config) { useS3(c); c.S3.Timeout = 0 }, invalidSetting("s3.timeout")},
		{"snapshot.driver unknown", func(c *Config) { c.Snapshot.Driver = "s3" }, invalidSetting("snapshot.driver")},
		{"run.maxConcurrentPerProject zero", func(c *Config) { c.Run.MaxConcurrentPerProject = 0 }, invalidSetting("run.maxConcurrentPerProject")},
		{"run.maxPerMinutePerProject zero", func(c *Config) { c.Run.MaxPerMinutePerProject = 0 }, invalidSetting("run.maxPerMinutePerProject")},
		{"run.turnTimeout over 14m", func(c *Config) { c.Run.TurnTimeout = 15 * time.Minute }, invalidSetting("run.turnTimeout")},
		{"run.heartbeat over ttl/2", func(c *Config) { c.Run.Heartbeat = c.Run.LeaseTTL }, invalidSetting("run.heartbeat")},
		{"runtime.driver unknown", func(c *Config) { c.Runtime.Driver = "grpc" }, invalidSetting("runtime.driver")},
		{"runtime.token missing", func(c *Config) { c.Runtime.URL = "http://rt:8080" }, missingSetting("runtime.token")},
		{"rateLimit.maxKeys 0 with memory", func(c *Config) { c.RateLimit.MaxKeys = 0 }, invalidSetting("rateLimit.maxKeys")},
		{"rateLimit.maxKeys 0 with redis", func(c *Config) {
			c.RateLimit.Driver, c.RateLimit.MaxKeys, c.RateLimit.Auth.Enabled = RateLimitDriverRedis, 0, false
			c.RateLimit.DataPlane.Enabled, c.RateLimit.Ingest.Enabled, c.RateLimit.API.Enabled = false, false, false
		}, valid},
		{"rateLimit.ingest.perConnectionPerMinute zero", func(c *Config) { c.RateLimit.Ingest.PerConnectionPerMinute = 0 }, invalidSetting("rateLimit.ingest.perConnectionPerMinute")},
		{"rateLimit.ingest.perIPPerMinute zero", func(c *Config) { c.RateLimit.Ingest.PerIPPerMinute = 0 }, invalidSetting("rateLimit.ingest.perIPPerMinute")},
		{"rateLimit.ingest.burst zero", func(c *Config) { c.RateLimit.Ingest.Burst = 0 }, invalidSetting("rateLimit.ingest.burst")},
		{"channel.defaultOpenwaBaseURL set", func(c *Config) { c.Channel.DefaultOpenwaBaseURL = "https://wa.example.com" }, valid},
		{"channel.defaultOpenwaBaseURL not a url", func(c *Config) { c.Channel.DefaultOpenwaBaseURL = "wa.example" }, invalidSetting("channel.defaultOpenwaBaseURL")},
		{"channel.maxMessageAge zero", func(c *Config) { c.Channel.MaxMessageAge = 0 }, invalidSetting("channel.maxMessageAge")},
		{"redis used", redisFeature, valid},
		{"redis.url empty when used", func(c *Config) { redisFeature(c); c.Redis.URL = "" }, missingSetting("redis.url")},
		{"redis.url wrong scheme when used", func(c *Config) { redisFeature(c); c.Redis.URL = "http://localhost" }, invalidSetting("redis.url")},
		{"redis.url wrong scheme when unused", func(c *Config) { c.Redis.URL = "http://localhost" }, valid},
		{"redis.keyPrefix bad when used", func(c *Config) { redisFeature(c); c.Redis.KeyPrefix = "a b" }, invalidSetting("redis.keyPrefix")},
		{"redis.maxConnections 0 when used", func(c *Config) { redisFeature(c); c.Redis.MaxConnections = 0 }, invalidSetting("redis.maxConnections")},
		{"redis.maxConnections 0 when unused", func(c *Config) { c.Redis.MaxConnections = 0 }, valid},
		{"redis.minIdleConnections above max", func(c *Config) { redisFeature(c); c.Redis.MinIdleConnections = 11 }, invalidSetting("redis.minIdleConnections")},
		{"redis.minIdleConnections negative", func(c *Config) { redisFeature(c); c.Redis.MinIdleConnections = -1 }, invalidSetting("redis.minIdleConnections")},
		{"redis.maxIdleTime 0", func(c *Config) { redisFeature(c); c.Redis.MaxIdleTime = 0 }, invalidSetting("redis.maxIdleTime")},
		{"redis.connectTimeout 0", func(c *Config) { redisFeature(c); c.Redis.ConnectTimeout = 0 }, invalidSetting("redis.connectTimeout")},
		{"redis.readTimeout 0", func(c *Config) { redisFeature(c); c.Redis.ReadTimeout = 0 }, invalidSetting("redis.readTimeout")},
		{"redis.writeTimeout 0", func(c *Config) { redisFeature(c); c.Redis.WriteTimeout = 0 }, invalidSetting("redis.writeTimeout")},
		{"cloud requires oidc", func(c *Config) { c.Mode = ModeCloud }, func(t *testing.T, err error) { assert.True(t, IsCloudRequiresOIDCError(err), "got %v", err) }},
		{"oidc on", oidcOn, valid},
		{"cloud with oidc", func(c *Config) { oidcOn(c); c.Mode, c.Compliance.ContactEmail = ModeCloud, "help@example.com" }, valid},
		{"cloud without a contact", func(c *Config) { oidcOn(c); c.Mode = ModeCloud }, missingSetting("compliance.contactEmail")},
		{"oidc.issuer not a url", func(c *Config) { oidcOn(c); c.OIDC.Issuer = "not a url" }, invalidSetting("oidc.issuer")},
		{"oidc.issuer http in production", func(c *Config) { oidcOn(c); c.OIDC.Issuer = "http://idp.example.com" }, invalidSetting("oidc.issuer")},
		{"oidc.issuer http in development", func(c *Config) { oidcOn(c); devConsole(c); c.OIDC.Issuer = "http://localhost:8080" }, valid},
		{"oidc.clientID empty", func(c *Config) { oidcOn(c); c.OIDC.ClientID = "" }, missingSetting("oidc.clientID")},
		{"oidc.scopes without openid", func(c *Config) { oidcOn(c); c.OIDC.Scopes = []string{"email"} }, invalidSetting("oidc.scopes")},
		{"oidc.scopes without email", func(c *Config) { oidcOn(c); c.OIDC.Scopes = []string{"openid", "profile"} }, invalidSetting("oidc.scopes")},
		{"oidc.scopes with an empty one", func(c *Config) { oidcOn(c); c.OIDC.Scopes = []string{"openid", "email", " "} }, invalidSetting("oidc.scopes")},
		{"oidc.scopes padded", func(c *Config) { oidcOn(c); c.OIDC.Scopes = []string{" openid", "email "} }, valid},
		{"oidc.buttonLabel blank", func(c *Config) { oidcOn(c); c.OIDC.ButtonLabel = " " }, missingSetting("oidc.buttonLabel")},
		{"oidc.accountURL set", func(c *Config) { oidcOn(c); c.OIDC.AccountURL = "https://id.example.com/p/apps/account/" }, valid},
		{"oidc.accountURL not a url", func(c *Config) { oidcOn(c); c.OIDC.AccountURL = "account page" }, invalidSetting("oidc.accountURL")},
		{"oidc.accountURL javascript", func(c *Config) { oidcOn(c); c.OIDC.AccountURL = "javascript:alert(1)" }, invalidSetting("oidc.accountURL")},
		{"oidc.accountURL javascript with host", func(c *Config) { oidcOn(c); c.OIDC.AccountURL = "javascript://x.example/%0Aalert(1)" }, invalidSetting("oidc.accountURL")},
		{"oidc needs http.baseURL in production", func(c *Config) { oidcOn(c); c.HTTP.BaseURL = "" }, missingSetting("http.baseURL")},
		{"oidc off ignores its keys", func(c *Config) { c.OIDC.ClientID, c.OIDC.Scopes = "", nil }, valid},
		{"mcp oauth on", mcpOAuthOn, valid},
		{"mcp.audience matching the mounted url", func(c *Config) { mcpOAuthOn(c); c.MCP.Audience = "https://oagent.example.com/mcp" }, valid},
		{"mcp.audience typo", func(c *Config) { mcpOAuthOn(c); c.MCP.Audience = "https://oagent.exmple.com/mcp" }, invalidSetting("mcp.audience")},
		{"mcp.audience another url with the override", func(c *Config) {
			mcpOAuthOn(c)
			c.MCP.Audience, c.MCP.AudienceOverride = "https://proxy.example.com/mcp", true
		}, valid},
		{"integrations.yasaku.url https", func(c *Config) { c.Integrations.Yasaku.URL = "https://yasaku.example.com/mcp" }, valid},
		{"integrations.yasaku.url fragment", func(c *Config) { c.Integrations.Yasaku.URL = "https://yasaku.example.com/mcp#x" }, invalidSetting("integrations.yasaku.url")},
		{"integrations.yasaku.url http in production", func(c *Config) { c.Integrations.Yasaku.URL = "http://yasaku.example.com/mcp" }, invalidSetting("integrations.yasaku.url")},
		{"mcp.audience relative", func(c *Config) { mcpOAuthOn(c); c.MCP.Audience, c.MCP.AudienceOverride = "/mcp", true }, invalidSetting("mcp.audience")},
		{"mcp.audience not http", func(c *Config) { mcpOAuthOn(c); c.MCP.Audience, c.MCP.AudienceOverride = "urn:oagent:mcp", true }, invalidSetting("mcp.audience")},
		{"mcp.audience with a fragment", func(c *Config) {
			mcpOAuthOn(c)
			c.MCP.Audience, c.MCP.AudienceOverride = "https://proxy.example.com/mcp#x", true
		}, invalidSetting("mcp.audience")},
		{"mcp.audience in development without http.baseURL", func(c *Config) {
			mcpOAuthOn(c)
			devConsole(c)
			c.OIDC.Issuer, c.HTTP.BaseURL, c.MCP.Audience = "http://localhost:8080", "", "http://localhost:5150/mcp"
		}, valid},
		{"mcp.clockSkew zero", func(c *Config) { c.MCP.ClockSkew = 0 }, valid},
		{"mcp.clockSkew negative", func(c *Config) { c.MCP.ClockSkew = -time.Second }, invalidSetting("mcp.clockSkew")},
		{"api.audience matching the mounted url", func(c *Config) { oidcOn(c); c.API.Audience = "https://oagent.example.com/api" }, valid},
		{"api.audience typo", func(c *Config) { oidcOn(c); c.API.Audience = "https://oagent.exmple.com/api" }, invalidSetting("api.audience")},
		{"api.audience another url with the override", func(c *Config) {
			oidcOn(c)
			c.API.Audience, c.API.AudienceOverride = "https://proxy.example.com/api", true
		}, valid},
		{"api.audience relative", func(c *Config) { oidcOn(c); c.API.Audience, c.API.AudienceOverride = "/api", true }, invalidSetting("api.audience")},
		{"api.audience with a fragment", func(c *Config) {
			oidcOn(c)
			c.API.Audience, c.API.AudienceOverride = "https://proxy.example.com/api#x", true
		}, invalidSetting("api.audience")},
		{"api.audience equal to mcp.audience", func(c *Config) {
			oidcOn(c)
			c.API.Audience, c.API.AudienceOverride = "https://oagent.example.com/mcp", true
		}, invalidSetting("api.audience")},
		{"api off ignores api.audience", func(c *Config) { c.API.Audience = "nope" }, valid},
		{"mcp off ignores mcp.audience", func(c *Config) { oidcOn(c); c.MCP.Audience = "nope" }, valid},
		{"auth.password.enabled off with oidc", func(c *Config) { oidcOn(c); c.Auth.Password.Enabled = new(false) }, valid},
		{"auth.password.enabled off without oidc", func(c *Config) { c.Auth.Password.Enabled = new(false) }, invalidSetting("auth.password.enabled")},
		{"auth.genesis.email alone with passwords off", func(c *Config) {
			oidcOn(c)
			c.Auth.Password.Enabled, c.Auth.Genesis = new(false), GenesisConfig{Email: "root@example.com"}
		}, valid},
		{"auth.genesis.password with passwords off", func(c *Config) {
			oidcOn(c)
			c.Auth.Password.Enabled, c.Auth.Genesis = new(false), GenesisConfig{Email: "root@example.com", Password: "long-enough-phrase"}
		}, invalidSetting("auth.genesis.password")},
		{"auth.password.enabled on in cloud", func(c *Config) { oidcOn(c); c.Mode = ModeCloud; c.Auth.Password.Enabled = new(true) }, invalidSetting("auth.password.enabled")},
	}
	for _, r := range rules {
		t.Run(r.name, func(t *testing.T) {
			c := validConfig(t)
			r.mutate(c)
			r.check(t, c.Validate())
		})
	}
}

func TestValidate_DefaultsWithDevelopmentConsole(t *testing.T) {
	setRequiredEnv(t)
	t.Setenv("OAGENT_ENV", "development")
	t.Setenv("OAGENT_MAIL_DRIVER", "console")
	_, err := Load(missingPath(t))
	require.NoError(t, err)
}

func TestValidate_TagErrorsNameTheYAMLKey(t *testing.T) {
	c := validConfig(t)
	c.Postgres.Health.Timeout = -time.Second
	err := c.Validate()
	invalidSetting("postgres.health.timeout")(t, err)
	assert.Equal(t, "config: postgres.health.timeout: must be 0 or more", err.Error())
}

func TestValidate_TagReasons(t *testing.T) {
	for name, tc := range map[string]struct {
		mutate func(c *Config)
		want   string
	}{
		"required": {func(c *Config) { c.HTTP.Addr = "" }, "config: http.addr required: must not be empty"},
		"oneof":    {func(c *Config) { c.Mode = "bogus" }, "config: mode: must be one of selfhosted, cloud"},
		"min duration": {
			func(c *Config) { c.Auth.SessionTTL = time.Minute },
			"config: auth.sessionTTL: must be at least 1h",
		},
		"max duration": {
			func(c *Config) { c.Auth.SessionTTL = 721 * time.Hour },
			"config: auth.sessionTTL: must be at most 720h",
		},
		"lte number": {
			func(c *Config) { c.Telemetry.Tracing.SampleRatio = 2 },
			"config: telemetry.tracing.sampleRatio: must be at most 1",
		},
		"url":   {func(c *Config) { c.HTTP.BaseURL = "nope" }, "config: http.baseURL: must be an absolute URL"},
		"email": {func(c *Config) { c.Auth.Genesis.Email = "root" }, "config: auth.genesis.email: must be an email address"},
		"date": {
			func(c *Config) { c.Compliance.TermsUpdatedAt = "01/02/2020" },
			"config: compliance.termsUpdatedAt: must be a date as YYYY-MM-DD",
		},
		"secret": {
			func(c *Config) { c.Install.Token = "short" },
			"config: install.token: must be at least 32 characters; " + generateHint,
		},
		"mail address": {
			func(c *Config) { c.Mail.From = "nope" },
			"config: mail.from: must be an email address, optionally with a name: Name <addr@example.com>",
		},
	} {
		t.Run(name, func(t *testing.T) {
			c := validConfig(t)
			tc.mutate(c)
			assert.EqualError(t, c.Validate(), tc.want)
		})
	}
}

func TestValidate_ReportsEveryTagError(t *testing.T) {
	c := validConfig(t)
	c.Mode = "bogus"
	c.HTTP.Addr = ""
	c.Mail.Driver = "fax"
	c.HTTP.TrustedProxyHops = -1
	err := c.Validate()
	invalidSetting("mode")(t, err)
	missingSetting("http.addr")(t, err)
	for _, key := range []string{"mode", "http.addr", "mail.driver", "http.trustedProxyHops"} {
		assert.Contains(t, err.Error(), key)
	}
}

func TestValidate_NoSecretInMessages(t *testing.T) {
	const secret = "hunter2-do-not-print"
	for name, mutate := range map[string]func(c *Config){
		"http.stateSecret":      func(c *Config) { c.HTTP.StateSecret = secret },
		"install.token":         func(c *Config) { c.Install.Token = secret },
		"runtime.token":         func(c *Config) { c.Runtime.URL, c.Runtime.Token = "http://rt:8080", "short" },
		"secrets.encryptionKey": func(c *Config) { c.Secrets.EncryptionKey = secret },
		"redis.url":             func(c *Config) { redisFeature(c); c.Redis.URL = "redis://:" + secret + "@[bad" },
		"s3.endpoint":           func(c *Config) { useS3(c); c.S3.Endpoint = "https://k:" + secret + "@[bad" },
		"auth.basic.password": func(c *Config) {
			c.Auth.Mode = AuthModeBasic
			c.Auth.Basic = BasicConfig{User: "ops", Password: "hunter2"}
		},
		"mail.from": func(c *Config) { c.Mail.From = secret },
		"oidc.clientSecret": func(c *Config) {
			oidcOn(c)
			c.OIDC.ClientID, c.OIDC.ClientSecret = "", secret
		},
	} {
		t.Run(name, func(t *testing.T) {
			c := validConfig(t)
			mutate(c)
			err := c.Validate()
			require.Error(t, err)
			assert.NotContains(t, err.Error(), "hunter2")
		})
	}
}

func TestCustomTags(t *testing.T) {
	for _, tc := range []struct {
		tag, value string
		ok         bool
	}{
		{"mail_address", "a@example.com", true},
		{"mail_address", "Name <a@example.com>", true},
		{"mail_address", "a", false},
		{"secret", testStateSecret[:minSecretLen], true},
		{"secret", testStateSecret[:minSecretLen-1], false},
	} {
		t.Run(tc.tag+" "+tc.value, func(t *testing.T) {
			assert.Equal(t, tc.ok, v10.Var(tc.value, tc.tag) == nil)
		})
	}
}
