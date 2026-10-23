// Package alertlog 解析 alert_<inst>.log.html：切换矩阵 + ORA 统计。
package alertlog

import (
	"os"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/PuerkitoBio/goquery"
)

var (
	classicDateRe = regexp.MustCompile(`^\w{3} \w{3} \d{2} \d{2}:\d{2}:\d{2} \d{4}`)
	isoDateRe     = regexp.MustCompile(`^(20\d{2}-\d{2}-\d{2}T\d{2}:\d{2}:\d{2})`)
	switchRe      = regexp.MustCompile(`Thread \d+ advanced to log sequence`)
	oraRe         = regexp.MustCompile(`ORA-(\d{4,5})`)
	traceRe       = regexp.MustCompile(`(?i)^Errors in file\s+(.+?\.trc):?$`)
)

// normCode 归一化错误码为 5 位（alert log 中常不补零：ORA-1653 -> ORA-01653）。
func normCode(m string) string {
	digits := m[4:]
	for len(digits) < 5 {
		digits = "0" + digits
	}
	return "ORA-" + digits
}

type Day struct {
	Day   string // MM/DD
	Hours [24]int
	Total int
}

type SwitchResult struct {
	Days    []Day
	Average float64
	Total   int
}

type ORAStats struct {
	Count  int
	Codes  map[string]int
	First  string
	Last   string
	Events []ORAEvent
}

type ORAEvent struct {
	Time    string
	Code    string
	Message string
	Trace   string
	Source  string
}

func lines(path string) ([]string, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	doc, err := goquery.NewDocumentFromReader(f)
	if err != nil {
		return nil, err
	}
	return strings.Split(doc.Text(), "\n"), nil
}

func SwitchMatrix(path string) (*SwitchResult, error) {
	ls, err := lines(path)
	if err != nil {
		return nil, err
	}
	m := map[time.Time]*[24]int{}
	cur := ""
	for _, ln := range ls {
		ln = strings.TrimSpace(ln)
		if classicDateRe.MatchString(ln) {
			cur = ln
			continue
		}
		if cur == "" || !switchRe.MatchString(ln) {
			continue
		}
		dt, err := time.Parse("Mon Jan 02 15:04:05 2006", cur)
		if err != nil {
			continue
		}
		key := time.Date(dt.Year(), dt.Month(), dt.Day(), 0, 0, 0, 0, time.UTC)
		if m[key] == nil {
			m[key] = &[24]int{}
		}
		m[key][dt.Hour()]++
	}
	var keys []time.Time
	for k := range m {
		keys = append(keys, k)
	}
	sort.Slice(keys, func(i, j int) bool { return keys[i].Before(keys[j]) })
	res := &SwitchResult{}
	for _, k := range keys {
		d := Day{Day: k.Format("01/02")}
		for i, v := range m[k] {
			d.Hours[i] = v
			d.Total += v
		}
		res.Total += d.Total
		res.Days = append(res.Days, d)
	}
	if len(res.Days) > 0 {
		res.Average = float64(res.Total) / float64(len(res.Days))
	}
	return res, nil
}

func ORAStat(path string) (*ORAStats, error) {
	ls, err := lines(path)
	if err != nil {
		return nil, err
	}
	st := &ORAStats{Codes: map[string]int{}}
	cur := ""
	trace := ""
	for _, ln := range ls {
		ln = strings.TrimSpace(ln)
		if ts, ok := logTimestamp(ln); ok {
			cur = ts
			trace = ""
		}
		if m := traceRe.FindStringSubmatch(ln); m != nil {
			trace = strings.TrimSpace(m[1])
		}
		for _, loc := range oraRe.FindAllStringIndex(ln, -1) {
			rawCode := ln[loc[0]:loc[1]]
			code := normCode(rawCode)
			st.Codes[code]++
			st.Count++
			if st.First == "" && cur != "" {
				st.First = cur
			}
			if cur != "" {
				st.Last = cur
			}
			msg := strings.TrimSpace(ln)
			if strings.HasPrefix(msg, rawCode) {
				msg = strings.TrimSpace(strings.TrimPrefix(msg[len(rawCode):], ":"))
			}
			st.Events = append(st.Events, ORAEvent{
				Time: cur, Code: code, Message: msg, Trace: trace,
			})
		}
	}
	return st, nil
}

func logTimestamp(line string) (string, bool) {
	if m := isoDateRe.FindStringSubmatch(line); m != nil {
		return strings.Replace(m[1], "T", " ", 1), true
	}
	if classicDateRe.MatchString(line) {
		t, err := time.Parse("Mon Jan 02 15:04:05 2006", line[:24])
		if err == nil {
			return t.Format("2006-01-02 15:04:05"), true
		}
		return line[:24], true
	}
	return "", false
}
