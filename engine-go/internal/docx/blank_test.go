package docx

import (
	"bytes"
	"testing"
)

func TestBuiltinTemplatesAreRegisteredAndDistinct(t *testing.T) {
	tests := map[string]string{
		"oracle":     "数据库巡检报告",
		"mysql":      "MySQL数据库健康检查报告",
		"dm8":        "DM8数据库健康检查报告",
		"kingbasees": "KingbaseES数据库健康检查报告",
		"postgresql": "PostgreSQL数据库健康检查报告",
	}
	for kind, marker := range tests {
		doc, err := OpenBlank(kind)
		if err != nil {
			t.Fatalf("OpenBlank(%q): %v", kind, err)
		}
		if !bytes.Contains(doc.XML(), []byte(marker)) {
			t.Fatalf("builtin:%s does not contain marker %q", kind, marker)
		}
	}
}

func TestOpenBlankRejectsUnknownKind(t *testing.T) {
	if _, err := OpenBlank("unknown"); err == nil {
		t.Fatal("expected unknown builtin template to fail")
	}
}
