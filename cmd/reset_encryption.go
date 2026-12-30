package cmd

import (
	"fmt"

	"github.com/matramdans/relix/config"
	"github.com/matramdans/relix/internal/whatsapp"
	"github.com/spf13/cobra"
	"github.com/spf13/viper"
)

var resetEncryptionCmd = &cobra.Command{
	Use:   "reset-encryption",
	Short: "Delete all saved, scheduled and queued messages, for when the encryption key is lost",
	Long: `Delete all saved, scheduled and queued messages, for when the encryption key is lost.

Stop Relix first. The names you gave to chats, broadcasts, AI skills and AI instructions per chat
are deleted too. Linked numbers, labels and settings are kept, and so are the messages on the phones.`,
	Args: cobra.NoArgs,
	RunE: func(cmd *cobra.Command, args []string) error {
		if db := cmd.Flags().Lookup("db"); db.Changed {
			viper.Set("db", db.Value.String())
		}
		cfg, err := config.Load()
		if err != nil {
			return fmt.Errorf("loading config: %w", err)
		}
		cmd.SilenceUsage = true
		if err := whatsapp.ResetEncryption(cmd.Context(), cfg.Database); err != nil {
			return fmt.Errorf("deleting the messages from the database: %w", err)
		}
		fmt.Println("Saved, scheduled and queued messages, broadcasts, chat names, AI skills and AI instructions per chat deleted. Relix encrypts new ones with the current key, or creates one, the next time it starts.")
		return nil
	},
}

func init() {
	resetEncryptionCmd.Flags().String("db", "relix.db", "SQLite database path")
	rootCmd.AddCommand(resetEncryptionCmd)
}
