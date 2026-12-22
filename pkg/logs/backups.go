package logs

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
)

type Backup struct {
	Date  string `json:"date"`
	Path  string `json:"path"`
	Bytes int64  `json:"bytes"`
}

func Backups() ([]Backup, error) {
	entries, err := os.ReadDir(databaseDir)
	if err != nil {
		return nil, err
	}
	backups := []Backup{}
	for _, entry := range entries {
		if !entry.Type().IsRegular() || !strings.HasSuffix(entry.Name(), ".db.bak") {
			continue
		}
		day := strings.TrimSuffix(entry.Name(), ".db.bak")
		date, err := time.Parse(time.DateOnly, day)
		if err != nil || date.Format(time.DateOnly) != day {
			continue
		}
		if !hasLog(day) {
			continue
		}
		info, err := entry.Info()
		if err != nil {
			return nil, err
		}
		backups = append(backups, Backup{
			Date:  day,
			Path:  filepath.Join(databaseDir, entry.Name()),
			Bytes: info.Size(),
		})
	}
	return backups, nil
}

func RemoveBackups(backups []Backup) error {
	for _, backup := range backups {
		path := filepath.Join(databaseDir, backup.Date+".db.bak")
		date, err := time.Parse(time.DateOnly, backup.Date)
		if err != nil || date.Format(time.DateOnly) != backup.Date || backup.Path != path {
			return fmt.Errorf("invalid backup path: %s", backup.Path)
		}
		if !hasLog(backup.Date) {
			return fmt.Errorf("log database missing or not a regular file for %s", backup.Date)
		}
		info, err := os.Lstat(path)
		if err != nil {
			return err
		}
		if !info.Mode().IsRegular() {
			return fmt.Errorf("backup is not a regular file: %s", path)
		}
		err = os.Remove(path)
		if err != nil {
			return fmt.Errorf("remove backup %s: %w", path, err)
		}
	}
	return nil
}

func hasLog(day string) bool {
	for _, suffix := range []string{".db", ".db.zst"} {
		info, err := os.Lstat(filepath.Join(databaseDir, day+suffix))
		if err == nil && info.Mode().IsRegular() {
			return true
		}
	}
	return false
}
