package cmd

import (
	"github.com/br-lemes/golem/pkg/completion"
	"github.com/br-lemes/golem/pkg/console"
	"github.com/br-lemes/golem/pkg/logs"
	"github.com/spf13/cobra"
)

var logsCompressCmd = &cobra.Command{
	Args:  cobra.ExactArgs(1),
	Use:   "compress <date>",
	Short: "Compress a closed daily log with Zstandard",

	ValidArgsFunction: completion.LogDate(1).Build(),
	RunE: func(cmd *cobra.Command, args []string) error {
		cmd.SilenceUsage = true
		result, err := logs.Compress(args[0])
		if err != nil {
			return err
		}
		return console.Auto(logsCompressionOutput{
			Date:        result.Date,
			Source:      result.Source,
			Destination: result.Destination,
			SizeBefore:  formatBytes(result.BytesBefore),
			SizeAfter:   formatBytes(result.BytesAfter),
		})
	},
}

type logsCompressionOutput struct {
	Date        string `json:"date"`
	Source      string `json:"source"`
	Destination string `json:"destination"`
	SizeBefore  string `json:"size_before"`
	SizeAfter   string `json:"size_after"`
}

func init() {
	logsCmd.AddCommand(logsCompressCmd)
}
