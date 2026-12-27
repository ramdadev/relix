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
}

func Load() (*Config, error) {
	viper.SetConfigName("relix")
	viper.SetConfigType("yaml")
	viper.AddConfigPath(".")
	viper.AutomaticEnv()

	viper.SetDefault("host", "0.0.0.0")
	viper.SetDefault("port", 8080)
	viper.SetDefault("db", "relix.db")

	_ = viper.ReadInConfig()

	return &Config{
		Host:       viper.GetString("host"),
		Port:       viper.GetInt("port"),
		DB:         viper.GetString("db"),
		APIKey:     viper.GetString("api_key"),
		WebhookURL: viper.GetString("webhook_url"),
	}, nil
}
