package logs

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/br-lemes/golem/pkg/config"
)

func TestBackups(t *testing.T) {
	dir := t.TempDir()
	err := Initialize(config.Storage{Logs: dir})
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{
		"2020-01-01.db",
		"2020-01-01.db.bak",
		"2020-01-02.db.zst",
		"2020-01-02.db.bak",
		"2020-02-02.db.bak",
		"2020-02-30.db",
		"2020-02-30.db.bak",
		"other.db.bak",
	} {
		err = os.WriteFile(filepath.Join(dir, name), []byte("test"), 0600)
		if err != nil {
			t.Fatal(err)
		}
	}
	backups, err := Backups()
	if err != nil || len(backups) != 2 || backups[0].Date != "2020-01-01" || backups[0].Bytes != 4 {
		t.Fatalf("backups = %+v, %v", backups, err)
	}
	err = RemoveBackups([]Backup{
		{Date: "../other", Path: filepath.Join(dir, "other.db.bak")},
	})
	if err == nil {
		t.Fatal("expected invalid path to be rejected")
	}
	err = RemoveBackups(backups)
	if err != nil {
		t.Fatal(err)
	}
	_, err = os.Stat(filepath.Join(dir, "2020-01-01.db.bak"))
	if !os.IsNotExist(err) {
		t.Fatalf("backup still exists: %v", err)
	}
	for _, name := range []string{
		"2020-01-01.db",
		"2020-01-02.db.zst",
		"2020-02-02.db.bak",
		"other.db.bak",
	} {
		_, err = os.Stat(filepath.Join(dir, name))
		if err != nil {
			t.Fatalf("unexpected removal of %s: %v", name, err)
		}
	}
}
