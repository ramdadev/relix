package cmd

import (
	"fmt"

	"github.com/matramdans/relix/config"
	"github.com/matramdans/relix/internal/whatsapp"
	"github.com/spf13/cobra"
	"github.com/spf13/viper"
)

var resetPasswordCmd = &cobra.Command{
	Use:   "reset-password",
	Short: "Remove the dashboard password so a new one can be set in the browser",
	Args:  cobra.NoArgs,
	RunE: func(cmd *cobra.Command, args []string) error {
		if db := cmd.Flags().Lookup("db"); db.Changed {
			viper.Set("db", db.Value.String())
		}
		cfg, err := config.Load()
		if err != nil {
			return fmt.Errorf("loading config: %w", err)
		}
		cmd.SilenceUsage = true
		removed, err := whatsapp.ClearDashboardPassword(cmd.Context(), cfg.Database)
		if err != nil {
			return fmt.Errorf("removing the password from %s: %w", cfg.Database.DSN, err)
		}
		if !removed {
			fmt.Println("No dashboard password was set.")
			return nil
		}
		fmt.Println("Password removed, and everyone is signed out. Open the dashboard now to set a new one.")
		return nil
	},
}

func init() {
	resetPasswordCmd.Flags().String("db", "relix.db", "SQLite database path")
	rootCmd.AddCommand(resetPasswordCmd)
}
