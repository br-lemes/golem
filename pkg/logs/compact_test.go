package logs

import (
	"database/sql"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/br-lemes/golem/pkg/config"
)

func TestRemoveEmptySlots(t *testing.T) {
	input := `{"data":{"character":{"inventory":[{"slot":1,"code":"","quantity":0},{"slot":2,"code":"sword","quantity":1},{"code":"","quantity":2},{"slot":4,"quantity":0}],"large":9007199254740993},"characters":[{"inventory":[{"slot":1,"code":"","quantity":0}]}]},"inventory":[{"slot":1,"code":"","quantity":0}]}`
	output, count, err := removeEmptySlots(input)
	if err != nil || count != 3 {
		t.Fatalf("removeEmptySlots = %d, %v", count, err)
	}
	if !strings.Contains(output, "9007199254740993") || !strings.Contains(output, `"sword"`) {
		t.Fatalf("unexpected output: %s", output)
	}
	var value map[string]any
	err = json.Unmarshal([]byte(output), &value)
	if err != nil {
		t.Fatal(err)
	}
	for _, unchanged := range []string{
		"not JSON",
		`{"a":1} {"b":2}`,
		`{"inventory":[{"code":"","quantity":1}]}`,
		`{"inventory":[{"slot":1,"code":"","quantity":0,"extra":true}]}`,
	} {
		got, count, err := removeEmptySlots(unchanged)
		if err != nil || count != 0 || got != unchanged {
			t.Fatalf("unchanged response = %q, %d, %v", got, count, err)
		}
	}
}

func TestCompact(t *testing.T) {
	dir := t.TempDir()
	err := Initialize(config.Storage{Logs: dir})
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "2020-01-01.db")
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	_, err = db.Exec(`PRAGMA journal_mode=WAL;
		CREATE TABLE requests (id INTEGER PRIMARY KEY, response TEXT);
		INSERT INTO requests VALUES (1, '{"data":{"character":{"inventory":[{"slot":1,"code":"","quantity":0},{"slot":2,"code":"x","quantity":1}]}}}');
		INSERT INTO requests VALUES (2, 'network error');`)
	if err != nil {
		t.Fatal(err)
	}
	err = db.Close()
	if err != nil {
		t.Fatal(err)
	}
	err = os.WriteFile(path+"-wal", nil, 0600)
	if err != nil {
		t.Fatal(err)
	}
	err = os.WriteFile(path+"-shm", make([]byte, 32768), 0600)
	if err != nil {
		t.Fatal(err)
	}
	result, err := Compact("2020-01-01")
	if err != nil {
		t.Fatal(err)
	}
	if result.SlotsRemoved != 1 || result.ResponsesUpdated != 1 {
		t.Fatalf("result = %+v", result)
	}
	for _, test := range []struct {
		path     string
		contains bool
	}{
		{path, false},
		{path + ".bak", true},
	} {
		db, err := sql.Open("sqlite", test.path)
		if err != nil {
			t.Fatal(err)
		}
		var response string
		err = db.QueryRow("SELECT response FROM requests WHERE id = 1").Scan(&response)
		_ = db.Close()
		if err != nil || strings.Contains(response, `"code":""`) != test.contains {
			t.Fatalf("response in %s = %q, %v", test.path, response, err)
		}
	}
	_, err = Compact("2020-01-01")
	if err == nil {
		t.Fatal("expected existing backup to be rejected")
	}
}

func TestCompactRejectsInvalidInputs(t *testing.T) {
	dir := t.TempDir()
	err := Initialize(config.Storage{Logs: dir})
	if err != nil {
		t.Fatal(err)
	}
	for _, day := range []string{
		"../bad",
		"2020-1-1",
		"2020-02-30",
		time.Now().UTC().Format(time.DateOnly),
		"2999-01-01",
		"2020-01-01",
	} {
		_, err = Compact(day)
		if err == nil {
			t.Fatalf("expected error for %q", day)
		}
	}
}

func TestCompactRejectsActiveReader(t *testing.T) {
	for _, mode := range []string{"DELETE", "WAL"} {
		t.Run(mode, func(t *testing.T) { testCompactRejectsActiveReader(t, mode) })
	}
}

func testCompactRejectsActiveReader(t *testing.T, mode string) {
	t.Helper()
	dir := t.TempDir()
	err := Initialize(config.Storage{Logs: dir})
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "2020-01-01.db")
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = db.Close() }()
	_, err = db.Exec("PRAGMA journal_mode=" + mode)
	if err != nil {
		t.Fatal(err)
	}
	_, err = db.Exec("CREATE TABLE requests (id INTEGER PRIMARY KEY, response TEXT)")
	if err != nil {
		t.Fatal(err)
	}
	tx, err := db.Begin()
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback() }()
	var count int
	err = tx.QueryRow("SELECT count(*) FROM requests").Scan(&count)
	if err != nil {
		t.Fatal(err)
	}
	_, err = Compact("2020-01-01")
	if err == nil {
		t.Fatal("expected active reader to prevent exclusive access")
	}
	_, err = os.Stat(path + ".bak")
	if !os.IsNotExist(err) {
		t.Fatalf("unexpected backup: %v", err)
	}
}

func TestDates(t *testing.T) {
	dir := t.TempDir()
	for _, name := range []string{
		"2020-01-01.db",
		"2020-02-02.db",
		"2020-02-30.db",
		"2020-01-01.db.bak",
		"2020-01-05.db.zst",
		"2999-01-01.db",
		time.Now().UTC().Format(time.DateOnly) + ".db",
	} {
		err := os.WriteFile(filepath.Join(dir, name), nil, 0600)
		if err != nil {
			t.Fatal(err)
		}
	}
	err := os.Mkdir(filepath.Join(dir, "2020-03-03.db"), 0700)
	if err != nil {
		t.Fatal(err)
	}
	dates, err := Dates(config.Storage{Logs: dir})
	if err != nil || strings.Join(dates, ",") != "2020-01-01,2020-02-02" {
		t.Fatalf("dates = %v, %v", dates, err)
	}
	dates, err = CompressedDates(config.Storage{Logs: dir})
	if err != nil || strings.Join(dates, ",") != "2020-01-05" {
		t.Fatalf("compressed dates = %v, %v", dates, err)
	}
	_, err = Dates(config.Storage{Logs: filepath.Join(dir, "missing")})
	if err == nil {
		t.Fatal("expected missing directory error")
	}
}
