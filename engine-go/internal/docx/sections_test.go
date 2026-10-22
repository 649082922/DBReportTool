package docx

import (
	"testing"
)

func TestSectionNumbersFromTemplate(t *testing.T) {
	tpl := `E:\xwechat_files\v649082922_74eb\msg\file\2026-10\济南260929巡检\260929巡检\济南人社局数据库健康巡检报告jasbkdb.docx`
	d, err := Open(tpl)
	if err != nil {
		t.Skip("模板不可达:", err)
	}
	nums := d.SectionNumbers()
	t.Logf("提取到 %d 个编号", len(nums))
	for _, name := range []string{"文件系统使用情况", "备份集", "SCN Headroom情况", "无效对象", "表空间", "数据库告警日志情况", "日志文件切换频率"} {
		if n, ok := nums[name]; ok {
			t.Logf("%s -> %s", name, n)
		} else {
			t.Errorf("未提取到: %s", name)
		}
	}
	if nums["文件系统使用情况"] != "3.1.2" {
		t.Errorf("文件系统使用情况应为 3.1.2，实际 %s", nums["文件系统使用情况"])
	}
	if nums["备份集"] != "3.6.4" {
		t.Errorf("jasbkdb 备份集应为 3.6.4，实际 %s", nums["备份集"])
	}
}
