package docx

import (
	"strings"
	"testing"
	"time"
)

// TestReplaceAcrossRunsManyOccurrences 压力回归：千处出现必须毫秒级完成。
// 旧递归实现每处全文重扫，O(n²) 卡死（实测 189s CPU 不结束）。
func TestReplaceAcrossRunsManyOccurrences(t *testing.T) {
	var b strings.Builder
	b.WriteString("<w:body>")
	for i := 0; i < 1000; i++ {
		b.WriteString(`<w:p><w:r><w:t>巡检日期 2026/1/19 第`)
		b.WriteString(xmlItoa(i))
		b.WriteString(` 行</w:t></w:r></w:p>`)
	}
	b.WriteString("</w:body>")
	d := &Document{Files: map[string][]byte{}, Order: []string{}}
	d.SetXML([]byte(b.String()))

	start := time.Now()
	n := d.ReplaceAcrossRuns("2026/1/19", "2026/10/20")
	el := time.Since(start)
	if n != 1000 {
		t.Fatalf("应替换 1000 处，实际 %d", n)
	}
	if el > 2*time.Second {
		t.Fatalf("千处替换耗时 %v，退化成 O(n²)", el)
	}
	out := string(d.XML())
	if strings.Contains(out, "2026/1/19") {
		t.Fatal("仍有旧日期残留")
	}
	if !strings.Contains(out, "2026/10/20") {
		t.Fatal("新日期未写入")
	}
	t.Logf("1000 处替换耗时 %v", el)
}

func xmlInt(n int) string {
	return strings.TrimSpace(xmlItoa(n))
}

func xmlItoa(n int) string {
	if n == 0 {
		return "0"
	}
	var buf [12]byte
	i := len(buf)
	for n > 0 {
		i--
		buf[i] = byte('0' + n%10)
		n /= 10
	}
	return string(buf[i:])
}
