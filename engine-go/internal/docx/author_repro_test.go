package docx

import (
	"bytes"
	"encoding/xml"
	"regexp"
	"strings"
	"testing"
)

// TestApplyProjectInfoJasbkdbAuthorRepro 重现：jasbkdb 模板作者段（三段 run+书签）注入后 XML 损坏。
func TestApplyProjectInfoJasbkdbAuthorRepro(t *testing.T) {
	tpl := `E:\xwechat_files\v649082922_74eb\msg\file\2026-10\济南260929巡检\260929巡检\济南人社局数据库健康巡检报告jasbkdb.docx`
	d, err := Open(tpl)
	if err != nil {
		t.Skip("模板不可达:", err)
	}
	x := d.XML()
	// 抓注入前的目标段（RE2 无 lookahead，用非贪婪段匹配再过滤）
	re := regexp.MustCompile(`(?s)<w:p[ >].*?</w:p>`)
	var before []byte
	for _, m := range re.FindAll(x, -1) {
		if bytes.Contains(m, []byte("作者")) && bytes.Contains(m, []byte("丁鹏飞")) {
			before = m
			break
		}
	}
	t.Logf("目标段长度=%d", len(before))

	applied := d.ApplyProjectInfo(ProjectInfo{Client: "济南人社局", Vendor: "晟数科技", Inspector: "刘思汗", Auditor: "丁鹏飞", ReportDate: "2026-10-20"})
	hasTitle := false
	for _, a := range applied {
		if strings.HasPrefix(a, "标题→") {
			hasTitle = true
		}
	}
	if !hasTitle {
		t.Fatalf("大标题未替换，applied=%v", applied)
	}
	check := func(step string) {
		if err := xml.Unmarshal(d.XML(), new(interface{})); err != nil {
			i := bytes.Index(d.XML(), []byte("丁鹏飞"))
			ctx := ""
			if i >= 0 {
				lo := i - 200
				if lo < 0 {
					lo = 0
				}
				ctx = string(d.XML()[lo : i+120])
			}
			t.Fatalf("[%s] XML 损坏: %v\n丁鹏飞上下文: %s", step, err, ctx)
		}
	}
	check("ApplyProjectInfo")
	// 逐个追加后续步骤，定位破坏者
	d.UpdateReportDate("2026-10-20")
	check("UpdateReportDate")
	for _, old := range []string{"2026/1/19", "2026年1月19日", "2026-01-19"} {
		d.ReplaceAcrossRuns(old, "2026/10/20")
		check("ReplaceAcrossRuns:" + old)
	}
	// 生成流程后段
	d.RemoveTemplateSCNTable()
	check("RemoveTemplateSCNTable")
	d.RemoveSCNValueParas()
	check("RemoveSCNValueParas")
	fill := map[string]JudgeFill{
		"文件系统使用情况":       {Status: "正常", Advice: ""},
		"日志文件切换频率":       {Status: "正常"},
		"SCN Headroom情况": {Status: "异常", Desc: "SCN Headroom=-1", Advice: "关注", Abnormal: true},
		"数据库告警日志情况":      {Status: "正常"},
		"表空间":            {Status: "正常"},
		"无效对象":           {Status: "正常"},
		"备份集":            {Status: "正常"},
	}
	d.SlimJudgeShells(fill)
	check("SlimJudgeShells")
	d.AlignTemplateTables()
	check("AlignTemplateTables")
	d.AdjustSummaryTable()
	check("AdjustSummaryTable")
	d.UpdateCategorySummary(map[string][]string{
		"硬件类型系统配置信息": {}, "实例和数据库信息": {}, "数据库空间": {},
		"回滚段信息": {}, "对象信息": {}, "数据库备份": {}, "数据库性能": {},
	}, map[string]bool{"回滚段信息": true, "数据库性能": true})
	check("UpdateCategorySummary")
	out := d.XML()
	// auditor=丁鹏飞：审阅者值格应写入丁鹏飞（本测试 Auditor 即丁鹏飞，残留=正确写入）
	if !bytes.Contains(out, []byte("审阅者")) {
		t.Fatal("审阅者行丢失")
	}
	// 追加场景：auditor 为空时清占位，不留上期人名（engine 实序：先日期后注入）
	d2, err := Open(tpl)
	if err != nil {
		t.Skip("模板不可达:", err)
	}
	d2.UpdateReportDate("2026-09-29")
	d2.ApplyProjectInfo(ProjectInfo{Client: "济南人社局", Vendor: "晟数科技", Inspector: "刘思汗", ReportDate: "2026-09-29"})
	for _, old := range []string{"2026/1/19", "2026年1月19日", "2026-01-19"} {
		d2.ReplaceAcrossRuns(old, "2026/09/29")
	}
	if err := xml.Unmarshal(d2.XML(), new(interface{})); err != nil {
		t.Fatalf("auditor 空场景 XML 损坏: %v", err)
	}
	if bytes.Contains(d2.XML(), []byte("丁鹏飞")) {
		i := bytes.Index(d2.XML(), []byte("丁鹏飞"))
		t.Fatalf("auditor 空时审阅者值格仍残留上期人名，上下文: %s", d2.XML()[i-160:i+40])
	}
	_ = out
	// 找输出里作者段变成什么样
	i := bytes.Index(out, []byte("刘思汗"))
	if i < 0 {
		t.Fatalf("未找到注入的作者名")
	}
	seg := out[maxInt(0, i-300) : i+200]
	t.Logf("注入点上下文: %s", seg)
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}
