package config

import (
	"github.com/spf13/viper"
)

type Config struct {
	Host       string
	Port       int
	DB         string
	APIKey     string
	WebhookURL string
	RateLimit  int // requests per second, 0 = disabled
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

	return &Config{
		Host:       viper.GetString("host"),
		Port:       viper.GetInt("port"),
		DB:         viper.GetString("db"),
		APIKey:     viper.GetString("api_key"),
		WebhookURL: viper.GetString("webhook_url"),
		RateLimit:  viper.GetInt("rate_limit"),
	}, nil
}
