package cmd

import (
	"github.com/br-lemes/golem/pkg/console"
	"github.com/br-lemes/golem/pkg/logs"
	"github.com/spf13/cobra"
)

var logsBackupCmd = &cobra.Command{
	Args:  cobra.NoArgs,
	Use:   "backup",
	Short: "List daily log backups",
	RunE: func(cmd *cobra.Command, args []string) error {
		cmd.SilenceUsage = true
		backups, err := logs.Backups()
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

type logsBackupOutput struct {
	Backups []logs.Backup `json:"backups"`
	Size    string        `json:"size"`
}

func init() {
	logsCmd.AddCommand(logsBackupCmd)
}
