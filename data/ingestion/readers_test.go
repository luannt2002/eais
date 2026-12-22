package ingestion

import (
	"context"
	"os"
	"path/filepath"
	"testing"
)

func TestReaderRegistryOCP(t *testing.T) {
	reg := NewReaderRegistry()
	reg.Register("custom_tsv", func(_ context.Context, _ string, _ FileSpec, _ TextExtractor) ([]map[string]string, error) {
		return []map[string]string{{"record_id": "1", "val": "ok"}}, nil
	})
	if !reg.Has("custom_tsv") {
		t.Fatal("expected custom_tsv to be registered")
	}
	rows, err := reg.Read(context.Background(), "ignored.tsv", FileSpec{Format: "custom_tsv"}, nil)
	if err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
	if len(rows) != 1 || rows[0]["val"] != "ok" {
		t.Fatalf("unexpected rows: %+v", rows)
	}
}

func TestBoundedFileSizeGuard(t *testing.T) {
	dir := t.TempDir()
	csvPath := filepath.Join(dir, "big.csv")
	if err := os.WriteFile(csvPath, []byte("a,b\n1,2\n3,4\n5,6\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := readCSV(csvPath, 8); err == nil {
		t.Fatal("expected error when file exceeds MaxBytes")
	}
}

func TestPathTraversalGuard(t *testing.T) {
	dir := t.TempDir()
	if _, err := safeUnderDir(dir, "../secret.yaml"); err == nil {
		t.Fatal("safeUnderDir must block ../ path traversal")
	}
	if _, err := safeUnderDir(dir, "/etc/passwd"); err == nil {
		t.Fatal("safeUnderDir must block absolute path")
	}
	if _, err := LoadDirectory(dir, SourceMap{EntitiesFile: "../secret.json"}); err == nil {
		t.Fatal("LoadDirectory must block ../ path traversal")
	}
	if _, err := LoadDirectory(dir, SourceMap{EntitiesFile: "/etc/passwd"}); err == nil {
		t.Fatal("LoadDirectory must block absolute path")
	}
}
