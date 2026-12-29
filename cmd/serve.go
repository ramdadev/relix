package cmd

import (
	"context"
	"fmt"
	"os"
	"os/signal"
	"syscall"

	"github.com/matramdans/relix/config"
	"github.com/matramdans/relix/internal/server"
	"github.com/matramdans/relix/internal/whatsapp"
	"github.com/spf13/cobra"
	"github.com/spf13/viper"
)

var serveCmd = &cobra.Command{
	Use:   "serve",
	Short: "Start the Relix HTTP server",
	RunE: func(cmd *cobra.Command, args []string) error {
		cfg, err := config.Load()
		if err != nil {
			return fmt.Errorf("loading config: %w", err)
		}

		ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
		defer cancel()

		mgr, err := whatsapp.NewManager(ctx, cfg.Database, cfg.WebhookURL, cfg.WebhookSecret, cfg.WebhookTemplate, cfg.WebhookEvents, cfg.AI, cfg.Chatwoot, cfg.N8n)
		if err != nil {
			return fmt.Errorf("whatsapp init: %w", err)
		}
		defer mgr.DisconnectAll()

		if err := mgr.ConnectAll(ctx); err != nil {
			return fmt.Errorf("whatsapp connect: %w", err)
		}

		return server.New(cfg, mgr).Start(ctx)
	},
}

func init() {
	serveCmd.Flags().String("host", "0.0.0.0", "Host to listen on")
	serveCmd.Flags().Int("port", 8080, "Port to listen on")
	serveCmd.Flags().String("db", "relix.db", "SQLite database path")
	serveCmd.Flags().String("api-key", "", "API key (X-API-Key header); without one, the API is open until a dashboard password is set")
	serveCmd.Flags().String("webhook-url", "", "URL to POST incoming messages to")
	serveCmd.Flags().Int("rate-limit", 10, "Max requests per second (0 = disabled)")

	viper.BindPFlag("host", serveCmd.Flags().Lookup("host"))
	viper.BindPFlag("port", serveCmd.Flags().Lookup("port"))
	viper.BindPFlag("db", serveCmd.Flags().Lookup("db"))
	viper.BindPFlag("api_key", serveCmd.Flags().Lookup("api-key"))
	viper.BindPFlag("webhook_url", serveCmd.Flags().Lookup("webhook-url"))
	viper.BindPFlag("rate_limit", serveCmd.Flags().Lookup("rate-limit"))
}
