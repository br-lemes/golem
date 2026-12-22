package completion

import (
	"github.com/br-lemes/golem/pkg/config"
	"github.com/br-lemes/golem/pkg/logs"
	"github.com/spf13/cobra"
)

func LogDate(count int) *CompletionBuilder {
	builder := &CompletionBuilder{}
	return builder.LogDate(count)
}

func (b *CompletionBuilder) LogDate(count int) *CompletionBuilder {
	return b.logDate(count, logs.Dates)
}

func CompressedLogDate(count int) *CompletionBuilder {
	builder := &CompletionBuilder{}
	return builder.logDate(count, logs.CompressedDates)
}

func (b *CompletionBuilder) logDate(count int, fetch func(config.Storage) ([]string, error)) *CompletionBuilder {
	validator := func(cmd *cobra.Command, args []string, toComplete string, offset int) ([]string, int, bool) {
		if len(args) < offset || (count > 0 && len(args) >= offset+count) {
			return nil, count, false
		}
		path, err := cmd.Root().PersistentFlags().GetString("config")
		if err != nil {
			return nil, count, true
		}
		cfg, err := config.Load(path)
		if err != nil {
			return nil, count, true
		}
		dates, err := fetch(cfg.Storage)
		if err != nil {
			return nil, count, true
		}
		return dates, count, true
	}
	b.validators = append(b.validators, validator)
	return b
}
