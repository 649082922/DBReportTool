// 自绘 Top Waits 每日堆叠柱（绝对秒数，对齐手工版 SQL Sentry 风格观感）。
// go-chart 的 StackedBarChart 强制百分比归一化，无法表达绝对值，故手绘。
package chart

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"math"
	"time"

	"golang.org/x/image/font"
	"golang.org/x/image/font/basicfont"
	"golang.org/x/image/math/fixed"

	"dbreporttool/internal/chartsdata"
)

type rgb struct{ r, g, b uint8 }

func (c rgb) RGBA() color.RGBA { return color.RGBA{c.r, c.g, c.b, 255} }

var twColors = []rgb{
	{31, 119, 180}, {255, 127, 14}, {214, 39, 40}, {148, 103, 189},
	{140, 86, 75}, {227, 119, 194}, {127, 127, 127}, {188, 189, 34},
	{23, 190, 207}, {174, 199, 232},
}

// TopWaitsAbsPNG 绘制每日等待事件堆叠柱（纵轴=秒）。最近 window 天。
func TopWaitsAbsPNG(days []chartsdata.DayWaits, window int) ([]byte, []string, error) {
	if len(days) == 0 {
		return nil, nil, fmt.Errorf("no data")
	}
	if len(days) > window {
		days = days[len(days)-window:]
	}
	// 事件按总量排序取 Top9 + Other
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
	if len(events) > 9 {
		events = events[:9]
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
	names := append([]string{}, events...)
	if hasOther {
		names = append(names, "Other")
	}

	// 每天各段值（事件序）
	type seg struct {
		v float64
		c rgb
	}
	maxY := 0.0
	bars := make([][]seg, len(days))
	for di, d := range days {
		var other float64
		var ss []seg
		for ei, ev := range events {
			v := d.Events[ev]
			ss = append(ss, seg{v, twColors[ei%len(twColors)]})
		}
		if hasOther {
			for ev, v := range d.Events {
				if !inSet(ev) {
					other += v
				}
			}
			ss = append(ss, seg{other, twColors[9%len(twColors)]})
		}
		// 堆叠自下而上：倒序绘制（大事件在底部）
		sum := 0.0
		for _, s := range ss {
			sum += s.v
		}
		if sum > maxY {
			maxY = sum
		}
		bars[di] = ss
	}
	maxY *= 1.08

	// 画布
	W, H := 1500, 620
	img := image.NewRGBA(image.Rect(0, 0, W, H))
	white := color.RGBA{255, 255, 255, 255}
	for x := 0; x < W; x++ {
		for y := 0; y < H; y++ {
			img.Set(x, y, white)
		}
	}
	plotL, plotR, plotT, plotB := 90, W-30, 30, H-60
	plotW, plotH := plotR-plotL, plotB-plotT
	gray := color.RGBA{120, 120, 120, 255}
	axis := color.RGBA{60, 60, 60, 255}

	// Y 轴刻度（k 缩写）+ 网格线
	yTicks := 6
	for i := 0; i <= yTicks; i++ {
		v := maxY * float64(i) / float64(yTicks)
		y := plotB - int(float64(plotH)*float64(i)/float64(yTicks))
		for x := plotL; x <= plotR; x++ {
			img.Set(x, y, gray)
		}
		label := formatK(v)
		drawText(img, plotL-8-len(label)*7, y-5, label, axis, font.Face(basicfont.Face7x13))
	}
	drawTextV(img, 22, (plotT+plotB)/2, "Wait Time (s)", axis)
	// 轴线
	for y := plotT; y <= plotB; y++ {
		img.Set(plotL, y, axis)
	}
	for x := plotL; x <= plotR; x++ {
		img.Set(x, plotB, axis)
	}
	// 柱
	n := len(bars)
	slot := float64(plotW) / float64(n)
	bw := int(slot * 0.62)
	for i, ss := range bars {
		cx := plotL + int(slot*float64(i)+slot/2)
		x0, x1 := cx-bw/2, cx+bw/2
		if x1 >= plotR {
			x1 = plotR - 1
		}
		y := plotB
		for _, s := range ss {
			if s.v <= 0 {
				continue
			}
			h := int(float64(plotH) * s.v / maxY)
			if h < 1 {
				h = 1
			}
			c := s.c.RGBA()
			for xx := x0; xx <= x1; xx++ {
				for yy := y - h; yy < y; yy++ {
					if yy >= plotT {
						img.Set(xx, yy, c)
					}
				}
			}
			img.Set(x0, y-h, color.RGBA{0, 0, 0, 255})
			img.Set(x1, y-h, color.RGBA{0, 0, 0, 255})
			y -= h
		}
		// X 轴日期标签（每隔一天画避免拥挤）
		if i%2 == 0 || n <= 12 {
			drawText(img, cx-24, plotB+8, days[i].Day, axis, font.Face(basicfont.Face7x13))
		}
	}
	buf := &bytes.Buffer{}
	if err := png.Encode(buf, img); err != nil {
		return nil, nil, err
	}
	return buf.Bytes(), names, nil
}

func formatK(v float64) string {
	if v >= 1000 {
		return fmt.Sprintf("%dk", int(math.Round(v/1000)))
	}
	return fmt.Sprintf("%d", int(math.Round(v)))
}

func drawText(img *image.RGBA, x, y int, s string, c color.RGBA, face font.Face) {
	d := &font.Drawer{
		Dst:  img,
		Src:  image.NewUniform(c),
		Face: face,
		Dot:  fixed.P(x, y),
	}
	d.DrawString(s)
}

func drawTextV(img *image.RGBA, x, yCenter int, s string, c color.RGBA) {
	face := basicfont.Face7x13
	h := len(s) * 8
	y0 := yCenter - h/2
	for i, ch := range []byte(s) {
		d := &font.Drawer{
			Dst:  img,
			Src:  image.NewUniform(c),
			Face: face,
			Dot:  fixed.P(x, y0+i*10),
		}
		d.DrawString(string(ch))
	}
}

var _ = time.Now
