package engine

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"dbreporttool/internal/docx"
	"dbreporttool/internal/projects"
)

func TestGenerateHTMLReportUsesBuiltinTemplateAndProjectInfo(t *testing.T) {
	root := t.TempDir()
	htmlPath := filepath.Join(root, "MySQL_192.168.1.20_巡检报告.html")
	html := `<!doctype html><html><head><title>MySQL Report</title></head><body>
<div>巡检时间：2026-10-23 10:19:44</div>
<a name="db_base_info"></a><font>● 数据库基本信息</font>
<table><tr><th>db_name</th><th>Server_version</th></tr><tr><td>HTML_DATA_MARKER</td><td>8.0.41</td></tr></table>
<a name="IMPORTANT_INIT"></a><font>● 一些重要的参数</font>
<table><tr><th>name</th><th>value</th></tr><tr><td>max_connections</td><td>200</td></tr></table>
</body></html>`
	if err := os.WriteFile(htmlPath, []byte(html), 0o644); err != nil {
		t.Fatal(err)
	}
	output := filepath.Join(root, "report.docx")
	result := GenerateHTMLReport(
		htmlPath,
		"MySQL",
		"builtin:mysql",
		output,
		"2026-10-23",
		func(string, int) {},
		projects.Info{
			Name:      "示例项目",
			Client:    "示例客户",
			Inspector: "巡检人员",
			Brand:     "sandata",
		}.ToDocx(),
	)
	if result["success"] != true {
		t.Fatalf("generation failed: %#v", result)
	}
	generated, err := docx.Open(output)
	if err != nil {
		t.Fatal(err)
	}
	xml := string(generated.XML())
	for _, marker := range []string{"HTML_DATA_MARKER", "max_connections", "示例项目", "示例客户", "巡检人员"} {
		if !strings.Contains(xml, marker) {
			t.Fatalf("generated document missing %q", marker)
		}
	}
	applied, ok := result["projectApplied"].([]string)
	if !ok {
		t.Fatalf("unexpected projectApplied: %#v", result["projectApplied"])
	}
	for _, marker := range []string{"封面Logo", "页头Logo"} {
		if !containsString(applied, marker) {
			t.Fatalf("project data did not apply %s: %#v", marker, applied)
		}
	}
}

func TestGenerateHTMLReportRejectsWrongBuiltinTemplate(t *testing.T) {
	root := t.TempDir()
	htmlPath := filepath.Join(root, "MySQL_192.168.1.20_巡检报告.html")
	if err := os.WriteFile(htmlPath, []byte(`<html><body><a name="db_base_info"></a><font>数据库基本信息</font><table><tr><td>ok</td></tr></table></body></html>`), 0o644); err != nil {
		t.Fatal(err)
	}
	result := GenerateHTMLReport(htmlPath, "MySQL", "builtin:postgresql", filepath.Join(root, "bad.docx"), "", func(string, int) {}, projects.Info{}.ToDocx())
	if result["success"] != false {
		t.Fatalf("expected mismatched template to fail: %#v", result)
	}
}

func containsString(values []string, want string) bool {
	for _, value := range values {
		if value == want {
			return true
		}
	}
	return false
}
