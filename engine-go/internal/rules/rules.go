// Package rules 判定规则引擎与汇总。
// Criterion 字段是"判定标准"文案——拼进报告分析行，让读者看懂口径。
package rules

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"

	"dbreporttool/internal/awr"
	"dbreporttool/internal/osreport"
	"dbreporttool/internal/sandata"
)

const (
	DFUsePct             = 85
	TablespaceMaxFreePct = 20
	SCNHeadroomMin       = 0
	RedoHourMin          = 1
	RedoHourMax          = 60
	RMANFreshDays        = 30
	HealthCriticalW      = 8
	HealthWarningW       = 3
)

// Result 判定结果。
type Result struct {
	Status    string // 正常 / 异常 / 无
	Level     string // 高 / 中 / 低
	Desc      string
	Advice    string
	Criterion string // 判定标准（写进报告）
}

// ---- 各规则 ----

func RuleTablespaces(rep *sandata.Report) Result {
	crit := fmt.Sprintf("表空间 Max Free%% ≥ %d%% 为正常", TablespaceMaxFreePct)
	rows := rep.Rows("tablespaces", 0)
	maxFreeIdx := -1
	if len(rows) > 0 {
		for i, c := range rows[0] {
			if strings.EqualFold(strings.ReplaceAll(strings.TrimSpace(c.Text), " ", ""), "MaxFree%") {
				maxFreeIdx = i
				break
			}
		}
	}
	var flagged []string
	for _, r := range rows[min(1, len(rows)):] {
		if len(r) < 9 {
			continue
		}
		idx := maxFreeIdx
		if idx < 0 || idx >= len(r) {
			idx = len(r) - 1
		}
		maxFree := r[idx]
		if mf, ok := toF(maxFree.Text); (ok && mf < TablespaceMaxFreePct) || maxFree.Red {
			name := r[0].Text
			if len(r) > 1 && r[1].Text != "" && r[1].Text != name {
				name += "." + r[1].Text
			}
			flagged = append(flagged, fmt.Sprintf("%s(%s%%)", name, maxFree.Text))
		}
	}
	if len(flagged) > 0 {
		names := strings.Join(flagged[:min(8, len(flagged))], "、")
		if len(flagged) > 8 {
			names += "等"
		}
		return Result{"异常", "中",
			fmt.Sprintf("表空间 %s Max Free%% 低于%d%%", names, TablespaceMaxFreePct),
			fmt.Sprintf("建议扩展 %s 表空间", names), crit}
	}
	return Result{"正常", "", "表空间可扩展使用率正常", "", crit}
}

func RuleSCN(rep *sandata.Report) Result {
	crit := "SCN Headroom > 0 为正常"
	hr, ok := toF(rep.SCN.Headroom)
	if rep.SCN.Time == "" || !ok {
		return Result{"无", "", "未采集到SCN数据", "", crit}
	}
	if hr <= SCNHeadroomMin {
		return Result{"异常", "中",
			fmt.Sprintf("SCN Headroom=%s（%s），SCN增长率超过推荐速率", rep.SCN.Headroom, rep.SCN.Time),
			"关注SCN增长率，检查DBLink传播及大事务SCN消耗", crit}
	}
	return Result{"正常", "", fmt.Sprintf("SCN Headroom=%s，正常", rep.SCN.Headroom), "", crit}
}

var htmlTagRe = regexp.MustCompile(`</?\w+>`)

func RuleInvalidObjects(rep *sandata.Report) Result {
	crit := "对象状态为 INVALID 即异常"
	rows := rep.Rows("invalid_objects", 0)
	owners := map[string]int{}
	n := 0
	for _, r := range rows[min(1, len(rows)):] {
		if len(r) == 0 || r[0].Text == "" {
			continue
		}
		low := strings.ToLower(r[0].Text)
		if strings.HasPrefix(low, "owner") || strings.HasPrefix(low, "total") || strings.HasPrefix(low, "grand") {
			continue
		}
		name := strings.TrimSpace(htmlTagRe.ReplaceAllString(r[0].Text, ""))
		if name == "" || !hasAlnum(name) {
			continue
		}
		n++
		owners[name]++
	}
	if n == 0 {
		return Result{"正常", "", "数据库中不存在无效对象", "", crit}
	}
	top := topN(owners, 3)
	level := "中"
	if n >= 500 {
		level = "低"
	}
	return Result{"异常", level,
		fmt.Sprintf("存在%d个无效对象，集中在%s等", n, top),
		"建议重新编译失效的视图及存储过程", crit}
}

var rmanTimeRe = regexp.MustCompile(`(\d{4}-\d{2}-\d{2}) \d{2}:\d{2}:\d{2}`)

func RuleRMAN(rep *sandata.Report, ref time.Time) Result {
	crit := fmt.Sprintf("距最近备份集 ≤ %d 天为正常", RMANFreshDays)
	rows := rep.Rows("rman_backup_sets", 0)
	latest := ""
	for _, r := range rows[min(1, len(rows)):] {
		for _, c := range r {
			if m := rmanTimeRe.FindStringSubmatch(c.Text); m != nil && c.Text > latest {
				latest = m[1]
			}
		}
	}
	if latest == "" {
		return Result{"异常", "高", "控制文件中无备份集记录", "需人工核实备份体系", crit}
	}
	d, err := time.Parse("2006-01-02", latest)
	if err != nil {
		return Result{"无", "", "备份时间解析失败", "", crit}
	}
	age := int(ref.Sub(d).Hours() / 24)
	if age > RMANFreshDays {
		return Result{"异常", "高",
			fmt.Sprintf("最近一次备份集 %s（距今%d天），超过%d天无新备份", latest, age, RMANFreshDays),
			"核实备份链是否正常（是否存在其他备份通道）", crit}
	}
	return Result{"正常", "", fmt.Sprintf("备份正常，最近备份集 %s", latest), "", crit}
}

func RuleDF(os1, os2 osreport.Sections) Result {
	crit := fmt.Sprintf("文件系统使用率 < %d%% 为正常", DFUsePct)
	var bad []string
	for node, secs := range map[string]osreport.Sections{"节点一": os1, "节点二": os2} {
		if secs == nil {
			continue
		}
		for _, b := range secs.DFBad(DFUsePct) {
			bad = append(bad, fmt.Sprintf("%s %s(%s%%)", node, b["mount"], b["use"]))
		}
	}
	if len(bad) > 0 {
		badList := strings.Join(bad[:min(6, len(bad))], "、")
		if len(bad) > 6 {
			badList += "等"
		}
		return Result{"异常", "中",
			"文件系统使用率超阈值：" + badList,
			"尽快清理空间或扩容", crit}
	}
	return Result{"正常", "", "文件系统使用率正常", "", crit}
}

func RuleRedoSwitch(rep *sandata.Report) Result {
	crit := fmt.Sprintf("日志切换每小时 %d~%d 次为正常", RedoHourMin, RedoHourMax)
	sw := rep.Switches
	if sw.Total == "" {
		return Result{"无", "", "未采集到切换数据", "", crit}
	}
	total, _ := toF(sw.Total)
	days := float64(len(sw.Rows))
	if days == 0 {
		days = 30
	}
	perHour := total / days / 24
	if perHour < RedoHourMin {
		return Result{"正常", "", fmt.Sprintf("日志切换日均%s次（负载轻），正常", sw.Average), "", crit}
	}
	if perHour > RedoHourMax {
		return Result{"异常", "中",
			fmt.Sprintf("日志切换日均%s次（约%.0f次/小时），偏高", sw.Average, perHour),
			"建议增大redo log尺寸", crit}
	}
	return Result{"正常", "", fmt.Sprintf("日志切换日均%s次，正常", sw.Average), "", crit}
}

var companionCodes = map[string]bool{"ORA-06512": true}
var highCodes = map[string]bool{"ORA-16038": true, "ORA-01653": true, "ORA-01652": true, "ORA-00245": true}

// oraMeaning 常见 ORA 码的语义与针对性建议（码 -> {中文解释, 建议}）。
var oraMeaning = map[string][2]string{
	"ORA-12012": {"定时任务执行失败", "检查 dba_jobs 中 failures>0/broken 的任务并修复"},
	"ORA-01426": {"数值溢出", "定位触发溢出的任务/SQL 计算并修正"},
	"ORA-16014": {"归档日志写入失败", "检查归档目录空间与 V$ARCHIVE_DEST 状态，必要时清理归档"},
	"ORA-16038": {"联机日志写入失败", "结合伴随错误检查日志组/归档目的地状态"},
	"ORA-00312": {"联机日志文件访问", "结合伴随错误（如 ORA-16xxx）定位日志/归档问题"},
	"ORA-01653": {"表空间扩展失败", "为对应表空间扩容或增加数据文件"},
	"ORA-01652": {"临时段扩展失败", "扩容临时表空间"},
	"ORA-00245": {"控制文件备份失败", "检查 RMAN 控制文件自动备份配置"},
	"ORA-01555": {"快照过旧", "评估加大 undo_retention 或 UNDO 表空间"},
	"ORA-00600": {"内部错误", "按第一个参数查 MOS 对应 notes"},
	"ORA-07445": {"主机异常终止进程", "按信号码查 MOS 并检查告警伴随 trace"},
}

func RuleAlert(codes map[string]int, latest string) Result {
	crit := "告警日志无 ORA 错误为正常"
	filtered := map[string]int{}
	total := 0
	for c, n := range codes {
		if !companionCodes[c] {
			filtered[c] = n
			total += n
		}
	}
	if len(filtered) == 0 {
		return Result{"正常", "", "本期无ORA错误", "", crit}
	}
	// top 码带语义解释
	type kv struct {
		k string
		v int
	}
	var arr []kv
	for k, v := range filtered {
		arr = append(arr, kv{k, v})
	}
	for i := 0; i < len(arr); i++ {
		for j := i + 1; j < len(arr); j++ {
			if arr[j].v > arr[i].v {
				arr[i], arr[j] = arr[j], arr[i]
			}
		}
	}
	n := len(arr)
	if n > 4 {
		n = 4
	}
	var parts []string
	var advices []string
	seen := map[string]bool{}
	for _, e := range arr[:n] {
		p := fmt.Sprintf("%s(%d次", e.k, e.v)
		if m, ok := oraMeaning[e.k]; ok {
			p += "，" + m[0]
		}
		p += ")"
		parts = append(parts, p)
		if m, ok := oraMeaning[e.k]; ok && !seen[m[1]] {
			seen[m[1]] = true
			advices = append(advices, m[1])
		}
	}
	top := strings.Join(parts, "、")
	if len(arr) > 4 {
		top += "等"
	}
	last := ""
	if latest != "" {
		last = "，最近 " + latest
	}
	level := "中"
	for c := range filtered {
		if highCodes[c] {
			level = "高"
		}
	}
	// 建议：针对性建议（去重，最多3条）+ 兜底
	advice := ""
	if len(advices) > 3 {
		advices = advices[:3]
	}
	if len(advices) > 0 {
		advice = strings.Join(advices, "；")
	} else {
		advice = "排查错误产生原因并处理"
	}
	return Result{"异常", level,
		fmt.Sprintf("存在ORA错误%d种共%d次：%s%s", len(filtered), total, top, last),
		advice, crit}
}

// RuleUndo 回滚段判定：undo 段争用 Wait Ratio 超阈值即异常。
// 模板口径"Waits数量较高 / Wait Ratio较高"；参考常见实践取 5%。
func RuleUndo(rep *sandata.Report) Result {
	crit := "UNDO 段 Wait Ratio < 5% 为正常"
	rows := rep.Rows("undo_segment_contention", 1) // Wait statistics 表（0 为 V$ROLLSTAT）
	worst, worstVal := "", 0.0
	for _, r := range rows[min(1, len(rows)):] {
		if len(r) < 2 {
			continue
		}
		name := strings.TrimSpace(htmlTagRe.ReplaceAllString(r[0].Text, ""))
		if name == "" || !hasAlnum(name) {
			continue
		}
		if v, ok := parsePct(r[len(r)-1].Text); ok && v > worstVal {
			worstVal, worst = v, name
		}
	}
	if worst != "" && worstVal >= 5 {
		return Result{"异常", "中",
			fmt.Sprintf("回滚段争用 %s Wait Ratio %.2f%%（阈值<5%%）", worst, worstVal),
			"评估 UNDO 表空间与 undo_retention 配置，结合 TopSQL 优化高消耗事务", crit}
	}
	return Result{"正常", "", "回滚段争用 Wait Ratio 低于 5%", "", crit}
}

// RulePerf 数据库性能判定：TOP 等待事件（空闲主导为正常，显著非空闲等待提示）。
// 模板口径"占比最高的等待事件是空闲等待事件为正常"。
func RulePerf(heads []*awr.Head) Result {
	crit := "占比最高的等待事件为空闲等待（Idle）类为正常"
	type ev struct {
		name, class string
		pct         float64
	}
	var tops []ev
	for _, h := range heads {
		for i, r := range h.TopEvents {
			if i == 0 || len(r) < 6 { // 表头行跳过；列：Event/Waits/Time/Avg/%DBtime/Class
				continue
			}
			name := strings.TrimSpace(r[0].Text)
			if name == "" || name == "Event" {
				continue
			}
			class := strings.TrimSpace(r[len(r)-1].Text)
			pct, _ := parsePct(r[len(r)-2].Text)
			tops = append(tops, ev{name, class, pct})
		}
	}
	if len(tops) == 0 {
		return Result{"无", "", "未采集到 AWR 等待事件数据", "", crit}
	}
	var topIdle, topBusy *ev
	for i := range tops {
		e := &tops[i]
		cls := strings.ToLower(e.class)
		isIdle := cls == "idle" || cls == "network" || strings.Contains(cls, "idle")
		if isIdle {
			if topIdle == nil || e.pct > topIdle.pct {
				topIdle = e
			}
		} else if e.name != "DB CPU" { // CPU 不算等待事件
			if topBusy == nil || e.pct > topBusy.pct {
				topBusy = e
			}
		}
	}
	if topBusy != nil && topBusy.pct >= 20 {
		return Result{"异常", "中",
			fmt.Sprintf("最高非空闲等待 %s 占 DB time %.1f%%（等待类别：%s）", topBusy.name, topBusy.pct, waitClassZh(topBusy.class)),
			"结合 TopSQL 与该等待类别排查根因（I/O/锁/配置）", crit}
	}
	if topIdle != nil {
		return Result{"正常", "", fmt.Sprintf("等待以空闲事件为主（%s）", topIdle.name), "", crit}
	}
	return Result{"正常", "", "无显著非空闲等待事件", "", crit}
}

// waitClassZh 等待类别英文转中文（客户可读）。
var waitClassZhMap = map[string]string{
	"Commit": "提交", "User I/O": "用户I/O", "System I/O": "系统I/O",
	"Concurrency": "并发争用", "Configuration": "配置", "Application": "应用",
	"Cluster": "集群", "Other": "其他", "Network": "网络", "Queueing": "排队",
	"Scheduler": "调度", "Administrative": "管理操作", "Idle": "空闲",
}

func waitClassZh(cls string) string {
	if zh, ok := waitClassZhMap[cls]; ok {
		return cls + "，" + zh
	}
	return cls
}

func parsePct(s string) (float64, bool) {
	s = strings.TrimSpace(strings.ReplaceAll(s, ",", ""))
	if s == "" || s == "&#160;" || s == " " {
		return 0, false
	}
	return toF(s)
}

// ---- 汇总 ----

type SummaryRow struct {
	Seq, Desc, Section, Level string
}

type Summary struct {
	Rows          []SummaryRow
	Issues        []map[string]string
	HealthScore   int
	CriticalCount int
	WarningCount  int
}

type NamedResult struct {
	Name string
	R    Result
}

func Build(results []NamedResult) Summary {
	var s Summary
	for _, item := range results {
		if item.R.Status != "异常" {
			continue
		}
		sec := strings.Fields(item.Name)
		secNo := item.Name
		if len(sec) > 1 {
			secNo = sec[len(sec)-1]
		}
		row := SummaryRow{
			Seq:     fmt.Sprintf("%d", len(s.Rows)+1),
			Desc:    item.R.Desc,
			Section: secNo,
			Level:   item.R.Level,
		}
		if row.Level == "" {
			row.Level = "中"
		}
		s.Rows = append(s.Rows, row)
		sev := "warning"
		if row.Level == "高" {
			sev = "critical"
			s.CriticalCount++
		} else {
			s.WarningCount++
		}
		s.Issues = append(s.Issues, map[string]string{
			"section": secNo, "severity": sev, "level": row.Level,
			"desc": item.R.Desc, "advice": item.R.Advice, "criterion": item.R.Criterion,
		})
	}
	s.HealthScore = 100 - HealthCriticalW*s.CriticalCount - HealthWarningW*s.WarningCount
	if s.HealthScore < 0 {
		s.HealthScore = 0
	}
	return s
}

func topN(m map[string]int, n int) string {
	type kv struct {
		k string
		v int
	}
	var arr []kv
	for k, v := range m {
		arr = append(arr, kv{k, v})
	}
	for i := 0; i < len(arr); i++ {
		for j := i + 1; j < len(arr); j++ {
			if arr[j].v > arr[i].v {
				arr[i], arr[j] = arr[j], arr[i]
			}
		}
	}
	var parts []string
	for i := 0; i < len(arr) && i < n; i++ {
		parts = append(parts, fmt.Sprintf("%s(%d次)", arr[i].k, arr[i].v))
	}
	return strings.Join(parts, "、")
}

func hasAlnum(s string) bool {
	for _, c := range s {
		if (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9') || c > 127 {
			return true
		}
	}
	return false
}

func min(a, b int) int {
	if a < b {
		return a
	}
	return b
}

func toF(s string) (float64, bool) {
	v, err := strconv.ParseFloat(strings.ReplaceAll(strings.TrimSpace(s), ",", ""), 64)
	return v, err == nil
}
