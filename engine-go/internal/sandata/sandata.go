// Package sandata 解析 sandata_report_v11_*_Basic.html。
//
// 结构约定（2026-09 济南 6 套库实测固化，与 Python 参照实现一致）：
//   - 25 个 <a name> 锚点段，目录区可重复锚名，取最后一个；
//   - 一个锚点段可含多张表（redo_logs = 清单+切换矩阵；undo_segment_contention = 争用+Wait statistics）；
//   - 单元格内 font color=red/#990000 为采集端告警标记。
package sandata

import (
	"fmt"
	"os"
	"regexp"
	"strings"

	"github.com/PuerkitoBio/goquery"
)

var anchorOrder = map[string]bool{
	"version": true, "initialization_parameters": true, "nls_parameters": true,
	"control_files": true, "database_instance_overview": true, "redo_logs": true,
	"scn_report": true, "tablespaces": true, "data_files": true,
	"tablespace_to_owner": true, "undo_retention_parameters": true,
	"undo_segment_contention": true, "undo_segments": true,
	"rman_backup_control_files": true, "rman_backup_pieces": true,
	"rman_backup_sets": true, "rman_backup_spfile": true, "rman_configuration": true,
	"invalid_objects": true, "objects_in_the_system_tablespace": true,
	"tables_suffering_from_row_chaining_migration": true, "top_10_segments_by_size": true,
}

// Cell 是 (文本, 红字告警) 二元组。
type Cell struct {
	Text string
	Red  bool
}

type Group struct {
	Time  string
	Codes []string
	Msgs  []string
}

type Switches struct {
	Rows    [][]Cell // 含表头
	Average string
	Total   string
}

// SCNInfo SCN 三元组。
type SCNInfo struct {
	Time, Value, Headroom string
}

// Report 是 sandata 报告的结构化结果。
type Report struct {
	Sections  map[string][][][]Cell // anchor -> [表][行][列]
	SCN       SCNInfo
	Switches  Switches
	DBName    string
	DBVersion string
	Instances []string
}

var redColors = map[string]bool{"red": true, "#990000": true, "990000": true, "darkred": true}

func isRed(s *goquery.Selection) bool {
	found := false
	s.Find("font").Each(func(_ int, f *goquery.Selection) {
		c := strings.ToLower(strings.TrimSpace(f.AttrOr("color", "")))
		if redColors[c] {
			found = true
		}
	})
	return found
}

var cellTagRe = regexp.MustCompile(`<[^>]+>`)
var numSlashRe = regexp.MustCompile(`(\d) / (\d)`)

func cellOf(s *goquery.Selection) Cell {
	t := strings.TrimSpace(cellTagRe.ReplaceAllString(s.Text(), ""))
	// "131072 / 65536" 紧凑化，防窄列折行撑高行
	t = numSlashRe.ReplaceAllString(t, "$1/$2")
	return Cell{Text: t, Red: isRed(s)}
}

func rowsOf(tbl *goquery.Selection) [][]Cell {
	var rows [][]Cell
	tbl.Find("tr").Each(func(_ int, tr *goquery.Selection) {
		var cells []Cell
		tr.Find("td,th").Each(func(_ int, tc *goquery.Selection) {
			cells = append(cells, cellOf(tc))
		})
		if len(cells) > 0 {
			rows = append(rows, cells)
		}
	})
	return postProcess(rows)
}

// postProcess 处理 sandata 表格的两个通病：
//  1. 续行：首格为空表示"与上一行相同"（如 Owner 列），继承上方最近非空值；
//  2. 分隔行：纯符号行（****、----），过滤掉。
func postProcess(rows [][]Cell) [][]Cell {
	var out [][]Cell
	lastFirst := ""
	for _, r := range rows {
		if len(r) == 0 {
			continue
		}
		// 分隔行：首格非空但全是符号
		if r[0].Text != "" && !hasAlnum(r[0].Text) {
			continue
		}
		// 全符号分隔行（如 ---- 行，首格可能为空但中间列是纯符号）
		allSym := true
		anyContent := false
		for _, c := range r {
			if c.Text != "" {
				anyContent = true
				if hasAlnum(c.Text) || hasDigit(c.Text) {
					allSym = false
					break
				}
			}
		}
		if anyContent && allSym {
			continue
		}
		if r[0].Text == "" {
			// 行内还有其他内容 -> 续行，继承 owner
			hasContent := false
			for _, c := range r[1:] {
				if c.Text != "" {
					hasContent = true
					break
				}
			}
			if hasContent && lastFirst != "" {
				r[0].Text = lastFirst
			}
		} else {
			lastFirst = r[0].Text
		}
		out = append(out, r)
	}
	return out
}

func hasAlnum(s string) bool {
	for _, c := range s {
		if (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9') || c > 127 {
			return true
		}
	}
	return false
}

func hasDigit(s string) bool {
	for _, c := range s {
		if c >= '0' && c <= '9' {
			return true
		}
	}
	return false
}

// Parse 解析 sandata HTML 文件。
func Parse(path string) (*Report, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	doc, err := goquery.NewDocumentFromReader(f)
	if err != nil {
		return nil, err
	}
	rep := &Report{Sections: map[string][][][]Cell{}}

	// 文档顺序单遍扫描：锚点开段、表归当前段、下一锚点收段。
	// （HTML5 解析会重排老式标签的层级，不能依赖 DOM 兄弟关系。）
	cur := ""
	doc.Find("*").Each(func(_ int, el *goquery.Selection) {
		tag := goquery.NodeName(el)
		switch tag {
		case "a":
			name, _ := el.Attr("name")
			if anchorOrder[name] {
				cur = name
				if _, ok := rep.Sections[cur]; !ok {
					rep.Sections[cur] = nil
				}
			}
		case "table":
			if cur == "" {
				return
			}
			// 排除嵌套表（表中表在外层已整表收集）
			if el.ParentsFiltered("table").Length() > 0 {
				return
			}
			rep.Sections[cur] = append(rep.Sections[cur], rowsOf(el))
		}
	})
	// 目录区：目录区的表（若有）混在最前段，同名段只保留最后一次非空出现不可行，
	// sandata 目录区无数据表，直接保留现状。

	parseSCN(rep)
	parseSwitches(rep)
	parseDBInfo(rep)
	return rep, nil
}

var scnTimeRe = regexp.MustCompile(`^\d{4}-\d{2}-\d{2} \d{2}:\d{2}:\d{2}$`)

func parseSCN(rep *Report) {
	for _, rows := range rep.Sections["scn_report"] {
		for _, r := range rows {
			if len(r) == 3 && scnTimeRe.MatchString(r[0].Text) {
				rep.SCN.Time, rep.SCN.Value, rep.SCN.Headroom = r[0].Text, expandSci(r[1].Text), r[2].Text
				return
			}
		}
	}
}

var sciRe = regexp.MustCompile(`^(-?\d+(?:\.\d+)?)[Ee]\+?(-?\d+)$`)

// expandSci 科学计数法展开为十进制整串（sandata 源 SCN Value 形如 "2.0886E+13"→"20886000000000"）；
// 非科学计数原样返回。
func expandSci(s string) string {
	m := sciRe.FindStringSubmatch(strings.TrimSpace(s))
	if m == nil {
		return s
	}
	num, exp := m[1], 0
	fmt.Sscanf(m[2], "%d", &exp)
	intPart, fracPart := num, ""
	if i := strings.IndexByte(num, '.'); i >= 0 {
		intPart, fracPart = num[:i], num[i+1:]
	}
	digits := intPart + fracPart
	if exp >= len(fracPart) {
		digits += strings.Repeat("0", exp-len(fracPart))
	} else if exp >= 0 {
		digits = digits[:len(intPart)+exp] + "." + digits[len(intPart)+exp:]
	} else {
		digits = "0." + strings.Repeat("0", -exp-len(intPart)) + digits
	}
	for len(digits) > 1 && digits[0] == '0' && digits[1] != '.' {
		digits = digits[1:]
	}
	return digits
}

func parseSwitches(rep *Report) {
	for _, rows := range rep.Sections["redo_logs"] {
		if len(rows) == 0 {
			continue
		}
		head := cellTexts(rows[0])
		if strings.Contains(strings.Join(head, " "), "Day/Time") {
			rep.Switches.Rows = rows // 保留表头（Day/Time|00-23|Total）
			for _, r := range rows[1:] {
				t := cellTexts(r)
				if strings.HasPrefix(t[0], "Average") && len(t) > 0 {
					rep.Switches.Average = t[len(t)-1]
				} else if strings.HasPrefix(t[0], "Total") {
					rep.Switches.Total = t[len(t)-1]
				}
			}
			return
		}
	}
}

var releaseRe = regexp.MustCompile(`Release\s+([\d.]+)`)
var dbNameRe = regexp.MustCompile(`^[A-Z][A-Z0-9_]{2,}$`)

func parseDBInfo(rep *Report) {
	for _, rows := range rep.Sections["version"] {
		for _, r := range rows {
			for _, c := range r {
				if m := releaseRe.FindStringSubmatch(c.Text); m != nil {
					rep.DBVersion = m[1]
				}
			}
		}
	}
	for _, rows := range rep.Sections["redo_logs"] {
		for _, r := range rows {
			if len(r) > 0 && !strings.HasPrefix(r[0].Text, "Instance") {
				dup := false
				for _, x := range rep.Instances {
					if x == r[0].Text {
						dup = true
					}
				}
				if !dup && r[0].Text != "" {
					rep.Instances = append(rep.Instances, r[0].Text)
				}
			}
		}
		break // 只看第一张表
	}
	for _, rows := range rep.Sections["database_instance_overview"] {
		for _, r := range rows {
			for _, c := range r {
				if dbNameRe.MatchString(c.Text) {
					rep.DBName = c.Text
					return
				}
			}
		}
	}
}

// Texts 返回某段某表的纯文本行。
func (r *Report) Texts(anchor string, idx int) [][]string {
	var out [][]string
	tbls := r.Sections[anchor]
	if idx < 0 || idx >= len(tbls) {
		return nil
	}
	for _, row := range tbls[idx] {
		var line []string
		for _, c := range row {
			line = append(line, c.Text)
		}
		out = append(out, line)
	}
	return out
}

// Rows 返回带红字标记的行。
func (r *Report) Rows(anchor string, idx int) [][]Cell {
	tbls := r.Sections[anchor]
	if idx < 0 || idx >= len(tbls) {
		return nil
	}
	return tbls[idx]
}

func cellTexts(row []Cell) []string {
	var out []string
	for _, c := range row {
		out = append(out, c.Text)
	}
	return out
}
