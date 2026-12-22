package cmd

import (
	"github.com/br-lemes/golem/pkg/completion"
	"github.com/br-lemes/golem/pkg/console"
	"github.com/br-lemes/golem/pkg/logs"
	"github.com/spf13/cobra"
)

var logsDecompressCmd = &cobra.Command{
	Args:  cobra.ExactArgs(1),
	Use:   "decompress <date>",
	Short: "Decompress a daily log",

	ValidArgsFunction: completion.CompressedLogDate(1).Build(),
	RunE: func(cmd *cobra.Command, args []string) error {
		cmd.SilenceUsage = true
		result, err := logs.Decompress(args[0])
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

func init() {
	logsCmd.AddCommand(logsDecompressCmd)
}
