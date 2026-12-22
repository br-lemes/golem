package cmd

import (
	"io"
	"os"
	"path/filepath"
	"testing"

	"github.com/br-lemes/golem/pkg/config"
	"github.com/br-lemes/golem/pkg/console"
	"github.com/br-lemes/golem/pkg/logs"
)

func TestLogsBackupCommands(t *testing.T) {
	dir := t.TempDir()
	err := logs.Initialize(config.Storage{Logs: dir})
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"2020-01-01.db", "2020-01-01.db.bak"} {
		err = os.WriteFile(filepath.Join(dir, name), []byte("data"), 0600)
		if err != nil {
			t.Fatal(err)
		}
	}
	old := console.Stdout
	console.Stdout = io.Discard
	t.Cleanup(func() { console.Stdout = old })
	err = logsBackupCmd.RunE(logsBackupCmd, nil)
	if err != nil {
		t.Fatal(err)
	}
	_, err = os.Stat(filepath.Join(dir, "2020-01-01.db.bak"))
	if err != nil {
		t.Fatalf("listing removed backup: %v", err)
	}
	err = logsBackupCleanCmd.RunE(logsBackupCleanCmd, nil)
	if err != nil {
		t.Fatal(err)
	}
	_, err = os.Stat(filepath.Join(dir, "2020-01-01.db.bak"))
	if !os.IsNotExist(err) {
		t.Fatalf("backup was not removed: %v", err)
	}
	_, err = os.Stat(filepath.Join(dir, "2020-01-01.db"))
	if err != nil {
		t.Fatalf("log database was removed: %v", err)
	}
}
