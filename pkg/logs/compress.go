package logs

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"fmt"
	"io"
	"net/url"
	"os"
	"path/filepath"
	"time"

	"github.com/klauspost/compress/zstd"
)

type CompressionResult struct {
	Date        string
	Source      string
	Destination string
	BytesBefore int64
	BytesAfter  int64
}

func Compress(day string) (CompressionResult, error) {
	result, err := compressionPaths(day, false)
	if err != nil {
		return result, err
	}
	db, err := sql.Open("sqlite", result.Source)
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
	ctx := context.Background()
	_, err = conn.ExecContext(ctx, "PRAGMA locking_mode=EXCLUSIVE")
	if err != nil {
		return result, err
	}
	_, err = conn.ExecContext(ctx, "BEGIN EXCLUSIVE")
	if err != nil {
		return result, fmt.Errorf("log database is not exclusively available: %w", err)
	}
	_, err = conn.ExecContext(ctx, "COMMIT")
	if err != nil {
		return result, err
	}
	err = checkDatabase(conn)
	if err != nil {
		return result, err
	}
	var busy, frames, checkpointed int
	err = conn.QueryRowContext(ctx, "PRAGMA wal_checkpoint(TRUNCATE)").Scan(&busy, &frames, &checkpointed)
	if err != nil || busy != 0 {
		return result, fmt.Errorf("checkpoint log database: busy=%d: %v", busy, err)
	}
	source, err := os.Open(result.Source)
	if err != nil {
		return result, err
	}
	defer func() { _ = source.Close() }()
	info, err := source.Stat()
	if err != nil {
		return result, err
	}
	result.BytesBefore = info.Size()
	destination, err := os.OpenFile(result.Destination, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return result, fmt.Errorf("create compressed log: %w", err)
	}
	success := false
	defer func() {
		_ = destination.Close()
		if !success {
			_ = os.Remove(result.Destination)
		}
	}()
	encoder, err := zstd.NewWriter(destination, zstd.WithEncoderLevel(zstd.SpeedBetterCompression))
	if err != nil {
		return result, err
	}
	hash := sha256.New()
	_, copyErr := io.Copy(encoder, io.TeeReader(source, hash))
	closeErr := encoder.Close()
	if copyErr != nil {
		return result, copyErr
	}
	if closeErr != nil {
		return result, closeErr
	}
	err = destination.Sync()
	if err != nil {
		return result, err
	}
	err = destination.Close()
	if err != nil {
		return result, err
	}
	err = verifyCompressed(result.Destination, hash.Sum(nil))
	if err != nil {
		return result, err
	}
	info, err = os.Stat(result.Destination)
	if err != nil {
		return result, err
	}
	result.BytesAfter = info.Size()
	err = source.Close()
	if err != nil {
		return result, err
	}
	err = os.Remove(result.Source)
	if err != nil {
		return result, fmt.Errorf("remove original log: %w", err)
	}
	success = true
	return result, nil
}

func verifyCompressed(path string, expected []byte) error {
	file, err := os.Open(path)
	if err != nil {
		return err
	}
	defer func() { _ = file.Close() }()
	decoder, err := zstd.NewReader(file)
	if err != nil {
		return err
	}
	defer decoder.Close()
	hash := sha256.New()
	_, err = io.Copy(hash, decoder)
	if err != nil {
		return fmt.Errorf("verify compressed log: %w", err)
	}
	if string(hash.Sum(nil)) != string(expected) {
		return fmt.Errorf("compressed log does not match original")
	}
	return nil
}

func Decompress(day string) (CompressionResult, error) {
	result, err := compressionPaths(day, true)
	if err != nil {
		return result, err
	}
	for _, suffix := range []string{"-wal", "-journal"} {
		info, err := os.Lstat(result.Destination + suffix)
		if err == nil {
			if suffix == "-wal" && info.Mode().IsRegular() && info.Size() == 0 {
				continue
			}
			return result, fmt.Errorf("database sidecar contains possible changes: %s", result.Destination+suffix)
		}
		if !os.IsNotExist(err) {
			return result, err
		}
	}
	source, err := os.Open(result.Source)
	if err != nil {
		return result, err
	}
	defer func() { _ = source.Close() }()
	info, err := source.Stat()
	if err != nil {
		return result, err
	}
	result.BytesBefore = info.Size()
	decoder, err := zstd.NewReader(source)
	if err != nil {
		return result, err
	}
	defer decoder.Close()
	destination, err := os.OpenFile(result.Destination, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return result, fmt.Errorf("create decompressed log: %w", err)
	}
	success := false
	defer func() {
		_ = destination.Close()
		if !success {
			_ = os.Remove(result.Destination)
		}
	}()
	_, err = io.Copy(destination, decoder)
	if err != nil {
		return result, fmt.Errorf("decompress log: %w", err)
	}
	err = destination.Sync()
	if err != nil {
		return result, err
	}
	err = destination.Close()
	if err != nil {
		return result, err
	}
	err = verifyDatabase(result.Destination)
	if err != nil {
		return result, err
	}
	info, err = os.Stat(result.Destination)
	if err != nil {
		return result, err
	}
	result.BytesAfter = info.Size()
	err = source.Close()
	if err != nil {
		return result, err
	}
	err = os.Remove(result.Source)
	if err != nil {
		return result, fmt.Errorf("remove compressed log: %w", err)
	}
	success = true
	return result, nil
}

func verifyDatabase(path string) error {
	uri := url.URL{Scheme: "file", Path: path, RawQuery: "mode=ro&immutable=1"}
	db, err := sql.Open("sqlite", uri.String())
	if err != nil {
		return err
	}
	defer func() { _ = db.Close() }()
	conn, err := db.Conn(context.Background())
	if err != nil {
		return err
	}
	defer func() { _ = conn.Close() }()
	return checkDatabase(conn)
}

func checkDatabase(conn *sql.Conn) error {
	var result string
	err := conn.QueryRowContext(context.Background(), "PRAGMA quick_check").Scan(&result)
	if err != nil {
		return fmt.Errorf("verify database: %w", err)
	}
	if result != "ok" {
		return fmt.Errorf("verify database: %s", result)
	}
	var exists int
	err = conn.QueryRowContext(context.Background(), "SELECT 1 FROM sqlite_master WHERE type = 'table' AND name = 'requests'").Scan(&exists)
	if err != nil {
		return fmt.Errorf("verify requests table: %w", err)
	}
	return nil
}

func compressionPaths(day string, decompress bool) (CompressionResult, error) {
	result := CompressionResult{Date: day}
	date, err := time.Parse(time.DateOnly, day)
	if err != nil || date.Format(time.DateOnly) != day {
		return result, fmt.Errorf("invalid date %q: expected YYYY-MM-DD", day)
	}
	if !date.Before(time.Now().UTC().Truncate(24 * time.Hour)) {
		return result, fmt.Errorf("date must be before today (UTC)")
	}
	path := filepath.Join(databaseDir, day+".db")
	result.Source, result.Destination = path, path+".zst"
	if decompress {
		result.Source, result.Destination = result.Destination, result.Source
	}
	info, err := os.Lstat(result.Source)
	if err != nil {
		return result, fmt.Errorf("stat source log: %w", err)
	}
	if !info.Mode().IsRegular() {
		return result, fmt.Errorf("source log is not a regular file")
	}
	return result, nil
}
