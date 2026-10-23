// 在线巡检：从 collect.Result 直接生成报告（复用规则与渲染，OS 节标注缺失）。
package engine

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"dbreporttool/internal/chart"
	"dbreporttool/internal/chartsdata"
	"dbreporttool/internal/collect"
	"dbreporttool/internal/docx"
	"dbreporttool/internal/rules"
	"dbreporttool/internal/sandata"
)

// GenerateOnline 从在线采集结果生成报告。
func GenerateOnline(res *collect.Result, template, output, reportDate string, emit Progress, proj docx.ProjectInfo) map[string]interface{} {
	fail := func(err error) map[string]interface{} {
		return map[string]interface{}{"success": false, "error": err.Error()}
	}
	emit("rules", 55)
	rep := res.Rep
	var results []rules.NamedResult
	add := func(n string, r rules.Result) { results = append(results, rules.NamedResult{Name: n, R: r}) }
	add("Headroom", rules.RuleSCN(rep))
	add("告警日志", rules.Result{Status: "无", Desc: "在线模式未采集告警日志", Advice: ""})
	add("表空间", rules.RuleTablespaces(rep))
	add("无效对象", rules.RuleInvalidObjects(rep))
	add("备份", rules.RuleRMAN(rep, parseDateOrNow(reportDate)))
	add("切换频率", rules.RuleRedoSwitch(rep))
	add("文件系统", rules.Result{Status: "无", Desc: "在线模式未采集文件系统", Advice: ""})
	summary := rules.Build(results)

	emit("render", 75)
	var doc *docx.Document
	var docErr error
	if kind, builtin := docx.IsBuiltinTemplate(template); builtin {
		if kind != "oracle" {
			return fail(fmt.Errorf("Oracle在线生成引擎不支持模板 %s", template))
		}
		doc, docErr = docx.OpenBlank(kind)
	} else {
		doc, docErr = docx.Open(template)
	}
	if docErr != nil {
		return fail(docErr)
	}
	doc.UpdateReportDate(reportDate)
	// 摘要表章节编号：优先从模板自动提取，回落硬编码
	applySectionNumbers(doc, &summary)
	proj.ReportDate = reportDate // 封面来自/版本历史表的本期日期
	projectApplied := doc.ApplyProjectInfo(proj)
	slots := doc.CollectSlots()
	routed := 0
	// 在线数据塞进引擎的渲染管线：trends/topWaits 从 Result，awrHeads 空
	for i := len(slots) - 1; i >= 0; i-- {
		s := slots[i]
		frag, ok := renderOnline(s.Section, res, doc)
		if !ok {
			// 未覆盖节：OS 层塞标注
			frag, ok = renderMissingNote(s.Section, doc)
			if !ok {
				continue
			}
		}
		doc.InsertIntoSlot(s, frag)
		routed++
	}
	// 判定呈现：与离线一致——壳瘦身换判定条（替代旧锚点回写，
	// 修复锚点只覆盖 4/7 节、状态不带具体对象、模板壳样式陈旧三问题）
	doc.RemoveTemplateSCNTable()
	doc.RemoveSCNValueParas()
	doc.UpdateSCNShell(rep.SCN.Time, rep.SCN.Value, rep.SCN.Headroom)
	shellFill := map[string]docx.JudgeFill{}
	for _, item := range results {
		if key := shellSection(item.Name); key != "" {
			shellFill[key] = docx.JudgeFill{
				Status:   item.R.Status,
				Desc:     item.R.Desc,
				Advice:   item.R.Advice,
				Abnormal: item.R.Status == "异常",
			}
		}
	}
	filled := doc.SlimJudgeShells(shellFill)
	for _, item := range results {
		if filled[shellSection(item.Name)] {
			continue
		}
		// 综合规则锚点未命中时不走文字兜底（关键词会命中第2章介绍正文，oracle.go 同修）
		if item.Name == "数据库性能" || item.Name == "回滚段" {
			continue
		}
		verdict := item.R.Desc
		if item.R.Criterion != "" {
			verdict = verdict + "（判定标准：" + item.R.Criterion + "）"
		}
		if item.R.Status != "正常" && item.R.Advice != "" {
			verdict = verdict + "。建议：" + item.R.Advice
		}
		doc.AppendAnalysis(sectionKeyword(item.Name), verdict)
	}
	doc.ResetSummary()
	for _, row := range summary.Rows {
		doc.AppendSummaryRow(row.Seq, row.Desc, row.Section, row.Level)
	}
	doc.UpdateCategorySummary(categoryIssues(results), notAutoJudgedCats())
	doc.StripOrphanMedia()
	doc.ReplaceFill("4F81BD", "0066CC")
	doc.AlignTemplateTables()
	doc.AdjustSummaryTable()
	doc.CleanProps(propsTitle(proj))
	if err := os.MkdirAll(filepath.Dir(output), 0o755); err != nil {
		return fail(err)
	}
	savedTo, saveErr := saveReport(doc, output)
	if saveErr != nil {
		return fail(saveErr)
	}
	if savedTo != output {
		output = savedTo
	}
	emit("done", 100)
	issues := summary.Issues
	if issues == nil {
		issues = []map[string]string{}
	}
	return map[string]interface{}{
		"success": true, "output": output,
		"db_info": map[string]interface{}{"dbname": rep.DBName, "version": rep.DBVersion, "instances": rep.Instances},
		"health":  summary.HealthScore, "critical": summary.CriticalCount, "warning": summary.WarningCount,
		"issues": issues, "routed": routed, "totalSlots": len(slots),
		"projectApplied": projectApplied,
		"notes":          res.Notes,
	}
}

// renderOnline 在线路由（复用离线的 SQL 型节，OS 节标注，图用采集数据）。
func renderOnline(section string, res *collect.Result, doc *docx.Document) ([]byte, bool) {
	rep := res.Rep
	sec := section
	contains := func(k string) bool { return strContains(sec, k) }
	tbl := func(anchor string, limit int, tail bool) ([]byte, bool) {
		rows := rep.Rows(anchor, 0)
		if len(rows) == 0 {
			return nil, false
		}
		return docx.TableXML(rows, limit, tail), true
	}
	switch {
	case contains("系统配置信息"), contains("文件系统使用情况"), contains("主机名解析"), contains("用户信息"), contains("组信息"):
		return renderMissingNote(section, doc)
	case contains("数据库版本"):
		return tbl("version", 0, false)
	case contains("初始化参数"):
		return tbl("initialization_parameters", 64, false)
	case contains("字符集"):
		return tbl("nls_parameters", 0, false)
	case contains("实例情况"), contains("数据库和实例"):
		return tbl("database_instance_overview", 0, false)
	case contains("控制文件备份"):
		return nil, false
	case contains("控制文件"):
		return tbl("control_files", 0, false)
	case contains("切换频率"):
		if len(rep.Switches.Rows) == 0 {
			return nil, false
		}
		return docx.TableXMLSized(rep.Switches.Rows, 0, false, 10), true
	case contains("日志文件"):
		if len(rep.Switches.Rows) > 0 && contains("切换") {
			return docx.TableXMLSized(rep.Switches.Rows, 0, false, 10), true
		}
		return tbl("redo_logs", 0, false)
	case contains("SCN"):
		rows := [][]sandata.Cell{
			{{Text: "Time"}, {Text: "SCN Value"}, {Text: "Headroom"}},
			{{Text: rep.SCN.Time}, {Text: rep.SCN.Value}, {Text: rep.SCN.Headroom, Red: strStartsWith(rep.SCN.Headroom, "-")}},
		}
		return docx.TableXML(rows, 0, false), true
	case contains("告警日志"):
		return renderMissingNote(section, doc)
	case contains("系统表空间对象"):
		return tbl("objects_in_the_system_tablespace", 15, false)
	case contains("表空间"):
		return tbl("tablespaces", 0, false)
	case contains("数据文件"):
		return tbl("data_files", 60, false)
	case contains("保留参数"):
		return tbl("undo_retention_parameters", 0, false)
	case contains("争用"):
		return tbl("undo_segment_contention", 0, false)
	case contains("回滚段统计"):
		return waitStatsFromContention(rep), true
	case contains("回滚段空间"):
		return tbl("undo_segments", 55, false)
	case contains("无效对象"):
		return tbl("invalid_objects", 60, false)
	case contains("占用空间"):
		return tbl("top_10_segments_by_size", 12, false)
	case contains("参数文件备份"), contains("备份片"):
		return renderMissingNote(section, doc)
	case contains("备份集"):
		return tbl("rman_backup_sets", 45, true)
	case contains("备份配置"):
		return tbl("rman_configuration", 0, false)
	case contains("TOP AWR"), contains("AWR报告"):
		rows := [][]sandata.Cell{{{Text: "Item"}, {Text: "Value"}},
			{{Text: "DB Name"}, {Text: rep.DBName}},
			{{Text: "Version"}, {Text: rep.DBVersion}}}
		for i, inst := range rep.Instances {
			rows = append(rows, []sandata.Cell{{Text: itoa(i + 1)}, {Text: inst}})
		}
		return docx.TableXML(rows, 0, false), true
	case contains("TOP等待"), contains("等待事件"):
		if len(res.TopWaits) == 0 {
			return renderMissingNote(section, doc)
		}
		return topWaitsFromDays(doc, res.TopWaits), true
	case contains("DB Time"):
		return trendFromPoints(doc, res.Trends, "dbtime")
	case contains("逻辑读"):
		return trendFromPoints(doc, res.Trends, "logical")
	case contains("物理读"):
		return trendFromPoints(doc, res.Trends, "physical")
	}
	return nil, false
}

// renderMissingNote OS 层等未采节：清图并塞标注。
func renderMissingNote(section string, doc *docx.Document) ([]byte, bool) {
	note := "在线巡检模式：本节内容需要服务器本地采集（OS 层/文件/日志），未采集。"
	sec := section
	if strContains(sec, "告警") {
		note = "在线巡检模式：告警日志需服务器本地文件，未采集。建议结合离线 dataCollector 巡检补充。"
	}
	if strContains(sec, "文件系统") || strContains(sec, "系统配置") || strContains(sec, "主机名") || strContains(sec, "用户信息") || strContains(sec, "组信息") {
		note = "在线巡检模式：OS 层检查项（文件系统/内存/用户等）需服务器本地采集，本节未采集。"
	}
	if strContains(sec, "备份片") || strContains(sec, "参数文件") {
		note = "在线巡检模式：备份片明细采集自控制文件大对象视图，本节未采集；备份集与配置已采集。"
	}
	return docx.TableXML([][]sandata.Cell{{{Text: note}}}, 0, false), true
}

// ---- 小工具 ----

func strContains(s, kw string) bool  { return strings.Contains(s, kw) }
func strStartsWith(s, p string) bool { return strings.HasPrefix(s, p) }
func itoa(n int) string              { return fmt.Sprintf("%d", n) }

func parseDateOrNow(ds string) time.Time {
	if t, err := time.Parse("2006-01-02", ds); err == nil {
		return t
	}
	return time.Now()
}

func normDate(ds string) string {
	if ds == "" {
		return time.Now().Format("2006/01/02")
	}
	return strings.ReplaceAll(ds, "-", "/")
}

// waitStatsFromContention 从争用表派生 Wait statistics（在线简化）。
func waitStatsFromContention(rep *sandata.Report) []byte {
	rows := [][]sandata.Cell{{{Text: "Class"}, {Text: "Wait Ratio"}}}
	rows = append(rows, []sandata.Cell{{Text: "undo header/block 等待比率"}, {Text: "见回滚段争用表"}})
	return docx.TableXML(rows, 0, false)
}

// topWaitsFromDays 在线 Top Waits 自绘。
func topWaitsFromDays(doc *docx.Document, days []chartsdata.DayWaits) []byte {
	png, _, err := chart.TopWaitsAbsPNG(days, 62)
	if err != nil {
		return docx.TableXML([][]sandata.Cell{{{Text: "Top Waits 数据不足"}}}, 0, false)
	}
	return imgFrag(doc, png)
}

// trendFromPoints 在线趋势图。
func trendFromPoints(doc *docx.Document, trends map[string][]chartsdata.Point, metric string) ([]byte, bool) {
	pts := trends[metric]
	if len(pts) == 0 {
		return nil, false
	}
	series := map[string][]chartsdata.Point{"1": pts}
	png, err := chart.TrendPNG(series, metric)
	if err != nil {
		return nil, false
	}
	return imgFrag(doc, png), true
}
