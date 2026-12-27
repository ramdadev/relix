package cmd

import (
	"os"

	"github.com/spf13/cobra"
)

var rootCmd = &cobra.Command{
	Use:     "relix",
	Short:   "Relix — WhatsApp gateway built on whatsmeow",
	Long:    "Relix is a self-hosted WhatsApp gateway built on top of whatsmeow.",
	Version: "1.0.0",
}

func Execute() {
	if err := rootCmd.Execute(); err != nil {
		os.Exit(1)
	}
}

func init() {
	rootCmd.AddCommand(serveCmd)
}
