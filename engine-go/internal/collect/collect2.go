// 采集器后半：表空间/数据文件/UNDO/RMAN/无效对象/段/切换/等待/趋势。
package collect

import (
	"database/sql"
	"fmt"
	"strings"

	"dbreporttool/internal/chartsdata"
	"dbreporttool/internal/sandata"
)

func qTablespaces(db *sql.DB, r *Result) error {
	// sandata 口径：All Size（当前合计）/Max Size（可扩展上限）/Free/Max Free
	rows, err := db.Query(QS("s11"))
	if err != nil {
		return err
	}
	defer rows.Close()
	out := [][]sandata.Cell{header("Name", "All Size", "Max Size", "Free Size", "Pct. Free", "Max Free%")}
	for rows.Next() {
		var n string
		var a, m, f_ float64
		var pct sql.NullFloat64
		if err := rows.Scan(&n, &a, &m, &f_, &pct); err == nil {
			p := int64(0)
			if pct.Valid {
				p = int64(pct.Float64)
			}
			c := cell(fmt.Sprintf("%d", p))
			if p < 20 {
				c = red(fmt.Sprintf("%d", p))
			}
			out = append(out, []sandata.Cell{cell(n), cell(fm(a)), cell(fm(m)), cell(fm(f_)), cell(""), c})
		}
	}
	r.set("tablespaces", table(out))
	return nil
}

func fm(v float64) string { return fmt.Sprintf("%.0f", v) }

func qDataFiles(db *sql.DB, r *Result) error {
	rows, err := db.Query(QS("s12"))
	if err != nil {
		return err
	}
	defer rows.Close()
	out := [][]sandata.Cell{header("Ts Name", "Filename", "File Size", "Status", "Autoextensible", "MAXBYTES")}
	for rows.Next() {
		var ts, fn, st, ae string
		var mb, mx float64
		if err := rows.Scan(&ts, &fn, &mb, &st, &ae, &mx); err == nil {
			out = append(out, []sandata.Cell{cell(ts), cell(fn), cell(fm(mb)), cell(st), cell(ae), cell(fm(mx))})
		}
	}
	r.set("data_files", table(out))
	return nil
}

func qUndoParams(db *sql.DB, r *Result) error {
	rows, err := db.Query(QS("s13"))
	if err != nil {
		return err
	}
	defer rows.Close()
	out := [][]sandata.Cell{header("Instance Name", "Name", "Value")}
	for rows.Next() {
		var a, b, c string
		if err := rows.Scan(&a, &b, &c); err == nil {
			out = append(out, []sandata.Cell{cell(a), cell(b), cell(c)})
		}
	}
	r.set("undo_retention_parameters", table(out))
	return nil
}

func qUndoContention(db *sql.DB, r *Result) error {
	rows, err := db.Query(QS("s14"))
	if err != nil {
		return err
	}
	defer rows.Close()
	out := [][]sandata.Cell{header("UNDO Segment Name", "Gets", "Waits", "Hit Ratio")}
	for rows.Next() {
		var n string
		var g, w float64
		var hr sql.NullFloat64
		if err := rows.Scan(&n, &g, &w, &hr); err == nil {
			out = append(out, []sandata.Cell{cell(n), cell(fm(g)), cell(fm(w)), cell(fmt.Sprintf("%.2f", hr.Float64))})
		}
	}
	r.set("undo_segment_contention", table(out))
	return nil
}

func qUndoSegments(db *sql.DB, r *Result) error {
	rows, err := db.Query(QS("s15"))
	if err != nil {
		return err
	}
	defer rows.Close()
	out := [][]sandata.Cell{header("Instance", "Segment", "Status", "Size/MB", "Extents", "Shrinks", "Wraps")}
	for rows.Next() {
		var i1, n1, s1 string
		var sz, ex, sh, wr float64
		var shn, wrn sql.NullFloat64
		if err := rows.Scan(&i1, &n1, &s1, &sz, &ex, &shn, &wrn); err == nil {
			sh, wr = shn.Float64, wrn.Float64
			row := []sandata.Cell{cell(i1), cell(n1), cell(s1), cell(fm(sz)), cell(fm(ex)), cell(fm(sh)), cell(fm(wr))}
			if strings.EqualFold(s1, "ONLINE") {
				row[2] = cell(s1)
			}
			out = append(out, row)
		}
	}
	r.set("undo_segments", table(out))
	return nil
}

func qRmanSets(db *sql.DB, r *Result) error {
	rows, err := db.Query(QS("s16"))
	if err != nil {
		return err
	}
	defer rows.Close()
	out := [][]sandata.Cell{header("BS Key", "Backup Type", "Device Type", "Start Time", "End Time", "Elapsed Seconds", "Tag")}
	n := 0
	for rows.Next() && n < 60 {
		var k, bt, dt, st, et, tg string
		var el float64
		if err := rows.Scan(&k, &bt, &dt, &st, &et, &el, &tg); err == nil {
			out = append(out, []sandata.Cell{cell(k), cell(bt), cell(dt), cell(st), cell(et), cell(fm(el)), cell(tg)})
			n++
		}
	}
	// 头尾合并展示（表头 + 最近 45 行）
	if len(out) > 46 {
		out = append(out[:1], out[len(out)-45:]...)
	}
	r.set("rman_backup_sets", table(out))
	return nil
}

func qRmanConfig(db *sql.DB, r *Result) error {
	rows, err := db.Query(QS("s17"))
	if err != nil {
		return err
	}
	defer rows.Close()
	out := [][]sandata.Cell{header("Name", "Value")}
	for rows.Next() {
		var n, v string
		if err := rows.Scan(&n, &v); err == nil {
			out = append(out, []sandata.Cell{cell(n), cell(v)})
		}
	}
	r.set("rman_configuration", table(out))
	return nil
}

func qInvalidObjects(db *sql.DB, r *Result) error {
	rows, err := db.Query(QS("s18"))
	if err != nil {
		return err
	}
	defer rows.Close()
	out := [][]sandata.Cell{header("Owner", "Object Name", "Object Type", "Status")}
	for rows.Next() {
		var o, n, t, s string
		if err := rows.Scan(&o, &n, &t, &s); err == nil {
			out = append(out, []sandata.Cell{cell(o), cell(n), cell(t), red(s)})
		}
	}
	r.set("invalid_objects", table(out))
	return nil
}

func qSystemTSObjects(db *sql.DB, r *Result) error {
	rows, err := db.Query(QS("s19"))
	if err != nil {
		return err
	}
	defer rows.Close()
	out := [][]sandata.Cell{header("Owner", "Segment Name", "Type", "Size/MB")}
	n := 0
	for rows.Next() && n < 50 {
		var o, s, t string
		var mb float64
		if err := rows.Scan(&o, &s, &t, &mb); err == nil {
			out = append(out, []sandata.Cell{cell(o), cell(s), cell(t), cell(fm(mb))})
			n++
		}
	}
	r.set("objects_in_the_system_tablespace", table(out))
	return nil
}

func qTopSegments(db *sql.DB, r *Result) error {
	rows, err := db.Query(QS("s20"))
	if err != nil {
		// 11g 无 FETCH FIRST
		rows, err = db.Query(QS("s21"))
		if err != nil {
			return err
		}
	}
	defer rows.Close()
	out := [][]sandata.Cell{header("Owner", "Segment Name", "Partition", "Type", "Tablespace", "Size_MB", "Extents")}
	for rows.Next() {
		var o, s, p, t, ts string
		var mb, ex float64
		var pn sql.NullString
		if err := rows.Scan(&o, &s, &pn, &t, &ts, &mb, &ex); err == nil {
			p = pn.String
			out = append(out, []sandata.Cell{cell(o), cell(s), cell(p), cell(t), cell(ts), cell(fm(mb)), cell(fm(ex))})
		}
	}
	r.set("top_10_segments_by_size", table(out))
	return nil
}

// qRedoSwitches 按小时归档量 = 切换次数（v$archived_log），等价 sandata 矩阵口径。
func qRedoSwitches(db *sql.DB, r *Result) error {
	rows, err := db.Query(QS("s22"))
	if err != nil {
		return err
	}
	defer rows.Close()
	// 聚合成 Day/Time 矩阵（与 sandata 同构：日期 × 24 小时 + Total）
	dayMap := map[string]map[int]int{}
	var dayOrder []string
	var day string
	for rows.Next() {
		var d, h string
		var c int
		if err := rows.Scan(&d, &h, &c); err == nil {
			if d != day {
				day = d
				if _, ok := dayMap[d]; !ok {
					dayMap[d] = map[int]int{}
					dayOrder = append(dayOrder, d)
				}
			}
			var hi int
			fmt.Sscanf(h, "%d", &hi)
			dayMap[d][hi] = c
		}
	}
	out := [][]sandata.Cell{header("Day/Time")}
	for hh := 0; hh < 24; hh++ {
		out[0] = append(out[0], cell(fmt.Sprintf("%02d", hh)))
	}
	out[0] = append(out[0], cell("Total"))
	totalAll := 0
	for _, d := range dayOrder {
		row := []sandata.Cell{cell(d)}
		dayTotal := 0
		for hh := 0; hh < 24; hh++ {
			v := dayMap[d][hh]
			dayTotal += v
			row = append(row, cell(itoa0(v)))
		}
		row = append(row, cell(fmt.Sprintf("%d", dayTotal)))
		out = append(out, row)
		totalAll += dayTotal
	}
	// Average / Total 行
	avgRow := []sandata.Cell{cell("Average:")}
	totRow := []sandata.Cell{cell("Total:")}
	for hh := 0; hh < 24; hh++ {
		s := 0
		for _, d := range dayOrder {
			s += dayMap[d][hh]
		}
		avgRow = append(avgRow, cell(""))
		totRow = append(totRow, cell(""))
	}
	if len(dayOrder) > 0 {
		avgRow = append(avgRow, cell(fmt.Sprintf("%.1f", float64(totalAll)/float64(len(dayOrder)))))
	} else {
		avgRow = append(avgRow, cell(""))
	}
	totRow = append(totRow, cell(fmt.Sprintf("%d", totalAll)))
	out = append(out, avgRow, totRow)
	r.set("redo_logs", r.Rep.Sections["redo_logs"]...) // 保留清单
	// 存切换矩阵到独立位置（引擎 renderSection 读 Switches.Rows）
	r.Rep.Switches.Rows = out
	return nil
}

func itoa0(v int) string {
	if v == 0 {
		return ""
	}
	return fmt.Sprintf("%d", v)
}

// qTopWaits 与 sandata 完全同款 SQL（get_top_waits 的 txt 输出版），按天聚合。
func qTopWaits(db *sql.DB, r *Result) error {
	rows, err := db.Query(QS("s23"))
	if err != nil {
		return err
	}
	defer rows.Close()
	dayMap := map[string]map[string]float64{}
	var order []string
	for rows.Next() {
		var d, e string
		var v float64
		if err := rows.Scan(&d, &e, &v); err == nil {
			if _, ok := dayMap[d]; !ok {
				dayMap[d] = map[string]float64{}
				order = append(order, d)
			}
			dayMap[d][e] += v
		}
	}
	r.TopWaits = make([]chartsdata.DayWaits, 0, len(order))
	for _, d := range order {
		r.TopWaits = append(r.TopWaits, chartsdata.DayWaits{Day: d, Events: dayMap[d]})
	}
	return nil
}

// qTrends DB Time/逻辑读/物理读按小时（等价 Charts/dbtime_N.txt 等）。
func qTrends(db *sql.DB, r *Result) error {
	rows, err := db.Query(QS("s24"))
	if err != nil {
		return err
	}
	defer rows.Close()
	r.Trends = map[string][]chartsdata.Point{}
	for rows.Next() {
		var ts string
		var dbt, logical, phys sql.NullFloat64
		if err := rows.Scan(&ts, &dbt, &logical, &phys); err == nil {
			if dbt.Valid {
				r.Trends["dbtime"] = append(r.Trends["dbtime"], chartsdata.Point{Time: ts, Value: dbt.Float64})
			}
			if logical.Valid {
				r.Trends["logical"] = append(r.Trends["logical"], chartsdata.Point{Time: ts, Value: logical.Float64})
			}
			if phys.Valid {
				r.Trends["physical"] = append(r.Trends["physical"], chartsdata.Point{Time: ts, Value: phys.Float64})
			}
		}
	}
	return nil
}
