// Package headshot 用 CDP（chromedp）驱动系统 Edge/Chrome 无头截图本地 HTML。
// 与手工版 Playwright 截图同机制（真浏览器渲染 HighCharts），稳定性远高于命令行 --screenshot。
package headshot

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"time"

	"github.com/chromedp/cdproto/cdp"
	"github.com/chromedp/chromedp"
)

var nonASCII = regexp.MustCompile(`[^\x00-\x7f]`)

// Browser 返回可用的浏览器路径。
// 优先 Playwright 缓存的 Chromium（独立 profile，最稳），其次 Edge/Chrome。
func Browser() []string {
	var out []string
	// Playwright Chromium（本机开发环境）
	pwHits, _ := filepath.Glob(filepath.Join(os.Getenv("LOCALAPPDATA"),
		`ms-playwright`, `chromium-*`, `chrome-win*`, `chrome.exe`))
	out = append(out, pwHits...)
	for _, p := range []string{
		`C:\Program Files (x86)\Microsoft\Edge\Application\msedge.exe`,
		`C:\Program Files\Microsoft\Edge\Application\msedge.exe`,
		`C:\Program Files\Google\Chrome\Application\chrome.exe`,
		`C:\Program Files (x86)\Google\Chrome\Application\chrome.exe`,
	} {
		if st, err := os.Stat(p); err == nil && !st.IsDir() {
			out = append(out, p)
		}
	}
	return out
}

// ShotCharts 渲染 HTML 并截取各图表块（垂直投影切分）。
// 返回每块 PNG 字节：awr_top_waits.html → 3 块（总图+实例1+实例2，取总图即第 0 块）；
// awrStats.html → 3 块（DB Time / Logical / Physical）。
func ShotCharts(htmlPath string, width int) ([][]byte, error) {
	// 中文路径拷到临时（file URL 稳定性）
	safe := htmlPath
	if nonASCII.MatchString(htmlPath) {
		tmp := filepath.Join(os.TempDir(), fmt.Sprintf("dbrt_page_%d.html", time.Now().UnixNano()))
		data, err := os.ReadFile(htmlPath)
		if err != nil {
			return nil, err
		}
		if err := os.WriteFile(tmp, data, 0644); err != nil {
			return nil, err
		}
		defer os.Remove(tmp)
		safe = tmp
	}

	browsers := Browser()
	if len(browsers) == 0 {
		return nil, fmt.Errorf("未找到 Edge/Chrome")
	}
	var shots [][]byte
	var lastErr error
	for _, b := range browsers {
		shots, lastErr = renderPNG(b, safe, width)
		if lastErr == nil {
			break
		}
	}
	if lastErr != nil {
		return nil, lastErr
	}
	return shots, nil
}

func renderPNG(browser, htmlPath string, width int) ([][]byte, error) {
	opts := append(chromedp.DefaultExecAllocatorOptions[:],
		chromedp.ExecPath(browser),
		chromedp.Headless,
		chromedp.DisableGPU,
		chromedp.Flag("window-size", fmt.Sprintf("%d,%d", width, 900)),
		chromedp.Flag("hide-scrollbars", true),
	)
	allocCtx, cancel := chromedp.NewExecAllocator(context.Background(), opts...)
	defer cancel()
	ctx, cancel2 := chromedp.NewContext(allocCtx)
	defer cancel2()
	ctx, cancel3 := context.WithTimeout(ctx, 45*time.Second)
	defer cancel3()

	url := "file:///" + filepath.ToSlash(htmlPath)
	if err := chromedp.Do(ctx,
		chromedp.Navigate(url),
		chromedp.Sleep(3500*time.Millisecond), // HighCharts 渲染
	); err != nil {
		return nil, err
	}
	// 每个图表容器单独截图（与手工版 Playwright 元素截图同机制）
	nodes, err := chromedp.Run(ctx, chromedp.Nodes(chromedp.CSSAll(".highcharts-container")))
	if err != nil {
		return nil, err
	}
	if len(nodes) == 0 {
		return nil, fmt.Errorf("页面无图表容器")
	}
	var shots [][]byte
	for _, n := range nodes {
		shot, err := chromedp.Run(ctx, chromedp.Screenshot([]cdp.NodeID{n.NodeID}))
		if err != nil {
			return nil, err
		}
		shots = append(shots, shot)
	}
	return shots, nil
}
