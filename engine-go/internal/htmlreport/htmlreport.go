// Package htmlreport parses standalone database inspection HTML reports.
package htmlreport

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"unicode/utf8"

	"github.com/PuerkitoBio/goquery"

	"dbreporttool/internal/sandata"
)

type Section struct {
	Anchor string
	Title  string
	Tables [][][]sandata.Cell
}

type Report struct {
	Path         string
	DBType       string
	DatabaseName string
	Address      string
	Title        string
	Version      string
	ReportDate   string
	Sections     []Section
}

var (
	fileNameRe = regexp.MustCompile(`(?i)^(DM8|KingbaseES|MySQL|PostgreSQL)_([^_]+)_巡检报告\.html$`)
	dateRe     = regexp.MustCompile(`巡检(?:日期|时间)\s*[:：]\s*(20\d{2})[-/年](\d{1,2})[-/月](\d{1,2})`)
	spaceRe    = regexp.MustCompile(`\s+`)
)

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
	rep := &Report{Path: path}
	if m := fileNameRe.FindStringSubmatch(filepath.Base(path)); m != nil {
		rep.DBType = canonicalDBType(m[1])
		rep.Address = strings.TrimSpace(m[2])
		rep.DatabaseName = rep.DBType + "_" + rep.Address
	}
	rep.Title = cleanText(doc.Find("title").First().Text())
	if rep.Title == "" {
		rep.Title = cleanText(doc.Find("font").First().Text())
	}
	if m := dateRe.FindStringSubmatch(cleanText(doc.Text())); m != nil {
		rep.ReportDate = fmt.Sprintf("%s-%02s-%02s", m[1], leftPad2(m[2]), leftPad2(m[3]))
	}

	var current *Section
	doc.Find("body *").Each(func(_ int, el *goquery.Selection) {
		tag := strings.ToLower(goquery.NodeName(el))
		if tag == "a" {
			name := strings.TrimSpace(el.AttrOr("name", ""))
			if name == "" || excludedAnchor(name) {
				return
			}
			rep.Sections = append(rep.Sections, Section{Anchor: name})
			current = &rep.Sections[len(rep.Sections)-1]
			return
		}
		if current == nil {
			return
		}
		switch tag {
		case "font", "h1", "h2", "h3", "h4", "h5", "h6", "b", "strong":
			if current.Title != "" || el.ParentsFiltered("table").Length() > 0 {
				return
			}
			title := strings.TrimSpace(strings.TrimPrefix(cleanText(el.Text()), "●"))
			if title != "" && title != "回到目录" && title != "下一项" {
				current.Title = title
			}
		case "table":
			if el.ParentsFiltered("table").Length() > 0 {
				return
			}
			rows := tableRows(el)
			if len(rows) == 0 {
				return
			}
			if current.Title == "" {
				current.Title = current.Anchor
			}
			current.Tables = append(current.Tables, rows)
		}
	})

	filtered := rep.Sections[:0]
	for _, section := range rep.Sections {
		if section.Title == "" || len(section.Tables) == 0 {
			continue
		}
		filtered = append(filtered, section)
	}
	rep.Sections = filtered
	rep.Version = detectVersion(rep.Sections)
	if rep.DBType == "" {
		rep.DBType = detectDBType(rep.Title)
	}
	if rep.DatabaseName == "" {
		rep.DatabaseName = rep.DBType
	}
	if rep.DBType == "" || len(rep.Sections) == 0 {
		return nil, fmt.Errorf("无法识别巡检HTML格式：%s", filepath.Base(path))
	}
	return rep, nil
}

func (r *Report) Find(keywords ...string) []Section {
	var found []Section
	for _, section := range r.Sections {
		title := strings.ToLower(section.Title)
		anchor := strings.ToLower(section.Anchor)
		for _, keyword := range keywords {
			keyword = strings.ToLower(strings.TrimSpace(keyword))
			if keyword != "" && (strings.Contains(title, keyword) || strings.Contains(anchor, keyword)) {
				found = append(found, section)
				break
			}
		}
	}
	return found
}

func tableRows(table *goquery.Selection) [][]sandata.Cell {
	var rows [][]sandata.Cell
	table.Find("tr").Each(func(_ int, tr *goquery.Selection) {
		if closest := tr.Closest("table"); closest.Length() == 0 || closest.Get(0) != table.Get(0) {
			return
		}
		var cells []sandata.Cell
		tr.ChildrenFiltered("td,th").Each(func(_ int, cell *goquery.Selection) {
			red := false
			cell.Find("font").Each(func(_ int, font *goquery.Selection) {
				color := strings.ToLower(strings.TrimSpace(font.AttrOr("color", "")))
				if color == "red" || color == "#990000" || color == "#ff0000" {
					red = true
				}
			})
			style := strings.ToLower(cell.AttrOr("style", ""))
			if strings.Contains(style, "color:red") || strings.Contains(style, "color:#ff0000") {
				red = true
			}
			text := cleanText(cell.Text())
			if utf8.RuneCountInString(text) > 800 {
				text = string([]rune(text)[:800]) + "..."
			}
			cells = append(cells, sandata.Cell{Text: text, Red: red})
		})
		if len(cells) > 0 && !allEmpty(cells) {
			rows = append(rows, cells)
		}
	})
	return rows
}

func detectVersion(sections []Section) string {
	for _, section := range sections {
		for _, rows := range section.Tables {
			if len(rows) < 2 {
				continue
			}
			for col, cell := range rows[0] {
				header := strings.ToLower(cell.Text)
				if !strings.Contains(header, "version") && !strings.Contains(header, "版本") && header != "banner" {
					continue
				}
				for row := 1; row < len(rows); row++ {
					if col < len(rows[row]) {
						value := cleanText(rows[row][col].Text)
						if value != "" {
							return truncate(value, 160)
						}
					}
				}
			}
		}
	}
	return ""
}

func detectDBType(title string) string {
	lower := strings.ToLower(title)
	switch {
	case strings.Contains(lower, "mysql"):
		return "MySQL"
	case strings.Contains(lower, "kingbase"), strings.Contains(title, "人大金仓"):
		return "KingbaseES"
	case strings.Contains(lower, "postgres"), strings.Contains(lower, "pg数据库"):
		return "PostgreSQL"
	case strings.Contains(lower, "dm8"), strings.Contains(title, "达梦"):
		return "DM8"
	default:
		return ""
	}
}

func canonicalDBType(value string) string {
	switch strings.ToLower(value) {
	case "mysql":
		return "MySQL"
	case "kingbasees":
		return "KingbaseES"
	case "postgresql":
		return "PostgreSQL"
	case "dm8":
		return "DM8"
	default:
		return value
	}
}

func excludedAnchor(name string) bool {
	switch strings.ToLower(name) {
	case "top", "directory", "html_bottom_link":
		return true
	default:
		return false
	}
}

func cleanText(value string) string {
	value = strings.ReplaceAll(value, "\u00a0", " ")
	return strings.TrimSpace(spaceRe.ReplaceAllString(value, " "))
}

func allEmpty(cells []sandata.Cell) bool {
	for _, cell := range cells {
		if strings.TrimSpace(cell.Text) != "" {
			return false
		}
	}
	return true
}

func leftPad2(value string) string {
	if len(value) == 1 {
		return "0" + value
	}
	return value
}

func truncate(value string, max int) string {
	runes := []rune(value)
	if len(runes) <= max {
		return value
	}
	return string(runes[:max]) + "..."
}
