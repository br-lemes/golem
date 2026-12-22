package cmd

import (
	"github.com/br-lemes/golem/pkg/console"
	"github.com/br-lemes/golem/pkg/logs"
	"github.com/spf13/cobra"
)

var logsBackupCleanCmd = &cobra.Command{
	Use:   "clean",
	Short: "Remove daily log backups",
	Args:  cobra.NoArgs,
	RunE: func(cmd *cobra.Command, args []string) error {
		cmd.SilenceUsage = true
		backups, err := logs.Backups()
		if err != nil {
			return err
		}
		err = logs.RemoveBackups(backups)
		if err != nil {
			return err
		}
		var total int64
		for _, backup := range backups {
			total += backup.Bytes
		}
		return console.Auto(logsBackupOutput{
			Backups: backups,
			Size:    formatBytes(total),
		})
	},
}

func init() {
	logsBackupCmd.AddCommand(logsBackupCleanCmd)
}
