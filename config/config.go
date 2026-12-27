package config

import (
	"github.com/spf13/viper"
)

type AIConfig struct {
	// Provider selects the backend: "openai" (default, works with any OpenAI-compatible API),
	// "anthropic", or "webhook" (fully custom — Relix POSTs context and reads the reply).
	Provider     string            `mapstructure:"provider"`
	APIKey       string            `mapstructure:"api_key"`
	Model        string            `mapstructure:"model"`
	SystemPrompt string            `mapstructure:"system_prompt"`
	BaseURL      string            `mapstructure:"base_url"`    // override endpoint for openai-compatible APIs
	URL          string            `mapstructure:"url"`         // used by provider=webhook
	Headers      map[string]string `mapstructure:"headers"`     // extra HTTP headers for any provider
	MaxTokens    int               `mapstructure:"max_tokens"`
	SkipGroups   bool              `mapstructure:"skip_groups"`
}

type Config struct {
	Host       string
	Port       int
	DB         string
	APIKey     string
	WebhookURL string
	RateLimit  int      // requests per second, 0 = disabled
	AI         AIConfig `mapstructure:"ai_reply"`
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
	cfg.RateLimit = viper.GetInt("rate_limit")
	return &cfg, nil
}
