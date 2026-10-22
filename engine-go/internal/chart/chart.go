// Package chart 用 go-chart 绘制趋势图（等价 Python matplotlib 版观感）。
package chart

import (
	"bytes"
	"fmt"
	"strconv"
	"time"

	"github.com/wcharczuk/go-chart/v2"
	"github.com/wcharczuk/go-chart/v2/drawing"

	"dbreporttool/internal/chartsdata"
)

var instColors = []drawing.Color{
	{R: 0x00, G: 0xA9, B: 0x50, A: 0xFF}, // 绿 inst1
	{R: 0x4D, G: 0xC9, B: 0xF6, A: 0xFF}, // 蓝 inst2
	{R: 0xF6, G: 0x70, B: 0x19, A: 0xFF}, // 橙
}

var titles = map[string]string{
	"dbtime":   "DB Time Trendline (Unit: DB Time/s)",
	"logical":  "logical Read Trendline (Unit: KB/s)",
	"physical": "Physical Read Trendline (Unit: KB/s)",
}

// TrendPNG 渲染趋势图，1500x600（10x4 英寸 @150dpi）。
func TrendPNG(series map[string][]chartsdata.Point, metric string) ([]byte, error) {
	graph := chart.Chart{
		Width:      1500,
		Height:     600,
		Title:      titles[metric],
		TitleStyle: chart.Style{FontSize: 16},
		XAxis: chart.XAxis{
			ValueFormatter: func(v interface{}) string {
				if f, ok := v.(float64); ok {
					return time.Unix(int64(f), 0).Format("01-02")
				}
				return ""
			},
		},
		YAxis: chart.YAxis{ValueFormatter: chart.FloatValueFormatter},
	}
	var insts []string
	for inst := range series {
		insts = append(insts, inst)
	}
	sortStrings(insts)
	for idx, inst := range insts {
		pts := series[inst]
		if len(pts) > 8*24 {
			pts = pts[len(pts)-8*24:] // 最近 8 天（与 awrStats.html 展示窗口一致）
		}
		var xv []time.Time
		var yv []float64
		for _, p := range pts {
			t, err := time.Parse("2006-01-02 15:04", p.Time)
			if err != nil {
				continue
			}
			xv = append(xv, t)
			yv = append(yv, p.Value)
		}
		if len(xv) == 0 {
			continue
		}
		color := instColors[idx%len(instColors)]
		graph.Series = append(graph.Series, chart.TimeSeries{
			Name: "inst" + inst,
			Style: chart.Style{
				StrokeColor: color,
				StrokeWidth: 2.5,
				FillColor:   drawing.Color{R: color.R, G: color.G, B: color.B, A: 0x30},
			},
			XValues: xv,
			YValues: yv,
		})
	}
	buf := &bytes.Buffer{}
	if err := graph.Render(chart.PNG, buf); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

func sortStrings(s []string) {
	for i := 0; i < len(s); i++ {
		for j := i + 1; j < len(s); j++ {
			if s[j] < s[i] {
				s[i], s[j] = s[j], s[i]
			}
		}
	}
}

var barColors = []drawing.Color{
	{R: 0x1F, G: 0x77, B: 0xB4, A: 0xFF}, // 蓝
	{R: 0xFF, G: 0x7F, B: 0x0E, A: 0xFF}, // 橙
	{R: 0xD6, G: 0x27, B: 0x28, A: 0xFF}, // 红
	{R: 0x9A, G: 0x67, B: 0xB8, A: 0xFF}, // 紫
	{R: 0x8C, G: 0x56, B: 0x4B, A: 0xFF}, // 棕
	{R: 0xE3, G: 0x79, B: 0x0A, A: 0xFF}, // 深黄
	{R: 0x74, G: 0xB6, B: 0xD2, A: 0xFF}, // 浅蓝
	{R: 0x62, G: 0x8E, B: 0x9E, A: 0xFF}, // 灰青
}

// TopWaitsPNG 每日等待事件堆叠柱（Top 7 事件 + Other）。
func TopWaitsPNG(days []chartsdata.DayWaits) ([]byte, []string, error) {
	if len(days) == 0 {
		return nil, nil, fmt.Errorf("no data")
	}
	// 事件总量排序取 Top
	totals := map[string]float64{}
	for _, d := range days {
		for ev, v := range d.Events {
			totals[ev] += v
		}
	}
	var events []string
	for ev := range totals {
		events = append(events, ev)
	}
	for i := 0; i < len(events); i++ {
		for j := i + 1; j < len(events); j++ {
			if totals[events[j]] > totals[events[i]] {
				events[i], events[j] = events[j], events[i]
			}
		}
	}
	if len(events) > 7 {
		events = events[:7]
	}
	inSet := func(ev string) bool {
		for _, e := range events {
			if e == ev {
				return true
			}
		}
		return false
	}
	hasOther := false
	for ev := range totals {
		if !inSet(ev) {
			hasOther = true
			break
		}
	}
	seriesNames := append([]string{}, events...)
	if hasOther {
		seriesNames = append(seriesNames, "Other")
	}
	segStyle := func(i int) chart.Style {
		c := barColors[i%len(barColors)]
		return chart.Style{FillColor: c, StrokeColor: c, StrokeWidth: 0.5}
	}

	if len(days) > 8 {
		days = days[len(days)-8:] // 最近 8 天
	}
	graph := chart.StackedBarChart{
		Width:      1500,
		Height:     600,
		Title:      "Top Waits by Day (%)",
		TitleStyle: chart.Style{FontSize: 14, Hidden: true},
		Bars:       make([]chart.StackedBar, 0, len(days)),
	}
	// 段内只标序号（1..n），事件名对照由图下方的图例表给出（防标签重叠）
	for _, d := range days {
		bar := chart.StackedBar{Name: d.Day}
		var vals []float64
		var other float64
		for _, ev := range events {
			vals = append(vals, d.Events[ev])
		}
		if hasOther {
			for ev, v := range d.Events {
				if !inSet(ev) {
					other += v
				}
			}
			vals = append(vals, other)
		}
		total := 0.0
		for _, v := range vals {
			total += v
		}
		for i, v := range vals {
			val := chart.Value{Value: v, Style: segStyle(i)}
			if total > 0 && v/total > 0.04 {
				val.Label = strconv.Itoa(i + 1)
			}
			bar.Values = append(bar.Values, val)
		}
		graph.Bars = append(graph.Bars, bar)
	}
	buf := &bytes.Buffer{}
	if err := graph.Render(chart.PNG, buf); err != nil {
		return nil, nil, err
	}
	return buf.Bytes(), seriesNames, nil
}
