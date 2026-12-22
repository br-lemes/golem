package cmd

import (
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/spf13/cobra"
)

func TestLogsCompactCompletion(t *testing.T) {
	dir := t.TempDir()
	err := os.WriteFile(filepath.Join(dir, "2020-01-01.db"), nil, 0600)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "config.json")
	content := fmt.Sprintf(`{"storage":{"logs":%q}}`, dir)
	err = os.WriteFile(path, []byte(content), 0600)
	if err != nil {
		t.Fatal(err)
	}
	root := &cobra.Command{Use: "test"}
	root.PersistentFlags().String("config", path, "")
	cmd := &cobra.Command{Use: "compact"}
	root.AddCommand(cmd)
	got, directive := logsCompactCmd.ValidArgsFunction(cmd, nil, "2020")
	if !reflect.DeepEqual(got, []string{"2020-01-01"}) || directive != cobra.ShellCompDirectiveNoFileComp {
		t.Fatalf("completion = %v, %v", got, directive)
	}
	got, directive = logsCompactCmd.ValidArgsFunction(cmd, []string{
		"2020-01-01",
	}, "")
	if len(got) != 0 || directive != cobra.ShellCompDirectiveNoFileComp {
		t.Fatalf("extra argument completion = %v, %v", got, directive)
	}
}

func TestFormatBytes(t *testing.T) {
	tests := []struct {
		input int64
		want  string
	}{
		{0, "0 B"},
		{1023, "1023 B"},
		{1024, "1.00 KiB"},
		{5316608, "5.07 MiB"},
		{4042752, "3.86 MiB"},
		{1273856, "1.21 MiB"},
		{-1024, "-1.00 KiB"},
	}
	for _, test := range tests {
		got := formatBytes(test.input)
		if got != test.want {
			t.Errorf("formatBytes(%d) = %q, want %q", test.input, got, test.want)
		}
	}
}
