package docx

import (
	"strings"
	"testing"
)

func TestUpdateReportDateOnlyChangesTemplateDateFields(t *testing.T) {
	xml := `<w:document xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main"><w:body>` +
		`<w:p><w:r><w:t>日期: 2026/</w:t></w:r><w:r><w:t>4/21</w:t></w:r></w:p>` +
		`<w:p><w:r><w:t>页眉 2026/4/21</w:t></w:r></w:p>` +
		`<w:p><w:r><w:t>本次数据库健康检查的数据收集主要集中在2026年4月10日，检查范围如下。</w:t></w:r></w:p>` +
		`<w:p><w:r><w:t>最近备份时间 2024-04-28 19:32:56</w:t></w:r></w:p>` +
		`</w:body></w:document>`
	d := &Document{Files: map[string][]byte{"word/document.xml": []byte(xml)}}
	if changed := d.UpdateReportDate("2026-10-10"); changed != 3 {
		t.Fatalf("changed=%d, want 3", changed)
	}
	got := string(d.XML())
	for _, want := range []string{"2026/10/10", "2026年10月10日", "2024-04-28"} {
		if !strings.Contains(got, want) {
			t.Fatalf("missing %q in %s", want, got)
		}
	}
	if strings.Contains(got, "2026/4/21") || strings.Contains(got, "2026年4月10日") {
		t.Fatalf("old template dates remain: %s", got)
	}
}
