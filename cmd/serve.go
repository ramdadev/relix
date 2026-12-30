package cmd

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"os/signal"
	"strings"
	"sync/atomic"
	"syscall"

	"github.com/matramdans/relix/config"
	"github.com/matramdans/relix/internal/server"
	"github.com/matramdans/relix/internal/update"
	"github.com/matramdans/relix/internal/whatsapp"
	"github.com/spf13/cobra"
	"github.com/spf13/viper"
)

var serveCmd = &cobra.Command{
	Use:   "serve",
	Short: "Start the Relix HTTP server",
	RunE: func(cmd *cobra.Command, args []string) error {
		cmd.SilenceUsage = true // from here on, errors are not about the flags
		goBack := update.Watch()
		restart, err := serve()
		goBack(err)
		if err == nil && restart {
			slog.Info("restarting with the new version")
			err = fmt.Errorf("restarting: %w", update.Restart())
		}
		return err
	},
}

// serve runs until it is told to stop, and reports whether that was to start a new version.
func serve() (restart bool, err error) {
	cfg, err := config.Load()
	if err != nil {
		return false, fmt.Errorf("loading config: %w", err)
	}

	key, keyFile, created, err := whatsapp.APIKey(cfg.APIKey, cfg.Database)
	if err != nil {
		return false, fmt.Errorf("API key: %w", err)
	}
	cfg.APIKey = key
	if created {
		slog.Info("created an API key; you need it to set the dashboard password and for apps that use the API", "file", keyFile)
		// Only for the person at the terminal, because logs are kept and shared.
		if out, err := os.Stdout.Stat(); err == nil && out.Mode()&os.ModeCharDevice != 0 {
			fmt.Printf("\n  Your API key: %s\n\n", key)
		}
	} else if keyFile != "" {
		slog.Info("using the API key that Relix made", "file", keyFile)
	}

	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()

	mgr, err := whatsapp.NewManager(ctx, *cfg)
	if err != nil {
		return false, fmt.Errorf("whatsapp init: %w", err)
	}
	defer mgr.DisconnectAll()
	if len(cfg.MovedKeys) > 0 {
		slog.Warn("these settings are now in the dashboard and no longer used from relix.yaml; you can remove them there", "keys", strings.Join(cfg.MovedKeys, ", "))
	}

	if err := mgr.ConnectAll(ctx); err != nil {
		return false, fmt.Errorf("whatsapp connect: %w", err)
	}

	var updated atomic.Bool
	err = server.New(cfg, mgr, func() {
		updated.Store(true)
		cancel()
	}).Start(ctx)
	return updated.Load(), err
}

func init() {
	serveCmd.Flags().String("host", "0.0.0.0", "Host to listen on")
	serveCmd.Flags().Int("port", 8080, "Port to listen on")
	serveCmd.Flags().String("db", "relix.db", "SQLite database path")
	serveCmd.Flags().String("api-key", "", "API key (X-API-Key header); without one, Relix makes one and keeps it in a file")
	serveCmd.Flags().String("webhook-url", "", "URL to POST incoming messages to")
	serveCmd.Flags().MarkDeprecated("webhook-url", "set it in the dashboard under Integrations; it only counts until something is saved there")
	serveCmd.Flags().Int("rate-limit", 10, "Max requests per second (0 = disabled)")

	viper.BindPFlag("host", serveCmd.Flags().Lookup("host"))
	viper.BindPFlag("port", serveCmd.Flags().Lookup("port"))
	viper.BindPFlag("db", serveCmd.Flags().Lookup("db"))
	viper.BindPFlag("api_key", serveCmd.Flags().Lookup("api-key"))
	viper.BindPFlag("webhook_url", serveCmd.Flags().Lookup("webhook-url"))
	viper.BindPFlag("rate_limit", serveCmd.Flags().Lookup("rate-limit"))
}
