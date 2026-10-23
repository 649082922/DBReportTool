// Package gui 内嵌 HTTP 界面：双击 dbrt.exe 即启动并打开浏览器。
// （浏览器安全限制拿不到本地绝对路径，路径选择用手输 + 服务端目录浏览。）
package gui

import (
	"embed"
	"encoding/json"
	"fmt"
	"io/fs"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"sort"
	"strings"
	"time"
	"unicode/utf8"

	"golang.org/x/text/encoding/simplifiedchinese"

	"dbreporttool/internal/collect"
	"dbreporttool/internal/docx"
	"dbreporttool/internal/engine"
	"dbreporttool/internal/projects"
	"dbreporttool/internal/targets"
)

//go:embed web/index.html
var webFS embed.FS

// Run 启动界面并打开浏览器，阻塞直到窗口关闭（Ctrl+C）。
func Run() {
	mux := http.NewServeMux()
	sub, _ := fs.Sub(webFS, "web")
	mux.Handle("/", http.FileServer(http.FS(sub)))
	mux.HandleFunc("/api/ls", apiLs)
	mux.HandleFunc("/api/scan", apiScan)
	mux.HandleFunc("/api/generate", apiGenerate)
	mux.HandleFunc("/api/open", apiOpen)
	mux.HandleFunc("/api/pickdir", apiPickDir)
	mux.HandleFunc("/api/projects", apiProjects)
	mux.HandleFunc("/api/excel", apiExcel)
	mux.HandleFunc("/api/probe", apiProbe)
	mux.HandleFunc("/api/generate_online", apiGenerateOnline)
	mux.HandleFunc("/api/pickfile", apiPickFile)

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		fmt.Println("启动界面失败:", err)
		return
	}
	url := fmt.Sprintf("http://127.0.0.1:%d", ln.Addr().(*net.TCPAddr).Port)
	fmt.Println("巡检报告生成器已启动:", url)
	fmt.Println("（关闭本窗口或按 Ctrl+C 退出）")
	go openBrowser(url)
	if err := http.Serve(ln, mux); err != nil {
		fmt.Println("服务退出:", err)
	}
}

func openBrowser(url string) {
	time.Sleep(300 * time.Millisecond)
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "windows":
		cmd = exec.Command("rundll32", "url.dll,FileProtocolHandler", url)
	case "darwin":
		cmd = exec.Command("open", url)
	default:
		cmd = exec.Command("xdg-open", url)
	}
	_ = cmd.Start()
}

func writeJSON(w http.ResponseWriter, v interface{}) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	_ = json.NewEncoder(w).Encode(v)
}

// ---- /api/ls：目录浏览 ----

type lsEntry struct {
	Name string `json:"name"`
	Dir  bool   `json:"dir"`
}

func apiLs(w http.ResponseWriter, r *http.Request) {
	p := r.URL.Query().Get("path")
	if p == "" {
		// 返回盘符
		var out []lsEntry
		for _, d := range []string{"A", "B", "C", "D", "E", "F", "G", "H"} {
			if st, err := os.Stat(d + `:\`); err == nil && st.IsDir() {
				out = append(out, lsEntry{Name: d + `:\`, Dir: true})
			}
		}
		writeJSON(w, map[string]interface{}{"path": "", "entries": out})
		return
	}
	st, err := os.Stat(p)
	if err != nil || !st.IsDir() {
		writeJSON(w, map[string]interface{}{"error": "目录不存在"})
		return
	}
	entries, _ := os.ReadDir(p)
	var out []lsEntry
	if parent := filepath.Dir(p); parent != p {
		out = append(out, lsEntry{Name: "..", Dir: true})
	}
	var dirs, files []lsEntry
	for _, e := range entries {
		if e.IsDir() {
			dirs = append(dirs, lsEntry{Name: e.Name(), Dir: true})
		} else {
			files = append(files, lsEntry{Name: e.Name(), Dir: false})
		}
	}
	sort.Slice(dirs, func(i, j int) bool { return dirs[i].Name < dirs[j].Name })
	sort.Slice(files, func(i, j int) bool { return files[i].Name < files[j].Name })
	out = append(out, dirs...)
	out = append(out, files...)
	writeJSON(w, map[string]interface{}{"path": p, "entries": out})
}

// ---- /api/scan：扫描巡检根目录 -> 库清单 ----

type scannedDB struct {
	Key         string   `json:"key"`               // 业务库名（用于匹配模板）
	DBType      string   `json:"dbType"`            // Oracle、MySQL、DM8 等数据库类型
	SourceKind  string   `json:"sourceKind"`        // collector 或 html
	AltKeys     []string `json:"altKeys,omitempty"` // 备用名（如压缩包别名），模板匹配兜底
	NodeDirs    []string `json:"nodeDirs"`          // Oracle 节点采集目录（绝对路径）
	HTMLFiles   []string `json:"htmlFiles"`         // 独立数据库巡检 HTML（绝对路径）
	Template    string   `json:"template"`          // 自动匹配到的模板
	CanGenerate bool     `json:"canGenerate"`       // 当前是否已有对应的 Word 生成引擎
	HasMongo    bool     `json:"hasMongo"`
	MongoHtml   []string `json:"mongoHtml"` // 兼容旧版 MongoDB 扫描结果
}

func apiScan(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Root string `json:"root"`
	}
	_ = json.NewDecoder(r.Body).Decode(&req)
	if req.Root == "" {
		writeJSON(w, map[string]interface{}{"error": "请输入巡检根目录"})
		return
	}
	dbs, warnings := ScanRootDetailed(req.Root)
	writeJSON(w, map[string]interface{}{"root": req.Root, "dbs": dbs,
		"reportDate": DetectDate(req.Root), "warnings": warnings})
}

// DetectDate 从目录/文件名自动识别巡检日期（YYYY-MM-DD）。
// 优先级：根目录名 8 位(_20260929) > 根目录名 6 位(260929) > 子项 8 位 > sandata 文件名。
func DetectDate(root string) string {
	re8 := regexp.MustCompile(`(20\d{6})`)
	re6 := regexp.MustCompile(`(?:^|[^0-9])(\d{6})(?:[^0-9]|$)`)
	base := filepath.Base(strings.TrimRight(root, `\/`))
	if m := re8.FindStringSubmatch(base); m != nil {
		return m[1][:4] + "-" + m[1][4:6] + "-" + m[1][6:8]
	}
	if m := re6.FindStringSubmatch(base); m != nil {
		d := m[1]
		return "20" + d[:2] + "-" + d[2:4] + "-" + d[4:6]
	}
	entries, _ := os.ReadDir(root)
	for _, e := range entries {
		if m := re8.FindStringSubmatch(e.Name()); m != nil {
			return m[1][:4] + "-" + m[1][4:6] + "-" + m[1][6:8]
		}
	}
	return ""
}

// ---- /api/generate：生成（复用 main.go 的引擎函数）----

func apiGenerate(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Node1      string `json:"node1"`
		Node2      string `json:"node2"`
		HTML       string `json:"html"`
		DBType     string `json:"dbType"`
		Template   string `json:"template"`
		Output     string `json:"output"`
		ReportDate string `json:"reportDate"`
	}
	_ = json.NewDecoder(r.Body).Decode(&req)
	flusher, ok := w.(http.Flusher)
	w.Header().Set("Content-Type", "text/event-stream; charset=utf-8")
	if !ok {
		writeJSON(w, map[string]interface{}{"error": "streaming unsupported"})
		return
	}
	send := func(stage string, pct int) {
		b, _ := json.Marshal(map[string]interface{}{"stage": stage, "pct": pct})
		fmt.Fprintf(w, "data: %s\n\n", b)
		flusher.Flush()
	}
	proj := toProj(projectStore.Current())
	var result map[string]interface{}
	if req.HTML != "" {
		result = engine.GenerateHTMLReport(req.HTML, req.DBType, req.Template, req.Output, req.ReportDate, send, proj)
	} else {
		result = engine.GenerateReport(req.Node1, req.Node2, req.Template, req.Output, req.ReportDate, send, proj)
	}
	send("_final", 100)
	b, _ := json.Marshal(map[string]interface{}{"stage": "done", "result": result})
	fmt.Fprintf(w, "data: %s\n\n", b)
	flusher.Flush()
}

// ---- /api/pickdir：Windows 原生文件夹选择对话框（Shell.BrowseForFolder） ----

func apiPickDir(w http.ResponseWriter, r *http.Request) {
	if runtime.GOOS != "windows" {
		writeJSON(w, map[string]interface{}{"path": ""})
		return
	}
	start := r.URL.Query().Get("start")
	// GetForegroundWindow 取前台窗口（点"浏览"时的浏览器）作 owner，
	// 保证对话框置前；PowerShell 强制 UTF-8 输出防中文路径乱码。
	script := `$ErrorActionPreference='SilentlyContinue';` +
		`[Console]::OutputEncoding=[System.Text.Encoding]::UTF8;` +
		`Add-Type -TypeDefinition 'using System;using System.Runtime.InteropServices;` +
		`public class W{[DllImport("user32.dll")]public static extern IntPtr GetForegroundWindow();` +
		`[DllImport("user32.dll")]public static extern bool SetForegroundWindow(IntPtr h);}';` +
		`$shell = New-Object -ComObject Shell.Application;` +
		`$f = $shell.BrowseForFolder([W]::GetForegroundWindow(), '选择目录', 0x11, '` + escapePs(start) + `');` +
		`if ($f) { Write-Output $f.Self.Path }`
	cmd := exec.Command("powershell", "-NoProfile", "-NonInteractive", "-Command", script)
	out, _ := cmd.Output()
	path := strings.TrimSpace(decodeConsole(out))
	writeJSON(w, map[string]interface{}{"path": path})
}

// decodeConsole 控制台输出解码：合法 UTF-8 直接用，否则按 GBK 兜底。
func decodeConsole(b []byte) string {
	if utf8.Valid(b) {
		return string(b)
	}
	dec := simplifiedchinese.GBK.NewDecoder()
	if s, err := dec.Bytes(b); err == nil {
		return string(s)
	}
	return string(b)
}

// escapePs 防注入：单引号串内的单引号翻倍。
func escapePs(s string) string {
	return strings.ReplaceAll(s, "'", "''")
}

// ---- /api/open：打开文件/目录 ----

func apiOpen(w http.ResponseWriter, r *http.Request) {
	p := r.URL.Query().Get("path")
	if p == "" {
		http.Error(w, `{"error":"路径不能为空"}`, http.StatusBadRequest)
		return
	}
	st, err := os.Stat(p)
	if err != nil {
		w.WriteHeader(http.StatusNotFound)
		writeJSON(w, map[string]interface{}{"error": "文件或目录不存在：" + p})
		return
	}

	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "windows":
		if st.IsDir() {
			cmd = exec.Command("explorer", p)
		} else {
			cmd = exec.Command("rundll32", "url.dll,FileProtocolHandler", p)
		}
	case "darwin":
		cmd = exec.Command("open", p)
	default:
		cmd = exec.Command("xdg-open", p)
	}
	if err := cmd.Start(); err != nil {
		w.WriteHeader(http.StatusInternalServerError)
		writeJSON(w, map[string]interface{}{"error": "无法打开：" + err.Error()})
		return
	}
	writeJSON(w, map[string]interface{}{"ok": true})
}

// ---- 项目信息 ----

var projectStore = projects.Load()

func toProj(p projects.Info) docx.ProjectInfo {
	return p.ToDocx()
}

func apiProjects(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case "GET":
		writeJSON(w, map[string]interface{}{"list": projectStore.List(), "current": projectStore.Current()})
	case "POST": // upsert
		var p projects.Info
		_ = json.NewDecoder(r.Body).Decode(&p)
		saved := projectStore.Upsert(p)
		_ = projectStore.Save()
		writeJSON(w, map[string]interface{}{"ok": true, "project": saved})
	case "DELETE":
		var req struct {
			ID string `json:"id"`
		}
		_ = json.NewDecoder(r.Body).Decode(&req)
		projectStore.Delete(req.ID)
		_ = projectStore.Save()
		writeJSON(w, map[string]interface{}{"ok": true})
	case "PUT": // select
		var req struct {
			ID string `json:"id"`
		}
		_ = json.NewDecoder(r.Body).Decode(&req)
		projectStore.Select(req.ID)
		_ = projectStore.Save()
		writeJSON(w, map[string]interface{}{"ok": true})
	}
}

// ---- Excel 目标 ----

func apiExcel(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Path string `json:"path"`
	}
	_ = json.NewDecoder(r.Body).Decode(&req)
	ts, err := targets.ReadExcel(req.Path)
	if err != nil {
		writeJSON(w, map[string]interface{}{"error": err.Error()})
		return
	}
	writeJSON(w, map[string]interface{}{"targets": ts})
}

// apiPickFile Windows 原生文件选择（PowerShell OpenFileDialog）。
func apiPickFile(w http.ResponseWriter, r *http.Request) {
	if runtime.GOOS != "windows" {
		writeJSON(w, map[string]interface{}{"path": ""})
		return
	}
	filter := r.URL.Query().Get("filter")
	if filter == "" {
		filter = "Excel 文件|*.xlsx;*.xls|所有文件|*.*"
	}
	script := `$ErrorActionPreference='SilentlyContinue';` +
		`[Console]::OutputEncoding=[System.Text.Encoding]::UTF8;` +
		`Add-Type -AssemblyName System.Windows.Forms;` +
		`$f = New-Object Windows.Forms.OpenFileDialog;` +
		`$f.Filter = '` + escapePs(filter) + `';` +
		`$f.Title = '选择文件';` +
		`if ($f.ShowDialog() -eq [Windows.Forms.DialogResult]::OK) { Write-Output $f.FileName }`
	cmd := exec.Command("powershell", "-NoProfile", "-NonInteractive", "-Command", script)
	out, _ := cmd.Output()
	writeJSON(w, map[string]interface{}{"path": strings.TrimSpace(decodeConsole(out))})
}

// ---- 连通探测 ----

func apiProbe(w http.ResponseWriter, r *http.Request) {
	var t targets.Target
	_ = json.NewDecoder(r.Body).Decode(&t)
	t.Probe()
	writeJSON(w, t)
}

// ---- 在线生成 ----

func apiGenerateOnline(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Target     targets.Target `json:"target"`
		Template   string         `json:"template"`
		Output     string         `json:"output"`
		ReportDate string         `json:"reportDate"`
	}
	_ = json.NewDecoder(r.Body).Decode(&req)
	flusher, ok := w.(http.Flusher)
	w.Header().Set("Content-Type", "text/event-stream; charset=utf-8")
	if !ok {
		writeJSON(w, map[string]interface{}{"error": "streaming unsupported"})
		return
	}
	send := func(stage string, pct int) {
		b, _ := json.Marshal(map[string]interface{}{"stage": stage, "pct": pct})
		fmt.Fprintf(w, "data: %s\n\n", b)
		flusher.Flush()
	}
	send("connect", 10)
	res, err := collect.Collect(req.Target.DSN(), req.Target.IP+":"+req.Target.Port+"/"+req.Target.Service)
	if err != nil {
		send("_final", 100)
		b, _ := json.Marshal(map[string]interface{}{"stage": "done", "result": map[string]interface{}{"success": false, "error": err.Error()}})
		fmt.Fprintf(w, "data: %s\n\n", b)
		return
	}
	send("collect", 60)
	proj := toProj(projectStore.Current())
	result := engine.GenerateOnline(res, req.Template, req.Output, req.ReportDate, send, proj)
	send("_final", 100)
	b, _ := json.Marshal(map[string]interface{}{"stage": "done", "result": result})
	fmt.Fprintf(w, "data: %s\n\n", b)
	flusher.Flush()
}
