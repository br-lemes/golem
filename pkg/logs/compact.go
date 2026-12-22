package logs

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/br-lemes/golem/pkg/config"
)

func Dates(storage config.Storage) ([]string, error) {
	return logDates(storage, ".db")
}

func CompressedDates(storage config.Storage) ([]string, error) {
	return logDates(storage, ".db.zst")
}

func logDates(storage config.Storage, suffix string) ([]string, error) {
	entries, err := os.ReadDir(config.ExpandPath(storage.Logs))
	if err != nil {
		return nil, err
	}
	var dates []string
	today := time.Now().UTC().Format(time.DateOnly)
	for _, entry := range entries {
		name := entry.Name()
		if !entry.Type().IsRegular() || !strings.HasSuffix(name, suffix) {
			continue
		}
		day := strings.TrimSuffix(name, suffix)
		date, err := time.Parse(time.DateOnly, day)
		if err != nil || date.Format(time.DateOnly) != day || day >= today {
			continue
		}
		dates = append(dates, day)
	}
	return dates, nil
}

type CompactResult struct {
	Date             string `json:"date"`
	Database         string `json:"database"`
	Backup           string `json:"backup"`
	ResponsesUpdated int    `json:"responses_updated"`
	SlotsRemoved     int    `json:"slots_removed"`
	BytesBefore      int64  `json:"bytes_before"`
	BytesAfter       int64  `json:"bytes_after"`
	BytesSaved       int64  `json:"bytes_saved"`
}

func Compact(day string) (CompactResult, error) {
	result := CompactResult{Date: day}
	date, err := time.Parse(time.DateOnly, day)
	if err != nil || date.Format(time.DateOnly) != day {
		return result, fmt.Errorf("invalid date %q: expected YYYY-MM-DD", day)
	}
	if !date.Before(time.Now().UTC().Truncate(24 * time.Hour)) {
		return result, fmt.Errorf("date must be before today (UTC)")
	}
	result.Database = filepath.Join(databaseDir, day+".db")
	result.Backup = result.Database + ".bak"
	info, err := os.Stat(result.Database)
	if err != nil {
		return result, fmt.Errorf("stat log database: %w", err)
	}
	if !info.Mode().IsRegular() {
		return result, fmt.Errorf("log database is not a regular file")
	}
	result.BytesBefore = info.Size()
	db, err := sql.Open("sqlite", result.Database)
	if err != nil {
		return result, err
	}
	defer func() { _ = db.Close() }()
	db.SetMaxOpenConns(1)
	conn, err := db.Conn(context.Background())
	if err != nil {
		return result, err
	}
	defer func() { _ = conn.Close() }()
	_, err = conn.ExecContext(context.Background(), "PRAGMA locking_mode=EXCLUSIVE")
	if err != nil {
		return result, fmt.Errorf("set exclusive locking: %w", err)
	}
	_, err = conn.ExecContext(context.Background(), "BEGIN EXCLUSIVE")
	if err != nil {
		return result, fmt.Errorf("log database is not exclusively available: %w", err)
	}
	_, err = conn.ExecContext(context.Background(), "COMMIT")
	if err != nil {
		return result, err
	}
	backup, err := os.OpenFile(result.Backup, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return result, fmt.Errorf("create backup: %w", err)
	}
	err = backup.Close()
	if err != nil {
		return result, fmt.Errorf("close backup: %w", err)
	}
	_, err = conn.ExecContext(context.Background(), "VACUUM INTO ?", result.Backup)
	if err != nil {
		return result, fmt.Errorf("create SQLite backup: %w", err)
	}
	err = compactResponses(conn, &result)
	if err != nil {
		return result, err
	}
	_, err = conn.ExecContext(context.Background(), "VACUUM")
	if err != nil {
		return result, fmt.Errorf("vacuum log database (backup retained at %s): %w", result.Backup, err)
	}
	var busy, frames, checkpointed int
	err = conn.QueryRowContext(context.Background(), "PRAGMA wal_checkpoint(TRUNCATE)").Scan(&busy, &frames, &checkpointed)
	if err != nil || busy != 0 {
		return result, fmt.Errorf("checkpoint compacted database (backup retained at %s): busy=%d: %v", result.Backup, busy, err)
	}
	info, err = os.Stat(result.Database)
	if err != nil {
		return result, err
	}
	result.BytesAfter = info.Size()
	result.BytesSaved = result.BytesBefore - result.BytesAfter
	return result, nil
}

func compactResponses(conn *sql.Conn, result *CompactResult) error {
	ctx := context.Background()
	tx, err := conn.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	var lastID int64
	for {
		rows, err := tx.QueryContext(ctx, "SELECT id, response FROM requests WHERE id > ? ORDER BY id LIMIT 256", lastID)
		if err != nil {
			return err
		}
		type entry struct {
			id       int64
			response string
		}
		var entries []entry
		for rows.Next() {
			var item entry
			err = rows.Scan(&item.id, &item.response)
			if err != nil {
				_ = rows.Close()
				return err
			}
			entries = append(entries, item)
		}
		err = rows.Err()
		_ = rows.Close()
		if err != nil {
			return err
		}
		if len(entries) == 0 {
			break
		}
		for _, item := range entries {
			lastID = item.id
			response, removed, err := removeEmptySlots(item.response)
			if err != nil {
				return fmt.Errorf("process response %d: %w", item.id, err)
			}
			if removed == 0 {
				continue
			}
			_, err = tx.ExecContext(ctx, "UPDATE requests SET response = ? WHERE id = ?", response, item.id)
			if err != nil {
				return err
			}
			result.ResponsesUpdated++
			result.SlotsRemoved += removed
		}
	}
	return tx.Commit()
}

func removeEmptySlots(response string) (string, int, error) {
	decoder := json.NewDecoder(bytes.NewBufferString(response))
	decoder.UseNumber()
	var value any
	err := decoder.Decode(&value)
	if err != nil {
		return response, 0, nil
	}
	var extra any
	err = decoder.Decode(&extra)
	if err != io.EOF {
		return response, 0, nil
	}
	removed := filterInventories(value)
	if removed == 0 {
		return response, 0, nil
	}
	data, err := json.Marshal(value)
	return string(data), removed, err
}

func filterInventories(value any) int {
	removed := 0
	switch current := value.(type) {
	case map[string]any:
		for key, child := range current {
			if key == "inventory" {
				var count int
				child, count = filterInventory(child)
				current[key] = child
				removed += count
			}
			removed += filterInventories(child)
		}
	case []any:
		for _, child := range current {
			removed += filterInventories(child)
		}
	}
	return removed
}

func filterInventory(value any) (any, int) {
	items, ok := value.([]any)
	if !ok {
		return value, 0
	}
	filtered := make([]any, 0, len(items))
	for _, item := range items {
		if !isEmptySlot(item) {
			filtered = append(filtered, item)
		}
	}
	return filtered, len(items) - len(filtered)
}

func isEmptySlot(value any) bool {
	slot, ok := value.(map[string]any)
	if !ok {
		return false
	}
	_, hasSlot := slot["slot"].(json.Number)
	return hasSlot && len(slot) == 3 && slot["code"] == "" && slot["quantity"] == json.Number("0")
}
