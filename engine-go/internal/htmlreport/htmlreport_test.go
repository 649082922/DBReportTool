package htmlreport

import (
	"os"
	"path/filepath"
	"testing"
)

func TestParseStandaloneReport(t *testing.T) {
	path := filepath.Join(t.TempDir(), "MySQL_192.168.1.20_巡检报告.html")
	html := `<!doctype html><html><head><title>MySQL Report</title></head><body>
<div>巡检时间：2026-10-23 10:19:44</div>
<a name="directory"></a><table><tr><td>目录导航</td></tr></table>
<a name="db_base_info"></a><font>● 数据库基本信息</font>
<table><tr><th>db_name</th><th>Server_version</th></tr><tr><td>demo</td><td><font color="red">8.0.41</font></td></tr></table>
<a name="binary_bin_log"></a><font>● 二进制日志</font>
<table><tr><th>File</th><th>Size</th></tr><tr><td>binlog.000001</td><td>1024</td></tr></table>
</body></html>`
	if err := os.WriteFile(path, []byte(html), 0o644); err != nil {
		t.Fatal(err)
	}

	report, err := Parse(path)
	if err != nil {
		t.Fatal(err)
	}
	if report.DBType != "MySQL" || report.Address != "192.168.1.20" {
		t.Fatalf("unexpected identity: %#v", report)
	}
	if report.ReportDate != "2026-10-23" || report.Version != "8.0.41" {
		t.Fatalf("unexpected metadata: %#v", report)
	}
	if len(report.Sections) != 2 {
		t.Fatalf("unexpected sections: %#v", report.Sections)
	}
	if !report.Sections[0].Tables[0][1][1].Red {
		t.Fatal("expected red cell metadata")
	}
	if got := report.Find("binary_bin_log"); len(got) != 1 || got[0].Title != "二进制日志" {
		t.Fatalf("unexpected Find result: %#v", got)
	}
}
