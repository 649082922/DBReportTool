// Package collect 在线巡检采集器：go-ora 直连目标库，执行 sandata 同源 SQL，
// 产出与离线引擎（sandata HTML 解析）同构的数据，复用全部规则与渲染。
//
// OS 层检查项（df/内存/hosts/users/groups/messages）在线模式不可采，标注缺失。
package collect

import (
	"database/sql"
	"fmt"
	"strings"

	"dbreporttool/internal/chartsdata"
	"dbreporttool/internal/sandata"
)

// Result 一次在线采集的全部产出（sandata.Report 兼容 + 附注）。
type Result struct {
	Rep      *sandata.Report
	Notes    []string // 采集限制说明（OS 层缺失等）
	ConnInfo string   // ip:port/service
	TopWaits []chartsdata.DayWaits
	Trends   map[string][]chartsdata.Point
}

// Collect 连接目标库并执行全量采集。
func Collect(dsn, connInfo string) (*Result, error) {
	db, err := sql.Open("oracle", dsn)
	if err != nil {
		return nil, err
	}
	defer db.Close()
	if err := db.Ping(); err != nil {
		return nil, fmt.Errorf("连接失败: %w", err)
	}
	r := &Result{ConnInfo: connInfo, Rep: &sandata.Report{Sections: map[string][][][]sandata.Cell{}}}
	r.Rep.Instances = []string{} // 避免前端 null

	type step struct {
		name string
		fn   func(*sql.DB, *Result) error
	}
	steps := []step{
		{"version", qVersion},
		{"dbinfo", qDBInfo},
		{"parameters", qParameters},
		{"nls", qNLS},
		{"control_files", qControlFiles},
		{"instance_overview", qInstanceOverview},
		{"redo_logs", qRedoLogs},
		{"scn", qSCN},
		{"tablespaces", qTablespaces},
		{"data_files", qDataFiles},
		{"undo_params", qUndoParams},
		{"undo_contention", qUndoContention},
		{"undo_segments", qUndoSegments},
		{"rman_sets", qRmanSets},
		{"rman_config", qRmanConfig},
		{"invalid_objects", qInvalidObjects},
		{"system_ts_objects", qSystemTSObjects},
		{"top_segments", qTopSegments},
		{"redo_switches", qRedoSwitches},
		{"top_waits", qTopWaits},
		{"trends", qTrends},
	}
	failed := 0
	for _, s := range steps {
		if err := s.fn(db, r); err != nil {
			failed++
			r.Notes = append(r.Notes, fmt.Sprintf("%s: %v", s.name, err))
		}
	}
	r.Notes = append(r.Notes, "在线模式：OS 层检查项（文件系统/内存/系统日志等）未采集")
	if failed > 3 {
		return r, fmt.Errorf("%d/%d 项采集失败", failed, len(steps))
	}
	return r, nil
}

// ---- 工具 ----

func cell(s string) sandata.Cell { return sandata.Cell{Text: strings.TrimSpace(s)} }
func red(s string) sandata.Cell  { return sandata.Cell{Text: strings.TrimSpace(s), Red: true} }

func table(rows [][]sandata.Cell) [][]sandata.Cell { return rows }

// header 构造表头行。
func header(cols ...string) []sandata.Cell {
	var out []sandata.Cell
	for _, c := range cols {
		out = append(out, cell(c))
	}
	return out
}

// setSection 写入（保证至少空表存在）。
func (r *Result) set(anchor string, tables ...[][]sandata.Cell) {
	r.Rep.Sections[anchor] = tables
}

// ---- 各查询 ----

func qVersion(db *sql.DB, r *Result) error {
	rows, err := db.Query(QS("s01"))
	if err != nil {
		return err
	}
	defer rows.Close()
	var out [][]sandata.Cell
	out = append(out, header("Banner"))
	for rows.Next() {
		var b string
		if err := rows.Scan(&b); err == nil {
			out = append(out, []sandata.Cell{cell(b)})
		}
	}
	r.set("version", table(out))
	return nil
}

func qDBInfo(db *sql.DB, r *Result) error {
	var name, host, inst, ver, rac, openMode string
	err := db.QueryRow(QS("s02")).Scan(&name, &host, &inst, &ver, &rac, &openMode)
	if err != nil {
		return err
	}
	r.Rep.DBName = name
	r.Rep.DBVersion = ver
	r.Rep.Instances = append(r.Rep.Instances, inst)
	out := [][]sandata.Cell{
		header("Item", "Value"),
		{cell("DB Name"), cell(name)},
		{cell("Host"), cell(host)},
		{cell("Instance"), cell(inst)},
		{cell("Version"), cell(ver)},
		{cell("RAC"), cell(rac)},
		{cell("Open Mode"), cell(openMode)},
	}
	r.set("database_instance_overview", table(out))
	return nil
}

func qParameters(db *sql.DB, r *Result) error {
	rows, err := db.Query(QS("s03"))
	if err != nil {
		return err
	}
	defer rows.Close()
	out := [][]sandata.Cell{header("Name", "Value", "Default")}
	for rows.Next() {
		var n, v, d string
		var nv, dv sql.NullString
		if err := rows.Scan(&n, &nv, &dv); err == nil {
			v, d = nv.String, dv.String
			row := []sandata.Cell{cell(n), cell(v), cell(d)}
			out = append(out, row)
		}
	}
	r.set("initialization_parameters", table(out))
	return nil
}

func qNLS(db *sql.DB, r *Result) error {
	rows, err := db.Query(QS("s04"))
	if err != nil {
		return err
	}
	defer rows.Close()
	out := [][]sandata.Cell{header("Parameter", "Value")}
	for rows.Next() {
		var p, v string
		if err := rows.Scan(&p, &v); err == nil {
			out = append(out, []sandata.Cell{cell(p), cell(v)})
		}
	}
	r.set("nls_parameters", table(out))
	return nil
}

func qControlFiles(db *sql.DB, r *Result) error {
	var cf string
	if err := db.QueryRow(QS("s05")).Scan(&cf); err != nil {
		return err
	}
	out := [][]sandata.Cell{header("Control File")}
	for _, p := range strings.Split(cf, ",") {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, []sandata.Cell{cell(p)})
		}
	}
	r.set("control_files", table(out))
	return nil
}

func qInstanceOverview(db *sql.DB, r *Result) error {
	rows, err := db.Query(QS("s06"))
	if err != nil {
		return err
	}
	defer rows.Close()
	out := [][]sandata.Cell{header("Instance", "Host", "Status", "Log Mode", "Role")}
	for rows.Next() {
		var a, b, c, e, f string
		if err := rows.Scan(&a, &b, &c, &e, &f); err == nil {
			out = append(out, []sandata.Cell{cell(a), cell(b), cell(c), cell(e), cell(f)})
		}
	}
	r.set("database_instance_overview", table(out))
	return nil
}

func qRedoLogs(db *sql.DB, r *Result) error {
	rows, err := db.Query(QS("s07"))
	if err != nil {
		return err
	}
	defer rows.Close()
	out := [][]sandata.Cell{header("Instance Name", "Group Number", "Member", "Status", "Size/MB", "Archived?")}
	// instance name 用 gv$ 视图关联获得；简化用 thread#
	for rows.Next() {
		var g, t, m, s string
		var mb float64
		var ar string
		if err := rows.Scan(&g, &t, &m, &s, &mb, &ar); err == nil {
			out = append(out, []sandata.Cell{cell("thread " + t), cell(g), cell(m), cell(s), cell(fmt.Sprintf("%.0f", mb)), cell(ar)})
		}
	}
	r.set("redo_logs", table(out))
	return nil
}

func qSCN(db *sql.DB, r *Result) error {
	var scn string
	var ts string
	if err := db.QueryRow(QS("s08")).Scan(&scn); err != nil {
		return err
	}
	_ = db.QueryRow(QS("s09")).Scan(&ts)
	// Headroom：以 SCN 速率外推（sandata 口径为基于 AWR 的计算；在线模式给出当前值与简化 Headroom）
	var rate float64
	_ = db.QueryRow(QS("s10")).Scan(&rate)
	headroom := ""
	if rate > 0 {
		maxSCN := 2.10e+13 // 11g 默认 _max_scn_auto_rollover 前的天花板量级
		headroom = fmt.Sprintf("%.1f", (maxSCN-float64(parseF(scn)))/rate/86400/1000000)
	}
	r.Rep.SCN = sandata.SCNInfo{Time: ts, Value: scn, Headroom: headroom}
	return nil
}

func parseF(s string) float64 {
	var f float64
	fmt.Sscanf(s, "%f", &f)
	return f
}
