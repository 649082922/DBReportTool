// DBReportTool：Oracle dataCollector 采集 -> Word 巡检报告。
//
// 双击运行（无参数）= 图形界面（本地服务 + 自动打开浏览器）；
// 命令行带参数 = CLI 模式：
//
//	dbrt oracle --input <节点1采集目录> [--node2 <节点2目录>] --template <上期docx> \
//	    --output <新.docx> [--report-date 2026-09-29]
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"

	"dbreporttool/internal/docx"
	"dbreporttool/internal/engine"
	"dbreporttool/internal/gui"
	"dbreporttool/internal/projects"
)

func main() {
	os.Exit(run())
}

func run() int {
	if len(os.Args) < 2 {
		gui.Run() // 双击：图形界面
		return 0
	}
	if os.Args[1] != "oracle" {
		fmt.Fprintln(os.Stderr, "用法: dbrt oracle --input <采集目录> [--node2 <目录>] --template <上期docx> --output <新.docx> [--report-date 2026-09-29]")
		fmt.Fprintln(os.Stderr, "   或直接双击运行使用图形界面")
		return 1
	}
	fs := flag.NewFlagSet("oracle", flag.ExitOnError)
	input := fs.String("input", "", "节点1 dataCollector 目录")
	node2 := fs.String("node2", "", "节点2 dataCollector 目录")
	tpl := fs.String("template", "", "上期 docx 底版")
	out := fs.String("output", "", "输出 docx")
	reportDate := fs.String("report-date", "", "报告日期 YYYY-MM-DD")
	project := fs.String("project", "current", "项目信息：项目ID | current=当前项目 | none=不注入")
	fs.Parse(os.Args[2:])
	if *input == "" || *tpl == "" || *out == "" {
		fmt.Fprintln(os.Stderr, "--input/--template/--output 必填（或直接双击使用图形界面）")
		return 1
	}
	emit := func(stage string, pct int) {
		fmt.Fprintf(os.Stderr, "{\"stage\":%q,\"pct\":%d}\n", stage, pct)
	}
	var projInfo docx.ProjectInfo
	if *project != "none" {
		store := projects.Load()
		p := store.Current()
		if *project != "current" {
			for _, it := range store.List() {
				if it.ID == *project {
					p = it
					break
				}
			}
		}
		projInfo = p.ToDocx()
	}
	result := engine.GenerateReport(*input, *node2, *tpl, *out, *reportDate, emit, projInfo)
	b, _ := json.Marshal(result)
	fmt.Println(string(b))
	if ok, _ := result["success"].(bool); ok {
		return 0
	}
	return 2
}
