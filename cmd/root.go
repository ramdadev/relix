package cmd

import (
	"os"

	"github.com/matramdans/relix/internal/version"
	"github.com/spf13/cobra"
)

var rootCmd = &cobra.Command{
	Use:     "relix",
	Short:   "Relix — WhatsApp gateway built on whatsmeow",
	Long:    "Relix is a self-hosted WhatsApp gateway built on top of whatsmeow.",
	Version: version.Version,
}

func Execute() {
	if err := rootCmd.Execute(); err != nil {
		os.Exit(1)
	}
}

func init() {
	rootCmd.AddCommand(serveCmd)
}
