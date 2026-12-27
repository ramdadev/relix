package config

import (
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
}

type Config struct {
	Host          string
	Port          int
	DB            string
	APIKey        string
	WebhookURL    string
	WebhookSecret string   // optional HMAC-SHA256 signing secret for webhook payloads
	RateLimit     int      // requests per second, 0 = disabled
	AI            AIConfig `mapstructure:"ai_reply"`
}

func Load() (*Config, error) {
	viper.SetConfigName("relix")
	viper.SetConfigType("yaml")
	viper.AddConfigPath(".")
	viper.AutomaticEnv()

	viper.SetDefault("host", "0.0.0.0")
	viper.SetDefault("port", 8080)
	viper.SetDefault("db", "relix.db")
	viper.SetDefault("rate_limit", 10)

	_ = viper.ReadInConfig()

	var cfg Config
	if err := viper.Unmarshal(&cfg); err != nil {
		return nil, err
	}
	cfg.Host = viper.GetString("host")
	cfg.Port = viper.GetInt("port")
	cfg.DB = viper.GetString("db")
	cfg.APIKey = viper.GetString("api_key")
	cfg.WebhookURL = viper.GetString("webhook_url")
	cfg.WebhookSecret = viper.GetString("webhook_secret")
	cfg.RateLimit = viper.GetInt("rate_limit")
	return &cfg, nil
}
