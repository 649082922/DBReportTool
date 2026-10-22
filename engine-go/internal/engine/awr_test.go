package engine

import (
	"strings"
	"testing"

	"dbreporttool/internal/awr"
	"dbreporttool/internal/sandata"
)

func TestAWRHeadForSlotMapsOneInstancePerSlot(t *testing.T) {
	heads := []*awr.Head{{InstanceName: "first"}, {InstanceName: "second"}}
	if got := awrHeadForSlot(heads, 0); got.InstanceName != "second" {
		t.Fatalf("last template slot should receive second instance, got %q", got.InstanceName)
	}
	if got := awrHeadForSlot(heads, 1); got.InstanceName != "first" {
		t.Fatalf("first template slot should receive first instance, got %q", got.InstanceName)
	}
}

func TestAWRSingleSlotIncludesEveryInstance(t *testing.T) {
	heads := []*awr.Head{
		{InstanceID: "1", InstanceName: "first"},
		{InstanceID: "2", InstanceName: "second"},
	}
	frag, ok := renderSection("TOP AWR报告", 0, 1, &sandata.Report{DBName: "DB"}, nil, nil, nil, nil, nil, heads, nil, nil, nil)
	if !ok {
		t.Fatal("TOP AWR section was not rendered")
	}
	xml := string(frag)
	if strings.Count(xml, "实例 / 数据库") != 2 || !strings.Contains(xml, "first") || !strings.Contains(xml, "second") {
		t.Fatalf("single slot must include both instances: %s", xml)
	}
}

func TestAWRTableIsCompactAndLabeled(t *testing.T) {
	cell := func(s string) sandata.Cell { return sandata.Cell{Text: s} }
	head := &awr.Head{
		InstanceID: "1", InstanceName: "gsprod1",
		Info: [][]sandata.Cell{
			{cell("DB Name"), cell("DB Id")}, {cell("GSPROD"), cell("123")},
			{cell("Host Name"), cell("Platform")}, {cell("dbhost01"), cell("Linux")},
			{cell("Begin Snap:"), cell("100"), cell("19-Oct-26 09:00:00")},
			{cell("End Snap:"), cell("101"), cell("19-Oct-26 10:00:00")},
			{cell("Elapsed:"), cell(""), cell("60.00 (mins)")},
			{cell("DB Time:"), cell(""), cell("12.00 (mins)")},
		},
		LoadProfile: [][]sandata.Cell{
			{cell(""), cell("Per Second"), cell("Per Transaction")},
			{cell("DB Time(s):"), cell("0.2"), cell("0.1")},
			{cell("Background CPU(s):"), cell("999"), cell("999")},
		},
		Efficiency: [][]sandata.Cell{{cell("Buffer Hit %:"), cell("99.9")}},
		TopEvents: [][]sandata.Cell{
			{cell("Event"), cell("Waits")}, {cell("DB CPU"), cell("")},
			{cell("log file sync"), cell("2")},
		},
	}
	xml := string(awrTable(&sandata.Report{DBName: "GSPROD"}, head))
	for _, want := range []string{"实例 1 · gsprod1", "dbhost01", "核心负载指标", "实例效率指标", "Top 等待事件", "log file sync"} {
		if !strings.Contains(xml, want) {
			t.Errorf("missing %q", want)
		}
	}
	if strings.Contains(xml, "Background CPU") || strings.Contains(xml, ">999<") {
		t.Fatal("unselected load-profile rows should not appear")
	}
}
