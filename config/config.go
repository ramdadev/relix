package config

import (
	"errors"

	"github.com/spf13/viper"
)

type AIConfig struct {
	// Provider selects the backend: "openai" (default, works with any OpenAI-compatible API)
	// or "anthropic". Use base_url to point openai at any compatible endpoint.
	Provider     string            `mapstructure:"provider"`
	APIKey       string            `mapstructure:"api_key"`
	Model        string            `mapstructure:"model"`
	SystemPrompt string            `mapstructure:"system_prompt"`
	BaseURL      string            `mapstructure:"base_url"` // override for openai-compatible APIs (Groq, Ollama, Mistral, …)
	Headers      map[string]string `mapstructure:"headers"`  // extra HTTP headers for any provider
	MaxTokens    int               `mapstructure:"max_tokens"`
	SkipGroups   bool              `mapstructure:"skip_groups"`
	MaxHistory   int               `mapstructure:"max_history"`  // max turns per chat to keep (default 20)
	ReplyDelay   int               `mapstructure:"reply_delay"`  // seconds to wait before a reply, up to twice as long (default 3, 0 = off)
	HistoryTTL   int               `mapstructure:"history_ttl"`  // seconds of inactivity before history resets (default 3600)
}

// DatabaseConfig selects which database backend Relix uses.
// Driver can be "sqlite" (default) or "postgres".
// DSN is the connection string: a file path for SQLite (default: relix.db)
// or a libpq-style connection string / URL for PostgreSQL.
type DatabaseConfig struct {
	Driver string `mapstructure:"driver"` // "sqlite" (default) or "postgres"
	DSN    string `mapstructure:"dsn"`    // sqlite: file path; postgres: "host=... user=... dbname=..."
	// EncryptionKey encrypts stored messages. It comes from the top-level encryption_key;
	// when empty, Relix keeps a key in a file.
	EncryptionKey string `mapstructure:"-"`
}

// ChatwootConfig holds Chatwoot integration settings.
// Leave URL empty to disable.
type ChatwootConfig struct {
	URL       string `mapstructure:"url"`        // e.g. "https://chatwoot.example.com"
	APIKey    string `mapstructure:"api_key"`    // agent bot API token
	AccountID int    `mapstructure:"account_id"` // Chatwoot account ID
	InboxID   int    `mapstructure:"inbox_id"`   // Chatwoot inbox ID
}

// N8nConfig holds n8n integration settings.
// Leave WebhookURL empty to disable.
type N8nConfig struct {
	WebhookURL string `mapstructure:"webhook_url"` // n8n webhook URL
	APIKey     string `mapstructure:"api_key"`     // optional X-N8N-API-KEY header
}

// Config is what Relix reads from relix.yaml, flags and the environment. The fields from
// WebhookURL on are now set in the dashboard; they are only read to move old values there.
type Config struct {
	Host            string
	Port            int
	DB              string         // legacy --db flag; used as sqlite DSN when Database.DSN is empty
	Database        DatabaseConfig `mapstructure:"database"`
	APIKey          string
	IPAllowlist     []string       `mapstructure:"ip_allowlist"` // empty = allow all IPs
	RateLimit       int            // requests per second, 0 = disabled

	WebhookURL      string
	WebhookSecret   string         // optional HMAC-SHA256 signing secret for webhook payloads
	WebhookTemplate string         `mapstructure:"webhook_template"` // Go template string, empty = use default JSON
	WebhookEvents   []string       `mapstructure:"webhook_events"`   // empty = all event types
	AI              AIConfig       `mapstructure:"ai_reply"`
	Chatwoot        ChatwootConfig `mapstructure:"chatwoot"`
	N8n             N8nConfig      `mapstructure:"n8n"`
	MovedKeys       []string       `mapstructure:"-"` // which of these relix.yaml still has
}

var movedKeys = []string{"webhook_url", "webhook_secret", "webhook_events", "webhook_template", "ai_reply", "chatwoot", "n8n"}

func Load() (*Config, error) {
	viper.SetConfigName("relix") // no SetConfigType: viper would then also read the program itself, "relix"
	viper.AddConfigPath(".")
	viper.AutomaticEnv()

	viper.SetDefault("host", "0.0.0.0")
	viper.SetDefault("port", 8080)
	viper.SetDefault("db", "relix.db")
	viper.SetDefault("rate_limit", 10)
	viper.SetDefault("ai_reply.reply_delay", 3)

	// Without a relix.yaml the defaults apply. A broken one must not lose settings silently.
	var missing viper.ConfigFileNotFoundError
	if err := viper.ReadInConfig(); err != nil && !errors.As(err, &missing) {
		return nil, err
	}

	var cfg Config
	if err := viper.Unmarshal(&cfg); err != nil {
		return nil, err
	}
	for _, key := range movedKeys {
		if viper.InConfig(key) {
			cfg.MovedKeys = append(cfg.MovedKeys, key)
		}
	}
	cfg.Host = viper.GetString("host")
	cfg.Port = viper.GetInt("port")
	cfg.DB = viper.GetString("db")
	cfg.APIKey = viper.GetString("api_key")
	cfg.WebhookURL = viper.GetString("webhook_url")
	cfg.WebhookSecret = viper.GetString("webhook_secret")
	cfg.WebhookTemplate = viper.GetString("webhook_template")
	cfg.RateLimit = viper.GetInt("rate_limit")
	cfg.IPAllowlist = viper.GetStringSlice("ip_allowlist")
	cfg.WebhookEvents = viper.GetStringSlice("webhook_events")

	cfg.Database.EncryptionKey = viper.GetString("encryption_key")

	// Backward compat: if the new database block has no DSN, fall back to the
	// legacy "db" key (populated by --db flag or db: in the yaml).
	if cfg.Database.DSN == "" {
		cfg.Database.DSN = cfg.DB
	}

	return &cfg, nil
}
