package cmd

import (
	"fmt"
	"math"

	"github.com/br-lemes/golem/pkg/completion"
	"github.com/br-lemes/golem/pkg/console"
	"github.com/br-lemes/golem/pkg/logs"
	"github.com/spf13/cobra"
)

var logsCompactCmd = &cobra.Command{
	Args:  cobra.ExactArgs(1),
	Use:   "compact <date>",
	Short: "Remove empty inventory slots from a closed daily log",

	ValidArgsFunction: completion.LogDate(1).Build(),
	RunE: func(cmd *cobra.Command, args []string) error {
		cmd.SilenceUsage = true
		result, err := logs.Compact(args[0])
		if err != nil {
			return err
		}
		return console.Auto(logsCompactOutput{
			Date:             result.Date,
			Database:         result.Database,
			Backup:           result.Backup,
			ResponsesUpdated: result.ResponsesUpdated,
			SlotsRemoved:     result.SlotsRemoved,
			SizeBefore:       formatBytes(result.BytesBefore),
			SizeAfter:        formatBytes(result.BytesAfter),
			SizeSaved:        formatBytes(result.BytesSaved),
		})
	},
}

type logsCompactOutput struct {
	Date             string `json:"date"`
	Database         string `json:"database"`
	Backup           string `json:"backup"`
	ResponsesUpdated int    `json:"responses_updated"`
	SlotsRemoved     int    `json:"slots_removed"`
	SizeBefore       string `json:"size_before"`
	SizeAfter        string `json:"size_after"`
	SizeSaved        string `json:"size_saved"`
}

func formatBytes(value int64) string {
	size := float64(value)
	units := []string{"B", "KiB", "MiB", "GiB", "TiB", "PiB", "EiB"}
	index := 0
	for math.Abs(size) >= 1024 && index < len(units)-1 {
		size /= 1024
		index++
	}
	if index == 0 {
		return fmt.Sprintf("%d B", value)
	}
	return fmt.Sprintf("%.2f %s", size, units[index])
}

func init() {
	logsCmd.AddCommand(logsCompactCmd)
}
