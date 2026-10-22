// Package awr 解析 awrrpt_*.html 头部：快照信息 + Load Profile + Top Foreground Events。
// 定位策略：按表格自身内容特征匹配（AWR 各版本结构稳定的是列头文字）。
package awr

import (
	"os"
	"strings"

	"github.com/PuerkitoBio/goquery"

	"dbreporttool/internal/sandata"
)

// Head 是 AWR 报告头部摘要。
type Head struct {
	InstanceID   string
	InstanceName string
	PickTime     string
	Info         [][]sandata.Cell // 头部信息原表（DB Name/Host/Snap Ids）
	LoadProfile  [][]sandata.Cell
	Efficiency   [][]sandata.Cell // Instance Efficiency Percentages
	TopEvents    [][]sandata.Cell
}

// ParseHead 解析 AWR HTML 头部关键段。
func ParseHead(path string) *Head {
	f, err := os.Open(path)
	if err != nil {
		return nil
	}
	defer f.Close()
	doc, err := goquery.NewDocumentFromReader(f)
	if err != nil {
		return nil
	}
	h := &Head{}
	doc.Find("table").Each(func(_ int, t *goquery.Selection) {
		txt := t.Text()
		firstCell := ""
		if fc := t.Find("tr").First().Find("td,th").First(); fc.Length() > 0 {
			firstCell = strings.TrimSpace(fc.Text())
		}
		switch {
		case strings.Contains(txt, "DB Name") && strings.Contains(txt, "DB Id") &&
			!strings.Contains(txt, "Snap Time"):
			// DB 头部表 + Host 表都含 DB Name/DB Id 样式，全部累积
			h.Info = append(h.Info, trimHeadTable(t, 8)...)
		case strings.Contains(txt, "Host Name") && strings.Contains(txt, "Platform"):
			h.Info = append(h.Info, trimHeadTable(t, 4)...)
		case strings.Contains(txt, "Snap Id") && strings.Contains(txt, "Snap Time") && strings.Contains(txt, "Sessions"):
			h.Info = append(h.Info, trimHeadTable(t, 8)...)
			h.Info = append(h.Info, [][]sandata.Cell{{{Text: ""}, {Text: ""}}}...)
		case h.LoadProfile == nil && strings.Contains(txt, "DB Time(s)") &&
			(strings.Contains(txt, "Per Second") || strings.Contains(txt, "Per Transaction")):
			h.LoadProfile = trimHeadTable(t, 26)
		case h.Efficiency == nil && strings.Contains(txt, "Buffer Nowait %:"):
			h.Efficiency = trimHeadTable(t, 8)
		case h.TopEvents == nil && firstCell == "Event" && strings.Contains(txt, "Total Wait Time"):
			h.TopEvents = trimHeadTable(t, 11)
		}
	})
	return h
}

// trimHeadTable 取表格前 maxRows 行（含表头）。
func trimHeadTable(t *goquery.Selection, maxRows int) [][]sandata.Cell {
	var rows [][]sandata.Cell
	t.Find("tr").Each(func(_ int, tr *goquery.Selection) {
		if len(rows) >= maxRows {
			return
		}
		var cells []sandata.Cell
		tr.Find("td,th").Each(func(_ int, td *goquery.Selection) {
			cells = append(cells, sandata.Cell{Text: strings.TrimSpace(td.Text())})
		})
		if len(cells) > 0 {
			rows = append(rows, cells)
		}
	})
	return rows
}
