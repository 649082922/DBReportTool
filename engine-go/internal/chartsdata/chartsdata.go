// Package chartsdata 解析 Charts/*.txt 趋势数据。
package chartsdata

import (
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
)

type Point struct {
	Time  string
	Value float64
}

var trendRe = regexp.MustCompile(`^(\d{4}-\d{2}-\d{2} \d{2}:\d{2})\s+(\S+)$`)

// TopWaitsFromHTML 解析 awr_top_waits.html 顶柱数据（与手工版截图完全同源同口径）。
// 顶柱特征：{x: Date.UTC(Y,M,D), y: 秒, color, name, drilldown: {data: date_...}}（仅年月日三参数）。
func TopWaitsFromHTML(chartsDir string) []DayWaits {
	data, err := os.ReadFile(filepath.Join(chartsDir, "awr_top_waits.html"))
	if err != nil {
		return nil
	}
	raw := string(data)
	byDay := map[string]map[string]float64{}
	var order []string
	re := regexp.MustCompile(`x:\s*Date\.UTC\((\d{4}),\s*(\d+),\s*(\d+)\)\s*,\s*y:\s*([\d.]+)[^}]*drilldown`)
	for _, m := range re.FindAllStringSubmatch(raw, -1) {
		month, day := m[2], m[3]
		// Date.UTC 月份 0 基（脚本生成时已 -1），显示需 +1
		if mv, err := strconv.Atoi(month); err == nil {
			month = strconv.Itoa(mv + 1)
		}
		if len(month) < 2 {
			month = "0" + month
		}
		if len(day) < 2 {
			day = "0" + day
		}
		key := month + "-" + day
		v, _ := strconv.ParseFloat(m[4], 64)
		if _, ok := byDay[key]; !ok {
			byDay[key] = map[string]float64{}
			order = append(order, key)
		}
		byDay[key]["total"] += v
	}
	var days []DayWaits
	for _, d := range order {
		days = append(days, DayWaits{Day: d, Events: byDay[d]})
	}
	return days
}

// DayWaits 一天的等待事件聚合（秒）。
type DayWaits struct {
	Day    string
	Events map[string]float64 // event -> 累计秒数
}

// TopWaits 解析 awr_top_waits.txt（| 分隔：snap|inst|rank|event|waits|secs|..|pct|class），
// 用 awr_profile.txt 把 snap 映射到日期，按天聚合各事件秒数。
func TopWaits(chartsDir string) []DayWaits {
	// snap -> 日期
	profile := map[string]string{}
	if data, err := os.ReadFile(filepath.Join(chartsDir, "awr_profile.txt")); err == nil {
		for _, ln := range strings.Split(string(data), "\n") {
			parts := strings.Split(strings.TrimSpace(ln), "|")
			if len(parts) > 9 && parts[0] != "" {
				// parts: dbid|?|dbname|inst|name|ver|rac|host|start|end
				day := ""
				if len(parts) > 9 && len(parts[9]) >= 10 {
					day = parts[9][:10]
				} else if len(parts) > 8 && len(parts[8]) >= 10 {
					day = parts[8][:10]
				}
				if day != "" {
					profile[parts[0]] = day[5:] // MM-DD
				}
			}
		}
	}
	data, err := os.ReadFile(filepath.Join(chartsDir, "awr_top_waits.txt"))
	if err != nil {
		return nil
	}
	var days []DayWaits
	byDay := map[string]map[string]float64{}
	var dayOrder []string
	for _, ln := range strings.Split(string(data), "\n") {
		parts := strings.Split(strings.TrimSpace(ln), "|")
		if len(parts) < 7 {
			continue
		}
		snap, event, secsStr := parts[0], parts[3], parts[5]
		day, ok := profile[snap]
		if !ok || event == "" {
			continue
		}
		secs, err := strconv.ParseFloat(strings.TrimSpace(secsStr), 64)
		if err != nil {
			continue
		}
		if _, ok := byDay[day]; !ok {
			byDay[day] = map[string]float64{}
			dayOrder = append(dayOrder, day)
		}
		byDay[day][event] += secs
	}
	for _, d := range dayOrder {
		days = append(days, DayWaits{Day: d, Events: byDay[d]})
	}
	return days
}

// Trend 返回 {inst: [points]}，metric ∈ dbtime/logical/physical。
func Trend(chartsDir, metric string) map[string][]Point {
	series := map[string][]Point{}
	re := regexp.MustCompile(`^` + metric + `_(\d+)\.txt$`)
	entries, _ := os.ReadDir(chartsDir)
	for _, e := range entries {
		m := re.FindStringSubmatch(e.Name())
		if m == nil {
			continue
		}
		inst := m[1]
		data, err := os.ReadFile(filepath.Join(chartsDir, e.Name()))
		if err != nil {
			continue
		}
		var pts []Point
		for _, ln := range strings.Split(string(data), "\n") {
			mm := trendRe.FindStringSubmatch(strings.TrimSpace(ln))
			if mm == nil {
				continue
			}
			v, err := strconv.ParseFloat(strings.ReplaceAll(mm[2], ",", ""), 64)
			if err != nil {
				continue
			}
			pts = append(pts, Point{Time: mm[1], Value: v})
		}
		if len(pts) > 0 {
			series[inst] = pts
		}
	}
	return series
}
