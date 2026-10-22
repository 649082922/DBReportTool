// Package osreport 解析 os_report_<host>.html（h2 分段表格）。
package osreport

import (
	"os"
	"strconv"
	"strings"

	"github.com/PuerkitoBio/goquery"

	"dbreporttool/internal/sandata"
)

type Sections map[string][][][]sandata.Cell // h2 标题 -> [表][行][列]

func Parse(path string) (Sections, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	doc, err := goquery.NewDocumentFromReader(f)
	if err != nil {
		return nil, err
	}
	out := Sections{}
	cur := ""
	doc.Find("*").Each(func(_ int, el *goquery.Selection) {
		switch goquery.NodeName(el) {
		case "h2":
			cur = strings.TrimSpace(el.Text())
			cur = strings.TrimRight(cur, " :")
		case "table":
			if cur == "" || el.ParentsFiltered("table").Length() > 0 {
				return
			}
			out[cur] = append(out[cur], tableRows(el))
		}
	})
	return out, nil
}

func tableRows(tbl *goquery.Selection) [][]sandata.Cell {
	var rows [][]sandata.Cell
	tbl.Find("tr").Each(func(_ int, tr *goquery.Selection) {
		var cells []sandata.Cell
		tr.Find("td,th").Each(func(_ int, tc *goquery.Selection) {
			red := false
			tc.Find("font").Each(func(_ int, fo *goquery.Selection) {
				if c := strings.ToLower(strings.TrimSpace(fo.AttrOr("color", ""))); c == "red" || c == "#990000" {
					red = true
				}
			})
			cells = append(cells, sandata.Cell{Text: strings.TrimSpace(tc.Text()), Red: red})
		})
		if len(cells) > 0 {
			rows = append(rows, cells)
		}
	})
	return rows
}

// Find 按 h2 关键词取表。
func (s Sections) Find(kw string) [][][]sandata.Cell {
	for title, tables := range s {
		if strings.Contains(title, kw) {
			return tables
		}
	}
	return nil
}

// DFBad 返回使用率超阈值的挂载点。
func (s Sections) DFBad(threshold int) []map[string]string {
	var bad []map[string]string
	for _, rows := range s.Find("File System Usage") {
		for _, r := range rows {
			if len(r) < 2 {
				continue
			}
			use, found := -1, false
			for _, c := range r {
				t := strings.TrimSpace(c.Text)
				if len(t) > 1 && strings.HasSuffix(t, "%") {
					if v, err := strconv.Atoi(strings.TrimSuffix(t, "%")); err == nil {
						use, found = v, true
						break
					}
				}
			}
			if found && use >= threshold {
				bad = append(bad, map[string]string{
					"filesystem": r[0].Text,
					"mount":      r[len(r)-1].Text,
					"use":        strconv.Itoa(use),
				})
			}
		}
	}
	return bad
}
