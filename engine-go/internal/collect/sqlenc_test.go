package collect

import (
	"strings"
	"testing"
)

// TestQSDecodesSQL 黑盒探测密文表：已知 id 全部可解码且为 SQL 文本。
func TestQSDecodesSQL(t *testing.T) {
	ids := make([]string, 0, 26)
	for i := 1; i <= 24; i++ {
		ids = append(ids, strings.TrimSpace(strings.Repeat("", 0)+itoa2(i)))
	}
	ids = append(ids, "probe01", "probe02")
	for _, id := range ids {
		s := QS(id)
		if s == "" {
			t.Fatalf("QS(%s) 解码为空", id)
		}
		up := strings.ToUpper(s)
		if !strings.Contains(up, "SELECT") && !strings.Contains(up, "WITH ") {
			t.Fatalf("QS(%s) 非 SQL 文本: %.60s", id, s)
		}
	}
	if !strings.Contains(QS("s01"), "v$version") {
		t.Fatalf("s01 应为 banner 查询: %.60s", QS("s01"))
	}
}

func itoa2(n int) string {
	if n < 10 {
		return "s0" + string(rune('0'+n))
	}
	return "s" + string(rune('0'+n/10)) + string(rune('0'+n%10))
}
