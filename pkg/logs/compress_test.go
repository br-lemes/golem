package logs

import (
	"bytes"
	"database/sql"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/br-lemes/golem/pkg/config"
)

func TestCompressDecompress(t *testing.T) {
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
		INSERT INTO requests VALUES (1, '{"data":"example"}');`)
	if err != nil {
		t.Fatal(err)
	}
	err = db.Close()
	if err != nil {
		t.Fatal(err)
	}
	original, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	compressed, err := Compress("2020-01-01")
	if err != nil {
		t.Fatal(err)
	}
	if compressed.BytesBefore != int64(len(original)) || compressed.BytesAfter <= 0 {
		t.Fatalf("compression result = %+v", compressed)
	}
	_, err = os.Stat(path)
	if !os.IsNotExist(err) {
		t.Fatalf("uncompressed source still exists: %v", err)
	}
	_, err = Decompress("2020-01-01")
	if err != nil {
		t.Fatal(err)
	}
	restored, err := os.ReadFile(path)
	if err != nil || !bytes.Equal(original, restored) {
		t.Fatalf("restored file differs from original: %v", err)
	}
	_, err = os.Stat(path + ".zst")
	if !os.IsNotExist(err) {
		t.Fatalf("compressed source still exists: %v", err)
	}
}

func TestCompressionRejectsUnsafeOperations(t *testing.T) {
	dir := t.TempDir()
	err := Initialize(config.Storage{Logs: dir})
	if err != nil {
		t.Fatal(err)
	}
	for _, day := range []string{
		"../bad",
		time.Now().UTC().Format(time.DateOnly),
		"2020-01-01",
	} {
		_, err = Compress(day)
		if err == nil {
			t.Fatalf("expected compression error for %q", day)
		}
	}
	path := filepath.Join(dir, "2020-01-01.db")
	err = os.WriteFile(path+".zst", []byte("invalid"), 0600)
	if err != nil {
		t.Fatal(err)
	}
	_, err = Decompress("2020-01-01")
	if err == nil {
		t.Fatal("expected invalid archive error")
	}
	_, err = os.Stat(path + ".zst")
	if err != nil {
		t.Fatalf("archive was removed: %v", err)
	}
	_, err = os.Stat(path)
	if !os.IsNotExist(err) {
		t.Fatalf("partial database remains: %v", err)
	}
	err = os.WriteFile(path, []byte("existing"), 0600)
	if err != nil {
		t.Fatal(err)
	}
	_, err = Decompress("2020-01-01")
	if err == nil {
		t.Fatal("expected existing destination error")
	}
	data, err := os.ReadFile(path)
	if err != nil || string(data) != "existing" {
		t.Fatalf("existing destination changed: %q, %v", data, err)
	}
}

func TestCompressRejectsActiveDatabase(t *testing.T) {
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
	_, err = db.Exec("PRAGMA journal_mode=WAL; CREATE TABLE requests (id INTEGER PRIMARY KEY, response TEXT)")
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
	_, err = Compress("2020-01-01")
	if err == nil {
		t.Fatal("expected active database to prevent compression")
	}
	_, err = os.Stat(path)
	if err != nil {
		t.Fatalf("original database was removed: %v", err)
	}
	_, err = os.Stat(path + ".zst")
	if !os.IsNotExist(err) {
		t.Fatalf("unexpected compressed file: %v", err)
	}
}
