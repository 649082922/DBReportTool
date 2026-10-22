// Package indexhtml 解析 dataCollector 的 index.html：Alert Errors + AWR 选片。
package indexhtml

import (
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"github.com/PuerkitoBio/goquery"

	"dbreporttool/internal/sandata"
)

type AlertGroup struct {
	Time  string
	Codes []string
	Msgs  []string
}

type AlertInfo struct {
	Groups      []AlertGroup
	Codes       map[string]int
	Latest      string
	TotalGroups int
}

var grpTimeRe = regexp.MustCompile(`^\d{4}-\d{2}-\d{2} \d{2}:\d{2}:\d{2}`)

func ParseAlert(indexDir string) *AlertInfo {
	info := &AlertInfo{Codes: map[string]int{}}
	doc, err := openDoc(filepath.Join(indexDir, "index.html"))
	if err != nil {
		return info
	}
	var h3Found bool
	doc.Find("h3").Each(func(_ int, h *goquery.Selection) {
		if !h3Found && strings.Contains(h.Text(), "Alert Errors") {
			h3Found = true
		}
	})
	if !h3Found {
		return info
	}
	// 文档顺序上 h3 之后第一个含 Error Code/ORA- 的表
	h3Pos := nodeIndex(doc, "h3", "Alert Errors")
	doc.Find("table").Each(func(_ int, t *goquery.Selection) {
		if info.TotalGroups > 0 {
			return
		}
		if nodeIndexOf(doc, t) <= h3Pos {
			return
		}
		txt := t.Text()
		if !strings.Contains(txt, "Error Code") && !strings.Contains(txt, "ORA-") {
			return
		}
		rows := tableRows(t)
		var cur *AlertGroup
		for _, r := range rows[1:] {
			if len(r) == 0 || r[0].Text == "" {
				continue
			}
			if grpTimeRe.MatchString(r[0].Text) {
				g := AlertGroup{Time: r[0].Text}
				info.Groups = append(info.Groups, g)
				cur = &info.Groups[len(info.Groups)-1]
				info.TotalGroups++
			}
			if cur == nil {
				continue
			}
			// 每行：[时间(仅组首), 错误码, 错误消息, trace]
			code, msg := "", ""
			for _, c := range r[1:] {
				t := strings.TrimSpace(c.Text)
				if t == "" {
					continue
				}
				if code == "" {
					if ok, _ := regexp.MatchString(`^ORA-\d+`, t); ok {
						code = t
						continue
					}
				}
				if msg == "" && !strings.HasSuffix(t, ".trc") && !strings.Contains(t, ".trc") {
					msg = t
				}
			}
			if code != "" {
				cur.Codes = append(cur.Codes, code)
				cur.Msgs = append(cur.Msgs, msg)
			}
		}
		for _, g := range info.Groups {
			for _, c := range g.Codes {
				info.Codes[c]++
			}
		}
		if len(info.Groups) > 0 {
			info.Latest = info.Groups[len(info.Groups)-1].Time
		}
		if len(info.Groups) > 8 {
			info.Groups = info.Groups[len(info.Groups)-8:]
		}
	})
	return info
}

// AWRPick 返回每实例 Day 第一行的快照时间与匹配的 awrrpt 文件。
type Pick struct {
	Inst string
	Name string
	Time string
	File string
}

func AWRPick(indexDir string) []Pick {
	doc, err := openDoc(filepath.Join(indexDir, "index.html"))
	if err != nil {
		return nil
	}
	var picks []Pick
	seen := map[string]bool{}
	doc.Find("table").Each(func(_ int, t *goquery.Selection) {
		if len(picks) > 0 {
			return
		}
		txt := t.Text()
		if !strings.Contains(txt, "DB Time") || !strings.Contains(txt, "Day") {
			return
		}
		timeRe := regexp.MustCompile(`^20\d{2}-\d{2}-\d{2} \d{2}:\d{2}`)
		blockRe := regexp.MustCompile(`^(\d)(\w+)$`) // rowspan 合并格："1jasbkdb1"
		for _, r := range tableRows(t) {
			if len(r) < 3 {
				continue
			}
			m := blockRe.FindStringSubmatch(r[0].Text)
			if m == nil || !timeRe.MatchString(r[2].Text) {
				continue // rank 行（首格为纯数字）或表头
			}
			inst, name, day1 := m[1], m[2], r[2].Text
			if seen[inst] {
				continue
			}
			seen[inst] = true
			picks = append(picks, Pick{Inst: inst, Name: name, Time: normTime(day1)})
		}
	})
	sort.Slice(picks, func(i, j int) bool { return picks[i].Inst < picks[j].Inst })
	for i := range picks {
		picks[i].File = matchAWR(filepath.Join(indexDir, "AWR_Reports"), picks[i].Inst, picks[i].Time)
	}
	return picks
}

func matchAWR(dir, inst, timeStr string) string {
	entries, _ := os.ReadDir(dir)
	hhmm := ""
	if parts := strings.Split(timeStr, " "); len(parts) == 2 {
		hhmm = strings.ReplaceAll(parts[1], ":", "")
	}
	var cands []string
	for _, e := range entries {
		if matched, _ := regexp.MatchString(`^awrrpt_`+inst+`_dD1.*\.html$`, e.Name()); matched {
			cands = append(cands, e.Name())
		}
	}
	if len(cands) == 0 {
		return ""
	}
	sort.Strings(cands)
	for _, f := range cands {
		m := regexp.MustCompile(`_(\d{12})_(\d{12})\.html$`).FindStringSubmatch(f)
		if m != nil && (hhmm == "" || strings.HasPrefix(m[2], hhmm[:4])) {
			return filepath.Join(dir, f)
		}
	}
	return filepath.Join(dir, cands[0])
}

func normTime(t string) string {
	t = strings.TrimSpace(t)
	m := regexp.MustCompile(`(\d{4}-\d{2}-\d{2}) (\d{2}:\d{2})`).FindStringSubmatch(t)
	if m != nil {
		return m[1] + " " + m[2]
	}
	return t
}

// ---- helpers ----

func openDoc(path string) (*goquery.Document, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	return goquery.NewDocumentFromReader(f)
}

func tableRows(tbl *goquery.Selection) [][]sandata.Cell {
	var rows [][]sandata.Cell
	tbl.Find("tr").Each(func(_ int, tr *goquery.Selection) {
		var cells []sandata.Cell
		tr.Find("td,th").Each(func(_ int, tc *goquery.Selection) {
			cells = append(cells, sandata.Cell{Text: strings.TrimSpace(tc.Text())})
		})
		if len(cells) > 0 {
			rows = append(rows, cells)
		}
	})
	return rows
}

func isDigits(s string) bool {
	if s == "" {
		return false
	}
	for _, c := range s {
		if c < '0' || c > '9' {
			return false
		}
	}
	return true
}

// nodeIndex/nodeIndexOf 用文档顺序索引（简化实现：遍历全部元素计数）。
var allNodes []*goquery.Selection

func buildIndex(doc *goquery.Document) {
	allNodes = nil
	doc.Find("*").Each(func(_ int, el *goquery.Selection) {
		allNodes = append(allNodes, el)
	})
}

func nodeIndex(doc *goquery.Document, tag, contains string) int {
	buildIndex(doc)
	for i, el := range allNodes {
		if goquery.NodeName(el) == tag && strings.Contains(el.Text(), contains) {
			return i
		}
	}
	return -1
}

func nodeIndexOf(doc *goquery.Document, target *goquery.Selection) int {
	buildIndex(doc)
	for i, el := range allNodes {
		if el.Nodes[0] == target.Nodes[0] {
			return i
		}
	}
	return -1
}
