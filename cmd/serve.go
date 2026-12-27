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

		wa, err := whatsapp.New(ctx, cfg.DB, cfg.WebhookURL)
		if err != nil {
			return fmt.Errorf("whatsapp init: %w", err)
		}
		defer wa.Disconnect()

		if err := wa.Connect(ctx); err != nil {
			return fmt.Errorf("whatsapp connect: %w", err)
		}

		srv := server.New(cfg, wa)
		return srv.Start(ctx)
	},
}

func init() {
	serveCmd.Flags().String("host", "0.0.0.0", "Host to listen on")
	serveCmd.Flags().Int("port", 8080, "Port to listen on")
	serveCmd.Flags().String("db", "relix.db", "SQLite database path")
	serveCmd.Flags().String("api-key", "", "API key for authentication (leave empty to disable)")
	serveCmd.Flags().String("webhook-url", "", "URL to POST incoming messages to")

	viper.BindPFlag("host", serveCmd.Flags().Lookup("host"))
	viper.BindPFlag("port", serveCmd.Flags().Lookup("port"))
	viper.BindPFlag("db", serveCmd.Flags().Lookup("db"))
	viper.BindPFlag("api_key", serveCmd.Flags().Lookup("api-key"))
	viper.BindPFlag("webhook_url", serveCmd.Flags().Lookup("webhook-url"))
}
