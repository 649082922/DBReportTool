// Package engine 报告生成核心（CLI 与 GUI 共用）。
package engine

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"

	"dbreporttool/internal/alertlog"
	"dbreporttool/internal/awr"
	"dbreporttool/internal/chart"
	"dbreporttool/internal/chartsdata"
	"dbreporttool/internal/docx"
	"dbreporttool/internal/headshot"
	"dbreporttool/internal/indexhtml"
	"dbreporttool/internal/osreport"
	"dbreporttool/internal/rules"
	"dbreporttool/internal/sandata"
)

// Progress 进度回调：stage + pct。
type Progress func(stage string, pct int)

// GenerateReport 生成一份 Oracle 巡检报告，返回 JSON 兼容的 map。
func GenerateReport(node1, node2, template, output, reportDate string, emit Progress, proj docx.ProjectInfo) map[string]interface{} {
	fail := func(err error) map[string]interface{} {
		return map[string]interface{}{"success": false, "error": err.Error()}
	}
	var projectApplied []string // 封面注入了哪些落点（透出给 GUI/CLI）
	emit("scan", 5)
	sandataPath := findFile(node1, `^sandata_report_v\d+_.*_Basic\.html$`, "AWR_Reports")
	if sandataPath == "" {
		return fail(fmt.Errorf("未找到 sandata 报告（%s\\AWR_Reports）", node1))
	}
	emit("sandata", 15)
	rep, err := sandata.Parse(sandataPath)
	if err != nil {
		return fail(err)
	}

	emit("os", 25)
	os1 := parseOS(node1)
	var os2 osreport.Sections
	if node2 != "" {
		os2 = parseOS(node2)
	}

	emit("alert", 35)
	alert := indexhtml.ParseAlert(node1)
	alertLog := &alertlog.ORAStats{Codes: map[string]int{}}
	for i, dir := range []string{node1, node2} {
		if dir == "" {
			continue
		}
		if p := findFile(dir, `^alert_.*\.log\.html$`, "Logs"); p != "" {
			if st, err := alertlog.ORAStat(p); err == nil {
				source := fmt.Sprintf("节点%d", i+1)
				for j := range st.Events {
					st.Events[j].Source = source
				}
				mergeAlertStats(alertLog, st)
			}
		}
	}
	if len(alertLog.Events) > 0 {
		alert = alertInfoFromLog(alertLog)
	}

	emit("trends", 45)
	chartsDir := filepath.Join(node1, "Charts")
	trends := map[string]map[string][]chartsdata.Point{}
	for _, m := range []string{"dbtime", "logical", "physical"} {
		if _, err := os.Stat(chartsDir); err == nil {
			trends[m] = chartsdata.Trend(chartsDir, m)
		}
	}
	var topWaits []chartsdata.DayWaits
	if _, err := os.Stat(chartsDir); err == nil {
		topWaits = chartsdata.TopWaits(chartsDir) // txt 原始数据（与 HighCharts 总图按天合计一致，fallback 自绘用）
	}

	// 浏览器截图（与手工版同源同效果，优先使用；失败回落自绘）
	emit("charts", 50)
	var topWaitsShot []byte
	var statsShots [][]byte
	if hs, _ := headshot.ShotCharts(filepath.Join(chartsDir, "awr_top_waits.html"), 1320); len(hs) > 0 {
		topWaitsShot = hs[0] // 第0块=总图（实例1/2在后）
	}
	if hs, _ := headshot.ShotCharts(filepath.Join(chartsDir, "awrStats.html"), 1320); len(hs) >= 3 {
		statsShots = hs // [DB Time, Logical, Physical]
	}

	// AWR 头部（3.7.1）：每实例一份（两个图位分别用 inst1/inst2）
	var awrHeads []*awr.Head
	for _, pk := range indexhtml.AWRPick(node1) {
		if pk.File != "" {
			if h := awr.ParseHead(pk.File); h != nil {
				h.InstanceID = pk.Inst
				h.InstanceName = pk.Name
				h.PickTime = pk.Time
				awrHeads = append(awrHeads, h)
			}
		}
	}

	emit("rules", 60)
	ref := time.Now()
	if reportDate != "" {
		if t, err := time.Parse("2006-01-02", reportDate); err == nil {
			ref = t
		}
	}
	var results []rules.NamedResult
	add := func(n string, r rules.Result) { results = append(results, rules.NamedResult{Name: n, R: r}) }
	add("文件系统", rules.RuleDF(os1, os2))
	add("切换频率", rules.RuleRedoSwitch(rep))
	add("Headroom", rules.RuleSCN(rep))
	add("告警日志", rules.RuleAlert(alertLog.Codes, alertLog.Last))
	add("表空间", rules.RuleTablespaces(rep))
	add("无效对象", rules.RuleInvalidObjects(rep))
	add("备份", rules.RuleRMAN(rep, ref))
	add("回滚段", rules.RuleUndo(rep))
	add("数据库性能", rules.RulePerf(awrHeads))
	summary := rules.Build(results)

	emit("render", 75)
	var doc *docx.Document
	var docErr error
	if kind, builtin := docx.IsBuiltinTemplate(template); builtin {
		if kind != "oracle" {
			return fail(fmt.Errorf("Oracle生成引擎不支持模板 %s", template))
		}
		doc, docErr = docx.OpenBlank(kind)
	} else {
		doc, docErr = docx.Open(template)
	}
	if docErr != nil {
		return fail(docErr)
	}
	doc.UpdateReportDate(reportDate)
	// 摘要表章节编号：优先从模板自动提取（适配任意编号族），回落硬编码
	applySectionNumbers(doc, &summary)
	// 项目信息注入封面（作者/项目名称/主题/分发/版本历史/审阅者/Logo）
	proj.ReportDate = reportDate // 封面来自/版本历史表的本期日期
	projectApplied = doc.ApplyProjectInfo(proj)
	slots := doc.CollectSlots()
	routed := 0
	sectionSeq := map[string]int{} // 同一节的第几个图位（从后往前计数）
	sectionSlotTotal := map[string]int{}
	for _, s := range slots {
		sectionSlotTotal[s.Section]++
	}
	missedSections := []string{}
	for i := len(slots) - 1; i >= 0; i-- {
		s := slots[i]
		n := sectionSeq[s.Section]
		sectionSeq[s.Section] = n + 1
		frag, ok := renderSection(s.Section, n, sectionSlotTotal[s.Section], rep, os1, os2, alert, trends, topWaits, awrHeads, topWaitsShot, statsShots, doc)
		if !ok {
			missedSections = append(missedSections, s.Section) // 诊断：未路由图位
			continue
		}
		doc.InsertIntoSlot(s, frag)
		routed++
	}

	// 方案B：保留模板判定壳，回填 状态/建议（判断标准维持模板口径）；
	// 模板无壳的节退回方案A（补"分析："行）
	doc.RemoveTemplateSCNTable()                                      // 删模板残留的 SCN 旧值小表（壳除外，壳内由 UpdateSCNShell 覆写）
	doc.RemoveSCNValueParas()                                         // 清表外散落的旧 SCN 裸值段
	doc.UpdateSCNShell(rep.SCN.Time, rep.SCN.Value, rep.SCN.Headroom) // SCN 壳日期行三元组换新值
	shellFill := map[string]docx.JudgeFill{}
	fillOf := func(r rules.Result) docx.JudgeFill {
		return docx.JudgeFill{Status: r.Status, Desc: r.Desc, Advice: r.Advice, Abnormal: r.Status == "异常"}
	}
	for _, item := range results {
		if key := shellSection(item.Name); key != "" {
			shellFill[key] = fillOf(item.R)
		}
	}
	// 综合规则回填锚点节：数据库性能结论同步到性能区判定条（TOP AWR/等待事件），
	// 回滚段结论挂到争用节——避免 1-1 印"异常"而正文判定条还留模板旧"正常"的自相矛盾
	for _, item := range results {
		switch item.Name {
		case "数据库性能":
			shellFill["TOP AWR报告"] = fillOf(item.R)
			shellFill["TOP等待事件"] = fillOf(item.R)
		case "回滚段":
			shellFill["回滚段争用"] = fillOf(item.R)
		}
	}
	filled := doc.SlimJudgeShells(shellFill)
	for _, item := range results {
		if filled[shellSection(item.Name)] {
			continue
		}
		// 综合规则（数据库性能/回滚段）锚点未命中时不走文字兜底——
		// 其关键词（如"数据库性能"）会命中第2章介绍性正文，把判定条插错位置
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
	// 表格1-1 按类目联动：检出问题的类目结论改"异常"+问题摘要
	doc.UpdateCategorySummary(categoryIssues(results), notAutoJudgedCats())

	doc.StripOrphanMedia()
	// 模板遗留的 Office 蓝表头(4F81BD)统一为文档主色深蓝(0066CC)
	doc.ReplaceFill("4F81BD", "0066CC")
	// 模板静态表（1-1/摘要/基本信息/检查项目/SCN旧表）左右缘归一到正文基线
	doc.AlignTemplateTables()
	// 摘要表列宽重排：序号收窄、相关章节加宽（写全章节名）
	doc.AdjustSummaryTable()
	// 清掉模板壳遗留的第三方文档元数据（title/author/company/custom 属性）
	doc.CleanProps(propsTitle(proj))
	if err := os.MkdirAll(filepath.Dir(output), 0o755); err != nil {
		return fail(err)
	}
	savedTo, saveErr := saveReport(doc, output)
	if saveErr != nil {
		return fail(saveErr)
	}
	if savedTo != output {
		output = savedTo // 被占用时已改写 _新.docx，结果里回报实际路径
	}

	emit("done", 100)
	issues := summary.Issues
	if issues == nil {
		issues = []map[string]string{}
	}
	return map[string]interface{}{
		"success":        true,
		"output":         output,
		"db_info":        map[string]interface{}{"dbname": rep.DBName, "version": rep.DBVersion, "instances": rep.Instances},
		"health":         summary.HealthScore,
		"critical":       summary.CriticalCount,
		"warning":        summary.WarningCount,
		"issues":         issues,
		"routed":         routed,
		"projectApplied": projectApplied,
		"totalSlots":     len(slots),
		"slotMisses":     missedSections,
	}
}

func orEmpty(s string) string {
	if s == "" {
		return "无"
	}
	return s
}

func parseOS(dir string) osreport.Sections {
	p := findFile(dir, `^os_report.*\.html$`, "OS_Info")
	if p == "" {
		return nil
	}
	secs, err := osreport.Parse(p)
	if err != nil {
		return nil
	}
	return secs
}

func findFile(dir, nameRe, sub string) string {
	re := regexp.MustCompile(nameRe)
	d := filepath.Join(dir, sub)
	entries, err := os.ReadDir(d)
	if err != nil {
		return ""
	}
	for _, e := range entries {
		if !e.IsDir() && re.MatchString(e.Name()) {
			return filepath.Join(d, e.Name())
		}
	}
	return ""
}

// renderSection 按节标题生成片段。
func renderSection(section string, nth, slotTotal int, rep *sandata.Report, os1, os2 osreport.Sections,
	alert *indexhtml.AlertInfo, trends map[string]map[string][]chartsdata.Point,
	topWaits []chartsdata.DayWaits, awrHeads []*awr.Head,
	topWaitsShot []byte, statsShots [][]byte, doc *docx.Document) ([]byte, bool) {
	s := section
	contains := func(kw string) bool { return strings.Contains(s, kw) }
	type limit struct {
		n    int
		tail bool
	}
	table := func(rows [][]sandata.Cell, lim limit) ([]byte, bool) {
		if len(rows) == 0 {
			return nil, false
		}
		return docx.TableXML(rows, lim.n, lim.tail), true
	}
	full := limit{0, false}
	param := limit{64, false}
	long := limit{60, false}
	rmanTail := limit{45, true}

	switch {
	case contains("系统配置信息"):
		return osTables(os1, os2, "Operation System Configuration")
	case contains("文件系统使用情况"):
		return osTables(os1, os2, "File System Usage")
	case contains("主机名解析"):
		return osTables(os1, nil, "Naming Resolution")
	case contains("用户信息"):
		return osTables(os1, nil, "OS Users")
	case contains("组信息"):
		return osTables(os1, nil, "OS Groups")
	case contains("数据库版本"):
		return table(rep.Rows("version", 0), full)
	case contains("初始化参数"):
		if frag, ok := paramTableFull(rep); ok {
			return frag, true
		}
		return table(rep.Rows("initialization_parameters", 0), param)
	case contains("字符集"):
		return table(rep.Rows("nls_parameters", 0), full)
	case contains("实例情况"), contains("数据库和实例"):
		return table(rep.Rows("database_instance_overview", 0), full)
	case contains("控制文件备份"):
		return table(rep.Rows("rman_backup_control_files", 0), rmanTail)
	case contains("控制文件"):
		return table(rep.Rows("control_files", 0), full)
	case contains("切换频率"):
		if len(rep.Switches.Rows) == 0 {
			return nil, false
		}
		// 26 列小时矩阵：缩小字号（5pt）避免挤压；尾注说明首末边界天
		frag := docx.TableXMLSized(rep.Switches.Rows, 0, false, 10)
		note := `<w:p><w:pPr><w:spacing w:before="20" w:after="0"/></w:pPr><w:r><w:rPr><w:sz w:val="14"/><w:szCs w:val="14"/><w:color w:val="808080"/></w:rPr><w:t xml:space="preserve">注：首末两日为 30 天采集窗口边界，仅部分小时有数据。</w:t></w:r></w:p>`
		return append(frag, note...), true
	case contains("日志文件"):
		return table(rep.Rows("redo_logs", 0), full)
	case contains("SCN"):
		rows := [][]sandata.Cell{
			{{Text: "Time"}, {Text: "SCN Value"}, {Text: "Headroom"}},
			{{Text: rep.SCN.Time}, {Text: rep.SCN.Value}, {Text: rep.SCN.Headroom, Red: strings.HasPrefix(rep.SCN.Headroom, "-")}},
		}
		return table(rows, full)
	case contains("告警日志"):
		return alertTable(alert), true
	case contains("系统表空间对象"):
		return table(filterTailRows(rep.Rows("objects_in_the_system_tablespace", 0)), limit{15, false})
	case contains("表空间"):
		return table(rep.Rows("tablespaces", 0), full)
	case contains("数据文件"):
		return table(rep.Rows("data_files", 0), long)
	case contains("保留参数"):
		return table(rep.Rows("undo_retention_parameters", 0), full)
	case contains("争用"):
		return table(rep.Rows("undo_segment_contention", 0), full)
	case contains("回滚段统计"):
		return table(rep.Rows("undo_segment_contention", 1), full)
	case contains("回滚段空间"):
		return table(rep.Rows("undo_segments", 0), limit{55, false})
	case contains("无效对象"):
		return table(filterTailRows(rep.Rows("invalid_objects", 0)), long)
	case contains("占用空间"):
		return table(rep.Rows("top_10_segments_by_size", 0), limit{12, false})
	case contains("参数文件备份"):
		return table(rep.Rows("rman_backup_spfile", 0), rmanTail)
	case contains("备份片"):
		return table(rep.Rows("rman_backup_pieces", 0), rmanTail)
	case contains("备份集"):
		return table(rep.Rows("rman_backup_sets", 0), rmanTail)
	case contains("备份配置"):
		return table(rep.Rows("rman_configuration", 0), full)
	case contains("TOP AWR"), contains("AWR报告"):
		if len(awrHeads) == 0 {
			return awrTable(rep, nil), true
		}
		// 现有模板的两张 AWR 示例图位于同一单元格，只形成一个插槽；此时
		// 在该插槽内依次输出全部实例。若新模板提供多个独立插槽，则一槽一实例。
		if slotTotal <= 1 {
			var frag []byte
			for _, h := range awrHeads {
				frag = append(frag, awrTable(rep, h)...)
			}
			return frag, true
		}
		head := awrHeadForSlot(awrHeads, nth)
		return awrTable(rep, head), true
	case contains("TOP等待"), contains("等待事件"):
		if len(topWaitsShot) > 0 {
			return imgFrag(doc, topWaitsShot), true // 浏览器截图（与手工版同源）
		}
		return topWaitsFrag(doc, topWaits)
	case contains("DB Time"):
		if len(statsShots) > 0 {
			return imgFrag(doc, statsShots[0]), true
		}
		return trendFrag(doc, trends, "dbtime")
	case contains("逻辑读"):
		if len(statsShots) > 1 {
			return imgFrag(doc, statsShots[1]), true
		}
		return trendFrag(doc, trends, "logical")
	case contains("物理读"):
		if len(statsShots) > 2 {
			return imgFrag(doc, statsShots[2]), true
		}
		return trendFrag(doc, trends, "physical")
	}
	return nil, false
}

func osTables(os1, os2 osreport.Sections, kw string) ([]byte, bool) {
	var frag []byte
	got := false
	for _, secs := range []osreport.Sections{os1, os2} {
		if secs == nil {
			continue
		}
		for _, tbl := range secs.Find(kw) {
			if len(tbl) > 0 {
				frag = append(frag, docx.TableXML(tbl, 0, false)...)
				got = true
			}
		}
	}
	return frag, got
}

func alertTable(alert *indexhtml.AlertInfo) []byte {
	rows := [][]sandata.Cell{{{Text: "Time"}, {Text: "Error Code"}, {Text: "Error Message"}, {Text: "Trace File"}}}
	groups, truncated := limitAlertGroups(alert.Groups, 40)
	for _, g := range groups {
		for i := 0; i < len(g.Codes); i++ {
			t := ""
			if i == 0 {
				t = g.Time
			}
			msg := ""
			if i < len(g.Msgs) {
				msg = g.Msgs[i]
			}
			trace := ""
			if i < len(g.Traces) {
				trace = g.Traces[i]
			}
			rows = append(rows, [][]sandata.Cell{{{Text: t}, {Text: g.Codes[i], Red: true}, {Text: msg}, {Text: trace}}}...)
		}
	}
	if len(rows) == 1 {
		// 空数据集：补占位行，避免渲染成孤零零的表头
		rows = append(rows, []sandata.Cell{{}, {Text: "—"}, {Text: "本期无 ORA 错误记录"}, {}})
	}
	frag := docx.TableXML(rows, 0, false)
	if truncated {
		note := `<w:p><w:pPr><w:spacing w:before="20" w:after="0"/></w:pPr><w:r><w:rPr><w:sz w:val="14"/><w:szCs w:val="14"/><w:color w:val="808080"/></w:rPr><w:t xml:space="preserve">注：告警较多，表内按节点保留近期告警，共最多 40 组；全部错误统计见下方结论。</w:t></w:r></w:p>`
		frag = append(frag, note...)
	}
	return frag
}

func limitAlertGroups(groups []indexhtml.AlertGroup, maxGroups int) ([]indexhtml.AlertGroup, bool) {
	if maxGroups <= 0 || len(groups) <= maxGroups {
		return groups, false
	}
	sourceOf := func(g indexhtml.AlertGroup) string {
		if fields := strings.Fields(g.Time); len(fields) > 0 && strings.HasPrefix(fields[0], "节点") {
			return fields[0]
		}
		return ""
	}
	var sources []string
	seenSources := map[string]bool{}
	for _, group := range groups {
		source := sourceOf(group)
		if source != "" && !seenSources[source] {
			seenSources[source] = true
			sources = append(sources, source)
		}
	}
	if len(sources) < 2 {
		return groups[len(groups)-maxGroups:], true
	}

	selected := make([]bool, len(groups))
	quota := maxGroups / len(sources)
	selectedCount := 0
	for _, source := range sources {
		taken := 0
		for i := len(groups) - 1; i >= 0 && taken < quota; i-- {
			if sourceOf(groups[i]) == source {
				selected[i] = true
				taken++
				selectedCount++
			}
		}
	}
	for i := len(groups) - 1; i >= 0 && selectedCount < maxGroups; i-- {
		if !selected[i] {
			selected[i] = true
			selectedCount++
		}
	}
	out := make([]indexhtml.AlertGroup, 0, selectedCount)
	for i, group := range groups {
		if selected[i] {
			out = append(out, group)
		}
	}
	return out, true
}

func mergeAlertStats(dst, src *alertlog.ORAStats) {
	if src == nil {
		return
	}
	dst.Count += src.Count
	if dst.Codes == nil {
		dst.Codes = map[string]int{}
	}
	for code, count := range src.Codes {
		dst.Codes[code] += count
	}
	if dst.First == "" || src.First != "" && src.First < dst.First {
		dst.First = src.First
	}
	if src.Last > dst.Last {
		dst.Last = src.Last
	}
	dst.Events = append(dst.Events, src.Events...)
	sort.SliceStable(dst.Events, func(i, j int) bool {
		if dst.Events[i].Time == dst.Events[j].Time {
			return dst.Events[i].Source < dst.Events[j].Source
		}
		return dst.Events[i].Time < dst.Events[j].Time
	})
}

func alertInfoFromLog(st *alertlog.ORAStats) *indexhtml.AlertInfo {
	info := &indexhtml.AlertInfo{Codes: map[string]int{}}
	if st == nil {
		return info
	}
	for _, event := range st.Events {
		displayTime := event.Time
		if event.Source != "" {
			if displayTime != "" {
				displayTime = event.Source + " " + displayTime
			} else {
				displayTime = event.Source
			}
		}
		if len(info.Groups) == 0 || info.Groups[len(info.Groups)-1].Time != displayTime {
			info.Groups = append(info.Groups, indexhtml.AlertGroup{Time: displayTime})
		}
		group := &info.Groups[len(info.Groups)-1]
		group.Codes = append(group.Codes, event.Code)
		group.Msgs = append(group.Msgs, event.Message)
		group.Traces = append(group.Traces, event.Trace)
		info.Codes[event.Code]++
	}
	info.TotalGroups = len(info.Groups)
	if len(info.Groups) > 0 {
		info.Latest = info.Groups[len(info.Groups)-1].Time
	}
	return info
}

func awrTable(rep *sandata.Report, head *awr.Head) []byte {
	if head == nil {
		cell := func(s string) sandata.Cell { return sandata.Cell{Text: s} }
		return docx.TableXML([][]sandata.Cell{
			{cell("数据库"), cell("版本")},
			{cell(rep.DBName), cell(rep.DBVersion)},
		}, 0, false)
	}

	var frag []byte
	instance := strings.TrimSpace(head.InstanceName)
	if head.InstanceID != "" {
		if instance != "" {
			instance = "实例 " + head.InstanceID + " · " + instance
		} else {
			instance = "实例 " + head.InstanceID
		}
	}
	if instance == "" {
		instance = "实例"
	}
	dbName := awrColumnValue(head.Info, "DB Name")
	if dbName == "" {
		dbName = rep.DBName
	}
	host := awrColumnValue(head.Info, "Host Name")
	begin := awrRowValues(head.Info, "Begin Snap")
	end := awrRowValues(head.Info, "End Snap")
	elapsed := awrRowValue(head.Info, "Elapsed")
	dbTime := awrRowValue(head.Info, "DB Time")
	snapshot := strings.TrimSpace(strings.Join([]string{snapText(begin), snapText(end)}, " → "))
	if snapshot == "→" || snapshot == "" {
		snapshot = head.PickTime
	}
	overview := [][]sandata.Cell{
		{{Text: "实例 / 数据库"}, {Text: "主机"}, {Text: "快照区间"}, {Text: "Elapsed / DB Time"}},
		{{Text: instance + " / " + dbName}, {Text: host}, {Text: snapshot}, {Text: elapsed + " / " + dbTime}},
	}
	frag = append(frag, docx.TableXMLSized(overview, 0, false, 14)...)

	loadNames := []struct{ source, display string }{
		{"DB Time(s)", "DB Time（秒）"},
		{"DB CPU(s)", "DB CPU（秒）"},
		{"Redo size (bytes)", "Redo 量（字节）"},
		{"Logical read (blocks)", "逻辑读（块）"},
		{"Physical read (blocks)", "物理读（块）"},
		{"Read IO requests", "读 I/O 请求"},
		{"Write IO requests", "写 I/O 请求"},
		{"Executes (SQL)", "SQL 执行次数"},
		{"Transactions", "事务数"},
	}
	load := [][]sandata.Cell{{{Text: "核心负载指标"}, {Text: "每秒"}, {Text: "每事务"}}}
	for _, item := range loadNames {
		if row := awrFindRow(head.LoadProfile, item.source); len(row) > 0 {
			load = append(load, []sandata.Cell{{Text: item.display}, cellAt(row, 1), cellAt(row, 2)})
		}
	}
	if len(load) > 1 {
		frag = append(frag, docx.TableXMLSized(load, 0, false, 14)...)
	}

	efficiency := [][]sandata.Cell{{{Text: "实例效率指标"}, {Text: "数值"}, {Text: "实例效率指标"}, {Text: "数值"}}}
	for _, row := range head.Efficiency {
		if len(row) > 0 {
			efficiency = append(efficiency, row)
		}
	}
	if len(efficiency) > 1 {
		frag = append(frag, docx.TableXMLSized(efficiency, 0, false, 14)...)
	}

	if len(head.TopEvents) > 0 {
		top := append([][]sandata.Cell(nil), head.TopEvents...)
		if len(top) > 7 { // 表头 + DB CPU + 前 5 个非 CPU 等待事件
			top = top[:7]
		}
		if len(top[0]) > 0 {
			top[0] = append([]sandata.Cell(nil), top[0]...)
			top[0][0].Text = "Top 等待事件"
		}
		frag = append(frag, docx.TableXMLSized(top, 0, false, 14)...)
	}
	return frag
}

func awrHeadForSlot(heads []*awr.Head, nth int) *awr.Head {
	if len(heads) == 0 {
		return nil
	}
	idx := len(heads) - 1 - nth
	if idx < 0 {
		idx = 0
	}
	return heads[idx]
}

func awrFindRow(rows [][]sandata.Cell, label string) []sandata.Cell {
	want := strings.TrimSuffix(strings.TrimSpace(label), ":")
	for _, row := range rows {
		if len(row) > 0 && strings.EqualFold(strings.TrimSuffix(strings.TrimSpace(row[0].Text), ":"), want) {
			return row
		}
	}
	return nil
}

func awrColumnValue(rows [][]sandata.Cell, header string) string {
	for i, row := range rows {
		for j, c := range row {
			if strings.EqualFold(strings.TrimSpace(c.Text), header) && i+1 < len(rows) && j < len(rows[i+1]) {
				return strings.TrimSpace(rows[i+1][j].Text)
			}
		}
	}
	return ""
}

func awrRowValues(rows [][]sandata.Cell, label string) []string {
	row := awrFindRow(rows, label)
	if len(row) <= 1 {
		return nil
	}
	var values []string
	for _, c := range row[1:] {
		if s := strings.TrimSpace(c.Text); s != "" {
			values = append(values, s)
		}
	}
	return values
}

func awrRowValue(rows [][]sandata.Cell, label string) string {
	values := awrRowValues(rows, label)
	if len(values) == 0 {
		return "—"
	}
	return values[len(values)-1]
}

func snapText(values []string) string {
	if len(values) == 0 {
		return ""
	}
	if len(values) == 1 {
		return values[0]
	}
	return values[0] + " · " + values[1]
}

func cellAt(row []sandata.Cell, i int) sandata.Cell {
	if i >= 0 && i < len(row) {
		return row[i]
	}
	return sandata.Cell{}
}

// imgFrag 把现成 PNG 字节嵌入图位。
func imgFrag(doc *docx.Document, pngBytes []byte) []byte {
	w, h := pngSize(pngBytes)
	cx, cy := docx.PNGSizeEMU(w, h)
	rid := doc.AddImage(pngBytes)
	return docx.ImageXML(rid, cx, cy)
}

func trendFrag(doc *docx.Document, trends map[string]map[string][]chartsdata.Point, metric string) ([]byte, bool) {
	series := trends[metric]
	if len(series) == 0 {
		return nil, false
	}
	png, err := chart.TrendPNG(series, metric)
	if err != nil {
		return nil, false
	}
	w, h := pngSize(png)
	cx, cy := docx.PNGSizeEMU(w, h)
	rid := doc.AddImage(png)
	return docx.ImageXML(rid, cx, cy), true
}

func topWaitsFrag(doc *docx.Document, days []chartsdata.DayWaits) ([]byte, bool) {
	if len(days) == 0 {
		return nil, false
	}
	png, names, err := chart.TopWaitsAbsPNG(days, 62) // 全量窗口（手工版从首日起完整显示）
	if err != nil {
		return nil, false
	}
	w, h := pngSize(png)
	cx, cy := docx.PNGSizeEMU(w, h)
	rid := doc.AddImage(png)
	// 图例表置于图上方作为图题（图内无标题防重叠）
	var frag []byte
	if len(names) > 0 {
		parts := make([]string, 0, len(names))
		for i, n := range names {
			parts = append(parts, fmt.Sprintf("%d:%s", i+1, n))
		}
		legend := fmt.Sprintf("Top Waits Trendline (Wait Time: s, Summary by Day, 最近22天)　色块自下而上对应： %s", strings.Join(parts, "　"))
		frag = docx.TableXML([][]sandata.Cell{{{Text: legend}}}, 0, false)
	}
	frag = append(frag, docx.ImageXML(rid, cx, cy)...)
	return frag, true
}

var pngHdr = []byte{0x89, 'P', 'N', 'G'}

func pngSize(data []byte) (w, h int) {
	if len(data) < 24 || string(data[:4]) != string(pngHdr) {
		return 1500, 600
	}
	w = int(data[16])<<24 | int(data[17])<<16 | int(data[18])<<8 | int(data[19])
	h = int(data[20])<<24 | int(data[21])<<16 | int(data[22])<<8 | int(data[23])
	return
}

// filterTailRows 过滤表尾汇总行（Grand Total / Total 开头）。
func filterTailRows(rows [][]sandata.Cell) [][]sandata.Cell {
	var out [][]sandata.Cell
	for _, r := range rows {
		if len(r) == 0 {
			continue
		}
		low := strings.ToLower(r[0].Text)
		if strings.HasPrefix(low, "grand") || strings.HasPrefix(low, "total") {
			continue
		}
		out = append(out, r)
	}
	return out
}

// propsTitle 文档元数据标题：客户名 + 通用名（客户为空则只通用名）。
func propsTitle(proj docx.ProjectInfo) string {
	if proj.Client != "" {
		return proj.Client + "数据库巡检报告"
	}
	return "数据库巡检报告"
}

// applySectionNumbers 摘要表"相关章节"编号注入：先按硬编码全名生成，
// 再用模板实际提取的编号映射校正（适配不同编号族的模板）。
func applySectionNumbers(doc *docx.Document, summary *rules.Summary) {
	nums := doc.SectionNumbers()
	if len(nums) == 0 {
		for i := range summary.Rows {
			summary.Rows[i].Section = sectionFullName(summary.Rows[i].Section)
		}
		return
	}
	fullNoRe := regexp.MustCompile(`^\d+(?:\.\d+)+\.(.+)$`)
	for i := range summary.Rows {
		full := sectionFullName(summary.Rows[i].Section)
		// full 形如 "3.1.2.文件系统使用情况"：剥掉整个编号前缀取名称，查映射换真实编号
		if m := fullNoRe.FindStringSubmatch(full); m != nil {
			if n, ok := nums[m[1]]; ok {
				summary.Rows[i].Section = n + "." + m[1]
				continue
			}
		}
		summary.Rows[i].Section = full
	}
}

// sectionFullName 规则名 -> 摘要表"相关章节"全名（编号+标题，与模板章节编号一致）。
func sectionFullName(ruleName string) string {
	switch ruleName {
	case "文件系统":
		return "3.1.2.文件系统使用情况"
	case "切换频率":
		return "3.2.7.日志文件切换频率"
	case "Headroom":
		return "3.2.8.SCN Headroom情况"
	case "告警日志":
		return "3.2.9.数据库告警日志情况"
	case "表空间":
		return "3.3.1.表空间"
	case "无效对象":
		return "3.5.1.无效对象"
	case "备份":
		return "3.6.3.备份集"
	}
	return ruleName
}

// shellSection 规则名 -> 判定壳所在节标题（SlimJudgeShells 定位用，须与模板标题精确一致）。
func shellSection(ruleName string) string {
	switch ruleName {
	case "文件系统":
		return "文件系统使用情况"
	case "切换频率":
		return "日志文件切换频率"
	case "Headroom":
		return "SCN Headroom情况"
	case "告警日志":
		return "数据库告警日志情况"
	case "表空间":
		return "表空间"
	case "无效对象":
		return "无效对象"
	case "备份":
		return "备份集"
	}
	return ""
}

// sectionKeyword 规则名转节标题关键词（用于定位分析行插入点）。
func sectionKeyword(ruleName string) string {
	switch ruleName {
	case "文件系统":
		return "文件系统使用情况"
	case "切换频率":
		return "日志文件切换频率"
	case "Headroom":
		return "SCN Headroom"
	case "告警日志":
		return "数据库告警日志情况"
	case "表空间":
		return "表空间"
	case "无效对象":
		return "无效对象"
	case "备份":
		return "数据库备份"
	}
	return ruleName
}

// notAutoJudgedCats 无自动判定规则的 1-1 类目——结论印"未自动判定"（未检查不背书"正常"）。
// 回滚段/数据库性能已有规则，此集合现仅作机制保留（空集）。
func notAutoJudgedCats() map[string]bool {
	return nil
}

// categoryIssues 规则结果 -> 1-1 类目问题映射。
func categoryIssues(results []rules.NamedResult) map[string][]string {
	m := map[string][]string{
		"硬件类型系统配置信息": {}, "实例和数据库信息": {}, "数据库空间": {},
		"回滚段信息": {}, "对象信息": {}, "数据库备份": {}, "数据库性能": {},
	}
	for _, item := range results {
		if item.R.Status != "异常" {
			continue
		}
		cat := ""
		switch item.Name {
		case "文件系统":
			cat = "硬件类型系统配置信息"
		case "Headroom", "告警日志", "切换频率":
			cat = "实例和数据库信息"
		case "表空间":
			cat = "数据库空间"
		case "无效对象":
			cat = "对象信息"
		case "备份":
			cat = "数据库备份"
		case "回滚段":
			cat = "回滚段信息"
		case "数据库性能":
			cat = "数据库性能"
		}
		if cat != "" {
			m[cat] = append(m[cat], item.R.Desc)
		}
	}
	return m
}

// paramTableFull 初始化参数全量表：跳过 NLS 冒名表，选含 Instance Name 列头的真表，
// 不限行数（用户要求显示全）。
func paramTableFull(rep *sandata.Report) ([]byte, bool) {
	tbls := rep.Sections["initialization_parameters"]
	for _, rows := range tbls {
		if len(rows) == 0 {
			continue
		}
		head := ""
		for _, c := range rows[0] {
			head += c.Text + " "
		}
		if strings.Contains(head, "Instance Name") {
			return docx.TableXML(rows, 0, false), true
		}
	}
	return nil, false
}
