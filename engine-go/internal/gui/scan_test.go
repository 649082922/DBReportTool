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
	for _, collector := range []string{"dataCollector_host1_20261010", "dataCollector_host2_20261010"} {
		dir := filepath.Join(root, collector)
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "index.html"), []byte("fixture"), 0o644); err != nil {
			t.Fatal(err)
		}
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
	for _, nodeDir := range dbs[0].NodeDirs {
		if filepath.Dir(nodeDir) != root {
			t.Fatalf("expected unpacked collector directory to win over archive cache: %#v", dbs[0].NodeDirs)
		}
	}
	if dbs[0].DBType != "Oracle" || dbs[0].SourceKind != "collector" || !dbs[0].CanGenerate {
		t.Fatalf("unexpected Oracle scan metadata: %#v", dbs[0])
	}
	if dbs[0].Template != tpl {
		t.Fatalf("template mismatch: got %q want %q", dbs[0].Template, tpl)
	}
}

func TestScanRootDetailedKeepsStandaloneHTMLReportsIndependent(t *testing.T) {
	root := t.TempDir()
	htmlNames := []string{
		"DM8_192.168.2.93_巡检报告.html",
		"KingbaseES_192.168.2.95_巡检报告.html",
		"MySQL_192.168.2.122_巡检报告.html",
		"MySQL_192.168.2.217_巡检报告.html",
		"MySQL_192.168.2.236_巡检报告.html",
		"MySQL_192.168.2.237_巡检报告.html",
		"MySQL_192.168.2.243_巡检报告.html",
		"MySQL_192.168.2.245_巡检报告.html",
		"PostgreSQL_192.168.2.240_巡检报告.html",
	}
	for _, name := range htmlNames {
		if err := os.WriteFile(filepath.Join(root, name), []byte("fixture"), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	for _, node := range []string{"dataCollector_rac19c1_20261020", "dataCollector_rac19c2_20261020"} {
		nodeDir := filepath.Join(root, node)
		if err := os.MkdirAll(nodeDir, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(nodeDir, "index.html"), []byte("oracle"), 0o644); err != nil {
			t.Fatal(err)
		}
		// Oracle 采集目录内部即使有类似文件名，也不能进入独立 HTML 扫描通道。
		if err := os.WriteFile(filepath.Join(nodeDir, "MySQL_10.0.0.1_巡检报告.html"), []byte("nested"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(root, "alert_ORA19C1.log.html"), []byte("oracle alert"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "MySQL_192.168.2.1_其他报告.html"), []byte("wrong suffix"), 0o644); err != nil {
		t.Fatal(err)
	}
	nestedDir := filepath.Join(root, "另一个项目")
	if err := os.MkdirAll(nestedDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(nestedDir, "MySQL_10.0.0.2_巡检报告.html"), []byte("nested project"), 0o644); err != nil {
		t.Fatal(err)
	}

	dbs, warnings := ScanRootDetailed(root)
	if len(warnings) != 0 {
		t.Fatalf("unexpected warnings: %v", warnings)
	}
	if len(dbs) != len(htmlNames)+1 {
		t.Fatalf("expected %d scan rows, got %d: %#v", len(htmlNames)+1, len(dbs), dbs)
	}

	htmlCount := 0
	mysqlCount := 0
	oracleCount := 0
	wantBuiltin := map[string]string{
		"DM8":        "builtin:dm8",
		"KingbaseES": "builtin:kingbasees",
		"MySQL":      "builtin:mysql",
		"PostgreSQL": "builtin:postgresql",
	}
	for _, db := range dbs {
		switch db.SourceKind {
		case "html":
			htmlCount++
			if len(db.HTMLFiles) != 1 || len(db.NodeDirs) != 0 || !db.CanGenerate {
				t.Fatalf("HTML report was not isolated: %#v", db)
			}
			if db.DBType == "MySQL" {
				mysqlCount++
			}
			if db.Template != wantBuiltin[db.DBType] {
				t.Fatalf("unexpected builtin template for %s: %q", db.DBType, db.Template)
			}
		case "collector":
			oracleCount++
			if db.DBType != "Oracle" || len(db.NodeDirs) != 2 || len(db.HTMLFiles) != 0 || !db.CanGenerate {
				t.Fatalf("Oracle collector was not isolated: %#v", db)
			}
		default:
			t.Fatalf("unexpected source kind: %#v", db)
		}
	}
	if htmlCount != 9 || mysqlCount != 6 || oracleCount != 1 {
		t.Fatalf("unexpected result counts: html=%d mysql=%d oracle=%d", htmlCount, mysqlCount, oracleCount)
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
