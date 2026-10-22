package rules

import (
	"strings"
	"testing"

	"dbreporttool/internal/sandata"
)

func TestRuleTablespacesUsesMaxFreeColumnOnly(t *testing.T) {
	rep := reportWithTablespaces([][]sandata.Cell{
		{{Text: "PDB"}, {Text: "Tablespace"}, {Text: "Type"}, {Text: "Status"}, {Text: "Size"}, {Text: "Max"}, {Text: "Free"}, {Text: "Max Free"}, {Text: "Pct. Free"}, {Text: "Max Free%"}},
		{{Text: "APP"}, {Text: "DATA"}, {}, {}, {}, {}, {}, {}, {Text: "5", Red: true}, {Text: "100"}},
	})
	got := RuleTablespaces(rep)
	if got.Status != "正常" {
		t.Fatalf("Pct. Free red must not override healthy Max Free%%: %#v", got)
	}
}

func TestRuleTablespacesReportsSpecificTablespace(t *testing.T) {
	rep := reportWithTablespaces([][]sandata.Cell{
		{{Text: "PDB"}, {Text: "Tablespace"}, {Text: "Type"}, {Text: "Status"}, {Text: "Size"}, {Text: "Max"}, {Text: "Free"}, {Text: "Max Free"}, {Text: "Pct. Free"}, {Text: "Max Free%"}},
		{{Text: "APP"}, {Text: "DATA"}, {}, {}, {}, {}, {}, {}, {Text: "2", Red: true}, {Text: "10", Red: true}},
	})
	got := RuleTablespaces(rep)
	if got.Status != "异常" || !strings.Contains(got.Desc, "APP.DATA(10%)") {
		t.Fatalf("unexpected result: %#v", got)
	}
}

func reportWithTablespaces(rows [][]sandata.Cell) *sandata.Report {
	return &sandata.Report{Sections: map[string][][][]sandata.Cell{"tablespaces": {rows}}}
}
