package backup

import (
	"archive/tar"
	"archive/zip"
	"compress/gzip"
	"context"
	"database/sql"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestImportRejectsUnsafeArchivePath(t *testing.T) {
	archivePath := filepath.Join(t.TempDir(), "unsafe.nrbackup")
	file, err := os.Create(archivePath)
	if err != nil {
		t.Fatal(err)
	}
	gzipWriter := gzip.NewWriter(file)
	tarWriter := tar.NewWriter(gzipWriter)
	if err := tarWriter.WriteHeader(&tar.Header{Name: "../evil", Mode: 0o600, Size: int64(len("bad"))}); err != nil {
		t.Fatal(err)
	}
	if _, err := tarWriter.Write([]byte("bad")); err != nil {
		t.Fatal(err)
	}
	if err := tarWriter.Close(); err != nil {
		t.Fatal(err)
	}
	if err := gzipWriter.Close(); err != nil {
		t.Fatal(err)
	}
	if err := file.Close(); err != nil {
		t.Fatal(err)
	}

	service := NewService(nil, "sqlite", "sqlite:///tmp/nora.sqlite3")
	_, err = service.Import(context.Background(), archivePath)
	if err == nil || !strings.Contains(err.Error(), "unsafe paths") {
		t.Fatalf("expected unsafe path error, got %v", err)
	}
}

func TestSafeExtractRejectsOversizedEntry(t *testing.T) {
	archivePath := filepath.Join(t.TempDir(), "oversized.nrbackup")
	file, err := os.Create(archivePath)
	if err != nil {
		t.Fatal(err)
	}
	gzipWriter := gzip.NewWriter(file)
	tarWriter := tar.NewWriter(gzipWriter)
	if err := tarWriter.WriteHeader(&tar.Header{Name: "large", Mode: 0o600, Size: maxBackupExtractBytes + 1}); err != nil {
		t.Fatal(err)
	}
	if err := gzipWriter.Close(); err != nil {
		t.Fatal(err)
	}
	if err := file.Close(); err != nil {
		t.Fatal(err)
	}

	err = safeExtract(archivePath, t.TempDir())
	if err == nil || !strings.Contains(err.Error(), "too large") {
		t.Fatalf("expected extraction size limit error, got %v", err)
	}
}

func TestSafeExtractSupportsZipBackups(t *testing.T) {
	archivePath := filepath.Join(t.TempDir(), "backup.zip")
	file, err := os.Create(archivePath)
	if err != nil {
		t.Fatal(err)
	}
	writer := zip.NewWriter(file)
	for name, content := range map[string]string{ManifestName: `{"format":"nora"}`, "files/nora_env": "PANEL_DOMAIN=example.com\n"} {
		entry, err := writer.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := entry.Write([]byte(content)); err != nil {
			t.Fatal(err)
		}
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	if err := file.Close(); err != nil {
		t.Fatal(err)
	}

	destination := t.TempDir()
	if err := safeExtract(archivePath, destination); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{ManifestName, "files/nora_env"} {
		if _, err := os.Stat(filepath.Join(destination, filepath.FromSlash(name))); err != nil {
			t.Fatalf("extracted %s: %v", name, err)
		}
	}
}

func TestImportRejectsInvalidManifest(t *testing.T) {
	archivePath := filepath.Join(t.TempDir(), "invalid.nrbackup")
	writeBackupArchiveForTest(t, archivePath, map[string][]byte{
		ManifestName: []byte(`{"format":"wrong","version":1}`),
	})
	service := NewService(nil, "sqlite", "sqlite:///tmp/nora.sqlite3")
	_, err := service.Import(context.Background(), archivePath)
	if err == nil || !strings.Contains(err.Error(), "Invalid backup manifest format") {
		t.Fatalf("expected invalid manifest error, got %v", err)
	}
}

func TestLoadManifestSupportsCurrentAndLegacyFormats(t *testing.T) {
	for _, format := range []string{Format, LegacyFormat} {
		path := filepath.Join(t.TempDir(), "manifest.json")
		if err := os.WriteFile(path, []byte(`{"format":"`+format+`","version":1,"scope":"database"}`), 0o600); err != nil {
			t.Fatal(err)
		}
		m, err := loadManifest(path)
		if err != nil || m.Format != format {
			t.Fatalf("format %q: got m=%#v err=%v", format, m, err)
		}
	}
}

func TestMySQLMissingDumpTool(t *testing.T) {
	t.Setenv("PATH", filepath.Join(t.TempDir(), "empty-bin"))
	service := NewService(nil, "mysql", "mysql://user:pass@127.0.0.1:3306/nora")
	_, err := service.Export(context.Background(), ScopeDatabase)
	if err == nil || !strings.Contains(err.Error(), "Required database tool is not installed") {
		t.Fatalf("expected missing tool error, got %v", err)
	}
}

func TestFullRestoreKeepsDestinationMySQLCredentials(t *testing.T) {
	targetEnv := filepath.Join(t.TempDir(), "nora_env")
	if err := os.WriteFile(targetEnv, []byte(strings.Join([]string{
		`NORA_DATABASE_FLAVOR="mysql"`,
		`MYSQL_DATABASE="nora"`,
		`MYSQL_USER="nora"`,
		`MYSQL_PASSWORD="destination-password"`,
		`MYSQL_ROOT_PASSWORD="destination-root-password"`,
		`SQLALCHEMY_DATABASE_URL="mysql+pymysql://nora:destination-password@127.0.0.1:3306/nora"`,
	}, "\n")+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	filesDir := t.TempDir()
	sourceEnv := filepath.Join(filesDir, "nora_env")
	if err := os.WriteFile(sourceEnv, []byte(strings.Join([]string{
		`PANEL_DOMAIN="source.example.com"`,
		`MYSQL_PASSWORD="source-password"`,
		`MYSQL_ROOT_PASSWORD="source-root-password"`,
		`SQLALCHEMY_DATABASE_URL="mysql+pymysql://nora:source-password@127.0.0.1:3306/nora"`,
	}, "\n")+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	service := NewService(nil, "mysql", "mysql+pymysql://nora:destination-password@127.0.0.1:3306/nora", WithFileRoots([]FileRoot{
		{ArchiveName: "nora_env", Path: targetEnv},
	}))
	if err := service.preserveLocalDatabaseEnv(filesDir); err != nil {
		t.Fatal(err)
	}

	content, err := os.ReadFile(sourceEnv)
	if err != nil {
		t.Fatal(err)
	}
	text := string(content)
	for _, expected := range []string{
		`PANEL_DOMAIN="source.example.com"`,
		`MYSQL_PASSWORD="destination-password"`,
		`MYSQL_ROOT_PASSWORD="destination-root-password"`,
		`SQLALCHEMY_DATABASE_URL="mysql+pymysql://nora:destination-password@127.0.0.1:3306/nora"`,
	} {
		if !strings.Contains(text, expected) {
			t.Fatalf("restored env missing %q in %q", expected, text)
		}
	}
	if strings.Contains(text, "source-password") {
		t.Fatalf("restored env retained source database credentials: %q", text)
	}
}

func TestMySQLAccessDeniedBackupError(t *testing.T) {
	err := mysqlBackupCommandError("restore", "ERROR 1045 (28000): Access denied for user 'nora'@'localhost'")
	if !strings.Contains(err.Error(), "configured database credentials") || !strings.Contains(err.Error(), "MYSQL_PASSWORD") {
		t.Fatalf("expected actionable credential error, got %v", err)
	}
}

func writeBackupArchiveForTest(t *testing.T, archivePath string, files map[string][]byte) {
	t.Helper()
	file, err := os.Create(archivePath)
	if err != nil {
		t.Fatal(err)
	}
	gzipWriter := gzip.NewWriter(file)
	tarWriter := tar.NewWriter(gzipWriter)
	for name, content := range files {
		if err := tarWriter.WriteHeader(&tar.Header{Name: name, Mode: 0o600, Size: int64(len(content))}); err != nil {
			t.Fatal(err)
		}
		if _, err := tarWriter.Write(content); err != nil {
			t.Fatal(err)
		}
	}
	if err := tarWriter.Close(); err != nil {
		t.Fatal(err)
	}
	if err := gzipWriter.Close(); err != nil {
		t.Fatal(err)
	}
	if err := file.Close(); err != nil {
		t.Fatal(err)
	}
}

func TestExportAndImportSQLiteRoundTripPreservesIndexes(t *testing.T) {
	ctx := context.Background()
	sourcePath := filepath.Join(t.TempDir(), "source.sqlite3")
	sourceDB, err := sql.Open("sqlite", "file:"+sourcePath+"?_busy_timeout=30000")
	if err != nil {
		t.Fatal(err)
	}
	defer sourceDB.Close()
	if _, err := sourceDB.Exec(`CREATE TABLE items (id INTEGER PRIMARY KEY, name TEXT); CREATE UNIQUE INDEX ix_items_name ON items (name); INSERT INTO items (id, name) VALUES (1, 'alpha'), (2, 'beta')`); err != nil {
		t.Fatal(err)
	}

	exporter := NewService(sourceDB, "sqlite", "sqlite:///"+filepath.ToSlash(sourcePath))
	exported, err := exporter.Export(ctx, ScopeDatabase)
	if err != nil {
		t.Fatal(err)
	}
	defer os.Remove(exported.Path)
	if !strings.HasSuffix(exported.Filename, Extension) || !strings.HasSuffix(exported.Filename, ".nrbackup") {
		t.Fatalf("unexpected exported filename: %#v", exported)
	}

	targetPath := filepath.Join(t.TempDir(), "target.sqlite3")
	targetDB, err := sql.Open("sqlite", "file:"+targetPath+"?_busy_timeout=30000")
	if err != nil {
		t.Fatal(err)
	}
	defer targetDB.Close()
	if _, err := targetDB.Exec(`CREATE TABLE stale (id INTEGER PRIMARY KEY, value TEXT); INSERT INTO stale VALUES (1, 'old')`); err != nil {
		t.Fatal(err)
	}

	importer := NewService(targetDB, "sqlite", "sqlite:///"+filepath.ToSlash(targetPath))
	result, err := importer.Import(ctx, exported.Path)
	if err != nil {
		t.Fatal(err)
	}
	if result.Scope != ScopeDatabase || result.TablesRestored != 1 || result.RowsRestored != 2 {
		t.Fatalf("unexpected import result: %#v", result)
	}
	var indexCount int
	if err := targetDB.QueryRow(`SELECT COUNT(*) FROM sqlite_master WHERE type='index' AND name='ix_items_name'`).Scan(&indexCount); err != nil {
		t.Fatal(err)
	}
	if indexCount != 1 {
		t.Fatalf("expected restored index ix_items_name, got %d", indexCount)
	}

	// Verify legacy .rbbackup + rebecca-backup archives continue importing cleanly.
	legacyPayload, err := json.Marshal(map[string]any{
		"format":  LegacyFormat,
		"version": Version,
		"tables": []map[string]any{
			{
				"name":    "items",
				"columns": []string{"id", "name"},
				"rows":    []map[string]any{{"id": 9, "name": "legacy-rb"}},
			},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	legacyManifest, err := json.Marshal(map[string]any{"format": LegacyFormat, "version": Version, "scope": ScopeDatabase})
	if err != nil {
		t.Fatal(err)
	}
	legacyArchive := filepath.Join(t.TempDir(), "legacy.rbbackup")
	writeBackupArchiveForTest(t, legacyArchive, map[string][]byte{
		ManifestName:     legacyManifest,
		DatabaseDumpName: legacyPayload,
	})
	legacyRes, err := importer.Import(ctx, legacyArchive)
	if err != nil {
		t.Fatal(err)
	}
	if legacyRes.RowsRestored != 1 || len(legacyRes.Warnings) == 0 {
		t.Fatalf("unexpected legacy import result: %#v", legacyRes)
	}
	var restoredName string
	if err := targetDB.QueryRow(`SELECT name FROM items WHERE id = 9`).Scan(&restoredName); err != nil || restoredName != "legacy-rb" {
		t.Fatalf("expected legacy row restored, got name=%q err=%v", restoredName, err)
	}
}
