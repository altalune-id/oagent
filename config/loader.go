package config

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"

	"github.com/go-viper/mapstructure/v2"
	"github.com/spf13/pflag"
	"github.com/spf13/viper"
)

// Option customizes Load.
type Option func(*loadOptions)

type loadOptions struct {
	requireFile    bool
	skipValidation bool
}

// WithRequireFile makes Load fail when the config file is missing.
func WithRequireFile() Option { return func(o *loadOptions) { o.requireFile = true } }

// WithoutValidation skips Validate, for CLI commands that do not boot the server (e.g. remote admin).
func WithoutValidation() Option { return func(o *loadOptions) { o.skipValidation = true } }

// Loader accumulates config sources (defaults, OAGENT_* env, bound flags) and decodes them.
type Loader struct {
	v *viper.Viper
}

// NewLoader returns a Loader seeded with defaults and OAGENT_* env bindings.
func NewLoader() *Loader {
	v := viper.NewWithOptions(viper.KeyDelimiter("."))
	setDefaults(v)
	bindEnv(v, "", reflect.TypeFor[Config]())
	v.SetEnvPrefix(EnvPrefix)
	v.SetEnvKeyReplacer(strings.NewReplacer(".", "_", "-", "_"))
	v.AutomaticEnv()
	return &Loader{v: v}
}

// BindFlag binds flag to the dotted config key; a changed flag beats env and file.
func (l *Loader) BindFlag(key string, flag *pflag.Flag) error {
	if flag == nil {
		return fmt.Errorf("config: bind %q: nil flag", key)
	}
	return l.v.BindPFlag(key, flag)
}

// Load reads the file at path (or the standard search when empty) and decodes into Config.
func (l *Loader) Load(path string, opts ...Option) (*Config, error) {
	o := loadOptions{}
	for _, opt := range opts {
		opt(&o)
	}

	file := path
	if path == "" {
		file = findConfigFile()
	}
	if file != "" {
		l.v.SetConfigFile(file)
	}

	found := false
	if file != "" {
		switch err := l.v.ReadInConfig(); {
		case err == nil:
			found = true
		case isConfigNotFound(err):
		default:
			return nil, fmt.Errorf("config: read %q: %w", file, err)
		}
	}
	if o.requireFile && !found {
		return nil, fmt.Errorf("config: file required but not found (path=%q)", path)
	}

	var cfg Config
	decode := viper.DecodeHook(mapstructure.ComposeDecodeHookFunc(
		blankPointerIsUnset,
		mapstructure.StringToTimeDurationHookFunc(),
		mapstructure.StringToSliceHookFunc(","),
	))
	if err := l.v.Unmarshal(&cfg, decode); err != nil {
		return nil, fmt.Errorf("config: unmarshal: %w", err)
	}
	cfg.Redis.KeyPrefix = NormalizeRedisKeyPrefix(cfg.Redis.KeyPrefix)
	cfg.OIDC.Scopes = NormalizeScopes(cfg.OIDC.Scopes)

	if o.skipValidation {
		return &cfg, nil
	}
	if err := cfg.Validate(); err != nil {
		return nil, err
	}
	return &cfg, nil
}

// Load resolves defaults <- file <- OAGENT_* env <- bound flags. An empty path searches standard locations.
func Load(path string, opts ...Option) (*Config, error) {
	return NewLoader().Load(path, opts...)
}

// NOTE: an optional key (a pointer field) left blank in a file or the env stays unset, so its documented default applies.
func blankPointerIsUnset(from, to reflect.Type, data any) (any, error) {
	if s, ok := data.(string); ok && to.Kind() == reflect.Pointer && from.Kind() == reflect.String && strings.TrimSpace(s) == "" {
		return reflect.Zero(to).Interface(), nil
	}
	return data, nil
}

func setDefaults(v *viper.Viper) {
	v.SetDefault("mode", string(ModeSelfhosted))
	v.SetDefault("env", string(EnvProduction))
	v.SetDefault("http.addr", ":5150")
	v.SetDefault("http.cookieSecure", true)
	v.SetDefault("scheduler.enabled", true)
	v.SetDefault("scheduler.shutdownGrace", "30s")
	v.SetDefault("queue.enabled", false)
	v.SetDefault("queue.driver", string(QueueDriverNATS))
	v.SetDefault("snapshot.driver", string(SnapshotDriverPostgres))
	v.SetDefault("memory.native.enabled", true)
	v.SetDefault("run.turnTimeout", "10m")
	v.SetDefault("run.leaseTTL", "60s")
	v.SetDefault("run.heartbeat", "20s")
	v.SetDefault("run.drainTimeout", "25s")
	v.SetDefault("http.shutdownGrace", "30s")
	v.SetDefault("run.sweepEvery", "15s")
	v.SetDefault("run.maxAttempts", 3)
	v.SetDefault("run.maxConcurrentPerInstance", 8)
	v.SetDefault("run.maxConcurrentPerProject", 4)
	v.SetDefault("run.maxPerMinutePerProject", 30)
	v.SetDefault("runtime.driver", string(RuntimeDriverHTTP))
	v.SetDefault("api.openapi.enabled", true)
	v.SetDefault("api.openapi.requireBasicAuth", true)
	v.SetDefault("integrations.yasaku.url", "https://yasaku.altalune.id/mcp")
	v.SetDefault("mcp.enabled", false)
	v.SetDefault("mcp.clockSkew", "60s")
	v.SetDefault("auth.mode", string(AuthModeLocal))
	v.SetDefault("auth.sessionTTL", "24h")
	v.SetDefault("auth.rememberLastUser", true)
	v.SetDefault("oidc.scopes", []string{"openid", "profile", "email"})
	v.SetDefault("oidc.buttonLabel", "Continue with SSO")
	v.SetDefault("cli.sessionFile", "~/.oagent/session.json")
	v.SetDefault("mail.driver", string(MailDriverConsole))
	v.SetDefault("mail.smtp.port", 587)
	v.SetDefault("mail.smtp.tls", string(MailTLSStartTLS))
	v.SetDefault("mail.smtp.timeout", "10s")
	v.SetDefault("mail.idlePoll", "5s")
	v.SetDefault("outbox.idlePoll", "5s")
	v.SetDefault("outbox.allowPrivateHosts", false)
	v.SetDefault("knowledge.pgvector.enabled", false)
	v.SetDefault("storage.app", "oagent")
	v.SetDefault("storage.upload.urlTTL", "15m")
	v.SetDefault("storage.upload.pendingTTL", "1h")
	v.SetDefault("s3.usePathStyle", true)
	v.SetDefault("s3.timeout", "10s")
	v.SetDefault("rateLimit.driver", string(RateLimitDriverMemory))
	v.SetDefault("rateLimit.maxKeys", 100_000)
	v.SetDefault("rateLimit.auth.enabled", true)
	v.SetDefault("rateLimit.dataPlane.enabled", true)
	v.SetDefault("rateLimit.dataPlane.perKeyPerMinute", 600)
	v.SetDefault("rateLimit.dataPlane.perIPPerMinute", 600)
	v.SetDefault("rateLimit.ingest.enabled", true)
	v.SetDefault("rateLimit.ingest.perConnectionPerMinute", 120)
	v.SetDefault("rateLimit.ingest.burst", 30)
	v.SetDefault("rateLimit.ingest.perIPPerMinute", 600)
	v.SetDefault("rateLimit.api.enabled", true)
	v.SetDefault("channel.maxMessageAge", "30m")
	v.SetDefault("channel.replyIdlePoll", "15s")
	v.SetDefault("http.trustedProxyHops", 0)
	v.SetDefault("http.clientIPHeader", "")
	v.SetDefault("redis.keyPrefix", "oagent:")
	v.SetDefault("redis.maxConnections", 10)
	v.SetDefault("redis.minIdleConnections", 0)
	v.SetDefault("redis.maxIdleTime", "5m")
	v.SetDefault("redis.connectTimeout", "5s")
	v.SetDefault("redis.readTimeout", "3s")
	v.SetDefault("redis.writeTimeout", "3s")
	v.SetDefault("nats.name", "oagent")
	v.SetDefault("nats.connectTimeout", "10s")
	v.SetDefault("db.driver", string(DBDriverPostgres))
	v.SetDefault("db.autoMigrate", true)
	v.SetDefault("db.rls.allowBypass", false)
	v.SetDefault("postgres.schema", "public")
	v.SetDefault("postgres.health.interval", "30s")
	v.SetDefault("postgres.health.timeout", "2s")
	v.SetDefault("postgres.connectTimeout", "5s")
	v.SetDefault("postgres.connectBackoff", "250ms")
	v.SetDefault("telemetry.metrics.exportInterval", "30s")
	v.SetDefault("telemetry.metrics.prometheus.addr", ":9090")
	v.SetDefault("telemetry.metrics.prometheus.path", "/metrics")
}

func findConfigFile() string {
	for _, p := range configCandidates() {
		if info, err := os.Stat(p); err == nil && !info.IsDir() {
			return p
		}
	}
	return ""
}

// NOTE: priority order is the user config dir, then /etc, then the working directory.
func configCandidates() []string {
	var out []string
	if dir := userConfigDir(); dir != "" {
		out = append(out, filepath.Join(dir, "config.yaml"), filepath.Join(dir, "config.yml"))
	}
	if runtime.GOOS != "windows" {
		out = append(out, "/etc/oagent/config.yaml", "/etc/oagent/config.yml")
	}
	if wd, err := os.Getwd(); err == nil {
		out = append(out, filepath.Join(wd, "config.yaml"), filepath.Join(wd, "config.yml"))
	}
	return out
}

func userConfigDir() string {
	if xdg := os.Getenv("XDG_CONFIG_HOME"); xdg != "" {
		return filepath.Join(xdg, "oagent")
	}
	if home, err := os.UserHomeDir(); err == nil {
		return filepath.Join(home, ".config", "oagent")
	}
	return ""
}

func isConfigNotFound(err error) bool {
	if _, ok := errors.AsType[viper.ConfigFileNotFoundError](err); ok {
		return true
	}
	return os.IsNotExist(err)
}
