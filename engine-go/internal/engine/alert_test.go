package engine

import (
	"fmt"
	"testing"

	"dbreporttool/internal/alertlog"
	"dbreporttool/internal/indexhtml"
)

func TestMergedAlertDetailsKeepBothNodes(t *testing.T) {
	dst := &alertlog.ORAStats{Codes: map[string]int{}}
	mergeAlertStats(dst, &alertlog.ORAStats{
		Count: 1,
		Codes: map[string]int{"ORA-01653": 1},
		First: "2026-09-20 10:50:25",
		Last:  "2026-09-20 10:50:25",
		Events: []alertlog.ORAEvent{{
			Time: "2026-09-20 10:50:25", Code: "ORA-01653",
			Message: "unable to extend table", Source: "节点1",
		}},
	})
	mergeAlertStats(dst, &alertlog.ORAStats{
		Count: 1,
		Codes: map[string]int{"ORA-03136": 1},
		First: "2026-09-20 10:51:00",
		Last:  "2026-09-20 10:51:00",
		Events: []alertlog.ORAEvent{{
			Time: "2026-09-20 10:51:00", Code: "ORA-03136",
			Message: "connection timed out", Trace: "/u01/test.trc", Source: "节点2",
		}},
	})

	info := alertInfoFromLog(dst)
	if dst.Count != 2 || len(info.Groups) != 2 {
		t.Fatalf("unexpected merged result: stats=%#v info=%#v", dst, info)
	}
	if info.Groups[0].Time != "节点1 2026-09-20 10:50:25" {
		t.Fatalf("unexpected first group: %#v", info.Groups[0])
	}
	if info.Groups[1].Codes[0] != "ORA-03136" || info.Groups[1].Traces[0] != "/u01/test.trc" {
		t.Fatalf("unexpected second group: %#v", info.Groups[1])
	}
}

func TestLimitAlertGroupsKeepsBothNodes(t *testing.T) {
	var groups []indexhtml.AlertGroup
	for i := 0; i < 30; i++ {
		groups = append(groups, indexhtml.AlertGroup{Time: fmt.Sprintf("节点1 2026-09-20 10:%02d:00", i)})
	}
	for i := 0; i < 30; i++ {
		groups = append(groups, indexhtml.AlertGroup{Time: fmt.Sprintf("节点2 2026-10-20 10:%02d:00", i)})
	}

	got, truncated := limitAlertGroups(groups, 40)
	if !truncated || len(got) != 40 {
		t.Fatalf("unexpected limited result: truncated=%v len=%d", truncated, len(got))
	}
	counts := map[string]int{}
	for _, group := range got {
		counts[group.Time[:7]]++
	}
	if counts["节点1"] != 20 || counts["节点2"] != 20 {
		t.Fatalf("unexpected node distribution: %#v", counts)
	}
}
