package gui

import (
	"archive/tar"
	"compress/gzip"
	"os"
	"path/filepath"
	"testing"
)

func TestScanRootDetailedArchivesAndNestedTemplate(t *testing.T) {
	root := t.TempDir()
	writeTestArchive(t, filepath.Join(root, "gscdb1_20261010.tar.gz"), "dataCollector_host1_20261010")
	writeTestArchive(t, filepath.Join(root, "gscdb2_20261010.tar.gz"), "dataCollector_host2_20261010")
	tplDir := filepath.Join(root, "模板")
	if err := os.MkdirAll(tplDir, 0o755); err != nil {
		t.Fatal(err)
	}
	tpl := filepath.Join(tplDir, "gscdb巡检报告.docx")
	if err := os.WriteFile(tpl, []byte("fixture"), 0o644); err != nil {
		t.Fatal(err)
	}

	dbs, warnings := ScanRootDetailed(root)
	if len(warnings) != 0 {
		t.Fatalf("unexpected warnings: %v", warnings)
	}
	if len(dbs) != 1 || dbs[0].Key != "host" {
		t.Fatalf("unexpected databases: %#v", dbs)
	}
	// 外部包名 gscdb 记入 AltKeys，模板按 AltKey 兜底命中
	if len(dbs[0].AltKeys) != 1 || dbs[0].AltKeys[0] != "gscdb" {
		t.Fatalf("expected alt key gscdb, got %#v", dbs[0].AltKeys)
	}
	if len(dbs[0].NodeDirs) != 2 {
		t.Fatalf("expected two nodes, got %#v", dbs[0].NodeDirs)
	}
	if dbs[0].Template != tpl {
		t.Fatalf("template mismatch: got %q want %q", dbs[0].Template, tpl)
	}
}

func TestScanRootDetailedWarnsOnCorruptArchive(t *testing.T) {
	root := t.TempDir()
	bad := filepath.Join(root, "prod1_20261010.tar.gz")
	if err := os.WriteFile(bad, []byte("not gzip"), 0o644); err != nil {
		t.Fatal(err)
	}
	_, warnings := ScanRootDetailed(root)
	if len(warnings) != 1 {
		t.Fatalf("expected one warning, got %v", warnings)
	}
}

func writeTestArchive(t *testing.T, path, collector string) {
	t.Helper()
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	gz := gzip.NewWriter(f)
	tw := tar.NewWriter(gz)
	data := []byte("fixture")
	name := collector + "/index.html"
	if err := tw.WriteHeader(&tar.Header{Name: name, Mode: 0o644, Size: int64(len(data))}); err != nil {
		t.Fatal(err)
	}
	if _, err := tw.Write(data); err != nil {
		t.Fatal(err)
	}
	if err := tw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := gz.Close(); err != nil {
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
}
