// 表格1-1（健康检查总结：序号/检查类目/结论/说明）按检出问题联动回写。
// 类目 -> 结论"异常"/说明问题摘要；无问题的类目保持"正常/无"。
package docx

import (
	"bytes"
	"fmt"
	"regexp"
	"strings"
)

var trRowRe = regexp.MustCompile(`(?s)<w:tr[ >].*?</w:tr>`)

// UpdateCategorySummary 回写 1-1 总结表。
// categoryIssues: 类目名 -> 该类目下的问题描述列表（空列表=正常）。
// notAutoJudged: 无自动判定规则的类目——结论印"未自动判定"而非"正常"（防假阳性背书）。
// 表定位特征：表头含"检查类目"。
func (d *Document) UpdateCategorySummary(categoryIssues map[string][]string, notAutoJudged map[string]bool) int {
	x := d.XML()
	var out []byte
	n := 0
	for i := 0; i < len(x); i++ {
		if bytes.HasPrefix(x[i:], []byte("<w:tbl>")) {
			end := matchTblEnd(x, i)
			if end < 0 {
				continue
			}
			if bytes.Contains(x[i:end], []byte("检查类目")) {
				newTbl := rewriteCatRows(x[i:end], categoryIssues, notAutoJudged)
				out = append(out, x[:i]...)
				out = append(out, newTbl...)
				out = append(out, x[end:]...)
				n++
				break
			}
			i = end - 1
		}
	}
	if n > 0 {
		d.SetXML(out)
	}
	return n
}

// rewriteCatRows 把表格中每个数据行的"结论/说明"格按类目重写。
func rewriteCatRows(tbl []byte, categoryIssues map[string][]string, notAutoJudged map[string]bool) []byte {
	rows := trRowRe.FindAllIndex(tbl, -1)
	if len(rows) < 2 {
		return tbl
	}
	var out []byte
	last := 0
	for ri, loc := range rows {
		if ri == 0 { // 表头
			continue
		}
		row := tbl[loc[0]:loc[1]]
		// 取该行第2格（类目名）
		cat := cellTextAt(row, 1)
		issues, hit := categoryIssues[cat]
		if !hit {
			out = append(out, tbl[last:loc[1]]...)
			last = loc[1]
			continue
		}
		// 重写第3格（结论）和第4格（说明）
		newRow := row
		if len(issues) > 0 {
			newRow = setNthCellText(newRow, 2, "异常")
			newRow = setNthCellText(newRow, 3, firstN(strings.Join(issues, "；"), 60))
		} else if notAutoJudged[cat] {
			// 无自动判定规则的类目：不印"正常"（未检查不能背书），说明保持模板"无"
			newRow = setNthCellText(newRow, 2, "未自动判定")
			newRow = setNthCellText(newRow, 3, "无")
		} else {
			newRow = setNthCellText(newRow, 2, "正常")
			newRow = setNthCellText(newRow, 3, "无")
		}
		out = append(out, tbl[last:loc[0]]...)
		out = append(out, newRow...)
		last = loc[1]
	}
	out = append(out, tbl[last:]...)
	return out
}

// cellTextAt 取行内第 n 格（0 基）纯文本。
func cellTextAt(row []byte, n int) string {
	cells := tcRe.FindAllIndex(row, -1)
	if n >= len(cells) {
		return ""
	}
	cell := row[cells[n][0]:cells[n][1]]
	var sb bytes.Buffer
	for _, m := range wtRe.FindAllSubmatch(cell, -1) {
		sb.Write(m[1])
	}
	return strings.TrimSpace(sb.String())
}

// setNthCellText 重写行内第 n 格文本。
func setNthCellText(row []byte, n int, text string) []byte {
	cells := tcRe.FindAllIndex(row, -1)
	if n >= len(cells) {
		return row
	}
	cell := row[cells[n][0]:cells[n][1]]
	newCell := setCellText(cell, text)
	out := append([]byte{}, row[:cells[n][0]]...)
	out = append(out, newCell...)
	out = append(out, row[cells[n][1]:]...)
	return out
}

// matchTblEnd 深度配对找 </w:tbl>。
func matchTblEnd(x []byte, start int) int {
	depth := 0
	j := start
	for j < len(x) {
		if bytes.HasPrefix(x[j:], []byte("<w:tbl>")) {
			depth++
			j += 7
		} else if bytes.HasPrefix(x[j:], []byte("</w:tbl>")) {
			depth--
			j += 8
			if depth == 0 {
				return j
			}
		} else {
			j++
		}
	}
	return -1
}

func firstN(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n])
}

var _ = fmt.Sprintf
