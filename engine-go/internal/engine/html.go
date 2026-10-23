package engine

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"dbreporttool/internal/docx"
	"dbreporttool/internal/htmlreport"
	"dbreporttool/internal/sandata"
)

const (
	htmlRowsPerTable    = 31
	htmlTablesPerSlot   = 3
	htmlSectionsPerSlot = 3
)

// GenerateHTMLReport generates a Word report from a standalone non-Oracle HTML report.
func GenerateHTMLReport(htmlPath, dbType, template, output, reportDate string, emit Progress, proj docx.ProjectInfo) map[string]interface{} {
	fail := func(err error) map[string]interface{} {
		return map[string]interface{}{"success": false, "error": err.Error()}
	}
	emit("parse-html", 15)
	report, err := htmlreport.Parse(htmlPath)
	if err != nil {
		return fail(err)
	}
	if dbType != "" && !strings.EqualFold(dbType, report.DBType) {
		return fail(fmt.Errorf("HTML数据库类型为 %s，与扫描结果 %s 不一致", report.DBType, dbType))
	}
	if reportDate == "" {
		reportDate = report.ReportDate
	}

	emit("render", 55)
	var document *docx.Document
	if kind, builtin := docx.IsBuiltinTemplate(template); builtin {
		expected := htmlBuiltinKind(report.DBType)
		if expected == "" || kind != expected {
			return fail(fmt.Errorf("%s HTML不能使用模板 %s", report.DBType, template))
		}
		document, err = docx.OpenBlank(kind)
	} else {
		document, err = docx.Open(template)
	}
	if err != nil {
		return fail(err)
	}

	document.RemoveTemplateMetricTables("Connection Report", "LSN Report", "Transaction ID Report")
	document.RemoveSCNValueParas()
	document.UpdateReportDate(reportDate)
	proj.ReportDate = reportDate
	projectApplied := document.ApplyProjectInfo(proj)

	slots := document.CollectSlots()
	routed := 0
	missing := 0
	shellFill := map[string]docx.JudgeFill{}
	for i := len(slots) - 1; i >= 0; i-- {
		slot := slots[i]
		fragment, hasData := renderHTMLSlot(report, slot.Section)
		document.InsertIntoSlot(slot, fragment)
		if hasData {
			routed++
			shellFill[slot.Section] = docx.JudgeFill{
				Status: "已采集",
				Desc:   "数据已从原始HTML巡检报告提取",
				Advice: "无",
			}
		} else {
			missing++
			shellFill[slot.Section] = docx.JudgeFill{
				Status: "未提供",
				Desc:   "原始HTML巡检报告未提供该检查项",
				Advice: "建议结合实际环境补充核查",
			}
		}
	}
	document.SlimJudgeShells(shellFill)
	document.ResetSummary()
	document.StripOrphanMedia()
	document.ReplaceFill("4F81BD", "0066CC")
	document.AlignTemplateTables()
	document.AdjustSummaryTable()
	document.CleanProps(propsTitle(proj))

	emit("save", 90)
	if err := os.MkdirAll(filepath.Dir(output), 0o755); err != nil {
		return fail(err)
	}
	savedTo, err := saveReport(document, output)
	if err != nil {
		return fail(err)
	}
	emit("done", 100)
	return map[string]interface{}{
		"success": true,
		"output":  savedTo,
		"db_info": map[string]interface{}{
			"dbname":    report.DatabaseName,
			"version":   report.Version,
			"instances": 1,
			"type":      report.DBType,
		},
		"health":         100,
		"critical":       0,
		"warning":        0,
		"issues":         []map[string]string{},
		"routed":         routed,
		"totalSlots":     len(slots),
		"missingSlots":   missing,
		"sourceSections": len(report.Sections),
		"projectApplied": projectApplied,
	}
}

func renderHTMLSlot(report *htmlreport.Report, templateSection string) ([]byte, bool) {
	keywords := htmlSectionRoute(report.DBType, templateSection)
	sections := report.Find(keywords...)
	if len(sections) == 0 {
		return docx.ParagraphXML("原始HTML巡检报告未提供此项独立数据。", false, "666666", 16), false
	}
	if len(sections) > htmlSectionsPerSlot {
		sections = sections[:htmlSectionsPerSlot]
	}
	var fragment []byte
	tableCount := 0
	for _, section := range sections {
		if tableCount >= htmlTablesPerSlot {
			break
		}
		fragment = append(fragment, docx.ParagraphXML(section.Title, true, "336699", 18)...)
		for _, rows := range section.Tables {
			if tableCount >= htmlTablesPerSlot {
				break
			}
			rows = compactHTMLRows(rows)
			if len(rows) == 0 {
				continue
			}
			fontSize := 16
			if maxColumns(rows) > 8 {
				fontSize = 10
			} else if maxColumns(rows) > 5 {
				fontSize = 12
			}
			fragment = append(fragment, docx.TableXMLSized(rows, htmlRowsPerTable, false, fontSize)...)
			if len(rows) > htmlRowsPerTable {
				note := fmt.Sprintf("原始HTML共 %d 行，Word中展示前 %d 行。", len(rows), htmlRowsPerTable)
				fragment = append(fragment, docx.ParagraphXML(note, false, "666666", 14)...)
			}
			tableCount++
		}
	}
	if tableCount == 0 {
		return docx.ParagraphXML("该章节存在，但没有可写入的表格数据。", false, "666666", 16), false
	}
	return fragment, true
}

func compactHTMLRows(rows [][]sandata.Cell) [][]sandata.Cell {
	var out [][]sandata.Cell
	for _, row := range rows {
		nonempty := false
		for _, cell := range row {
			if strings.TrimSpace(cell.Text) != "" {
				nonempty = true
				break
			}
		}
		if nonempty {
			out = append(out, row)
		}
	}
	return out
}

func maxColumns(rows [][]sandata.Cell) int {
	max := 0
	for _, row := range rows {
		if len(row) > max {
			max = len(row)
		}
	}
	return max
}

func htmlBuiltinKind(dbType string) string {
	switch dbType {
	case "MySQL":
		return "mysql"
	case "DM8":
		return "dm8"
	case "KingbaseES":
		return "kingbasees"
	case "PostgreSQL":
		return "postgresql"
	default:
		return ""
	}
}

func htmlSectionRoute(dbType, section string) []string {
	routes := htmlRoutes[dbType]
	if keywords, ok := routes[section]; ok {
		return keywords
	}
	return []string{section}
}

var htmlRoutes = map[string]map[string][]string{
	"MySQL": {
		"系统配置信息":          {"db_base_info"},
		"文件系统使用情况":        {"db_status"},
		"主机名解析":           {"db_base_info"},
		"用户信息":            {"ALL_USES"},
		"组信息":             {"ALL_USES"},
		"数据库版本":           {"db_base_info"},
		"运行参数":            {"IMPORTANT_INIT"},
		"语言和字符集":          {"ALL_character_set"},
		"数据库实例运行情况":       {"db_status"},
		"配置文件":            {"IMPORTANT_INIT"},
		"二进制日志":           {"binary_bin_log"},
		"二进制日志切换情况":       {"SLAVE_IMPORTANT_INIT", "binary_bin_log"},
		"数据库告警日志情况":       {"sql_error_worings"},
		"Schema空间":        {"all_db_and_size", "innodb_tablespaces"},
		"数据目录":            {"db_base_info", "all_db_and_size"},
		"事务隔离参数":          {"IMPORTANT_INIT"},
		"锁等待情况":           {"mdl_info", "Innodb_running"},
		"事务统计信息":          {"all_processlist", "db_per_config_stats"},
		"Undo日志空间":        {"Innodb_running"},
		"无效索引":            {"sql_unused_indexes"},
		"系统库对象":           {"all_db_objects"},
		"占用空间对象排名":        {"top10_tb_size"},
		"配置文件备份":          {},
		"备份文件":            {},
		"备份记录":            {},
		"参数配置备份":          {},
		"备份配置":            {},
		"慢SQL与TOP SQL":    {"SQL_run_long_95", "sqL_cost_all", "sqL_exec_count_top10"},
		"TOP等待事件":         {"Innodb_running", "all_processlist"},
		"查询响应时间趋势":        {"SQL_run_long_95", "db_per_config_stats"},
		"Buffer Pool读取趋势": {"db_per_config_stats", "setup_consumers"},
		"磁盘读取趋势":          {"db_per_config_stats", "sql_info_disk_sort"},
	},
	"DM8": {
		"系统配置信息":      {"db_server_info"},
		"文件系统使用情况":    {"db_server_info"},
		"主机名解析":       {"instance_base_info"},
		"用户信息":        {"dba_users_info"},
		"组信息":         {"dba_users_info"},
		"数据库版本":       {"version_info"},
		"初始化参数":       {"dm_ini_info"},
		"语言和字符集":      {"db_other_info"},
		"数据库和实例情况":    {"db_base_info", "instance_base_info"},
		"控制文件":        {"db_other_info"},
		"日志文件":        {"redo_info"},
		"日志文件切换频率":    {"arch_swich_info"},
		"数据库告警日志情况":   {"sql_error_info", "login_error_info"},
		"表空间":         {"ts_info"},
		"数据文件":        {"datafile_info"},
		"回滚保留参数":      {"dm_ini_info"},
		"事务争用":        {"deadlock_history", "lock_info", "wait_info"},
		"事务统计信息":      {"session_info_group", "wait_info"},
		"回滚空间":        {"ts_info"},
		"无效对象":        {"obj_count_info"},
		"系统表空间对象":     {"obj_count_info"},
		"占用空间对象排名":    {"table_size_top10_info", "table_rows_top10_info"},
		"控制文件备份":      {"backup_db_info"},
		"备份片":         {"backup_piece_info"},
		"备份集":         {"backup_base_info", "backup_his_info"},
		"参数文件备份":      {"backup_db_info"},
		"备份配置":        {"backup_search_dirs_info", "backup_running_info"},
		"TOP SQL与AWR": {"sql_long_info", "awr_config_info", "all_awr_info"},
		"TOP等待事件":     {"wait_info"},
		"DB Time趋势":   {"awr_config_info", "session_info_group"},
		"逻辑读趋势":       {"db_cache_info", "bufferpool_info"},
		"物理读趋势":       {"db_server_info", "mem_pool_info"},
	},
	"KingbaseES": {
		"系统配置信息":     {"db_instance_info"},
		"文件系统使用情况":   {"db_instance_info"},
		"主机名解析":      {"db_instance_info"},
		"用户信息":       {"user_and_role"},
		"组信息":        {"user_and_role"},
		"数据库版本":      {"db_instance_info"},
		"运行参数":       {"db_per_config_stats"},
		"语言和字符集":     {"db_base_info"},
		"数据库实例运行情况":  {"db_instance_info", "db_base_info"},
		"配置文件":       {"sys_hba", "sys_config_info"},
		"WAL日志":      {"sys_archive", "master_slave_stats"},
		"WAL切换情况":    {"sys_archive"},
		"数据库告警日志情况":  {"db_stats", "long_transaction_active"},
		"表空间":        {"db_ts_info"},
		"数据目录":       {"db_base_info", "sys_config_info"},
		"事务保留参数":     {"tb_age", "long_transaction_active"},
		"锁等待情况":      {"sys_locks", "all_processlist"},
		"事务统计信息":     {"db_stats", "sys_stat_activity"},
		"事务日志空间":     {"sys_archive"},
		"无效索引":       {"curr_all_object"},
		"系统Schema对象": {"curr_all_object"},
		"占用空间对象排名":   {"db_top_table_info"},
		"配置文件备份":     {},
		"备份片":        {},
		"备份集":        {},
		"参数配置备份":     {},
		"备份配置":       {},
		"TOP SQL报告":  {"sql_total_time", "sql_per_time", "sql_text"},
		"TOP等待事件":    {"all_processlist", "sys_locks"},
		"事务响应时间趋势":   {"db_stats", "sys_stat_bgwriter"},
		"缓存命中趋势":     {"db_stats", "sys_stat_bgwriter"},
		"磁盘读取趋势":     {"sys_stat_bgwriter", "ckpt"},
	},
	"PostgreSQL": {
		"系统配置信息":     {"db_instance_info"},
		"文件系统使用情况":   {"db_instance_info"},
		"主机名解析":      {"db_instance_info"},
		"用户信息":       {"user_and_role"},
		"组信息":        {"user_and_role"},
		"数据库版本":      {"db_instance_info"},
		"运行参数":       {"db_per_config_stats"},
		"语言和字符集":     {"db_base_info"},
		"数据库实例运行情况":  {"db_instance_info", "db_base_info"},
		"配置文件":       {"pg_hba", "pg_config_info"},
		"WAL日志":      {"master_slave_stats", "pg_stat_bgwriter"},
		"WAL切换情况":    {"master_slave_stats"},
		"数据库告警日志情况":  {"pg_stat_db", "long_sql"},
		"表空间":        {"db_ts_info"},
		"数据目录":       {"db_base_info", "pg_config_info"},
		"事务保留参数":     {"db_top_age_info", "pg_stat_activity"},
		"锁等待情况":      {"pg_locks", "all_processlist"},
		"事务统计信息":     {"pg_stat_db", "pg_stat_activity"},
		"事务日志空间":     {"pg_stat_bgwriter"},
		"无效索引":       {"curr_all_object"},
		"系统Schema对象": {"curr_all_object"},
		"占用空间对象排名":   {"db_top_table_info"},
		"配置文件备份":     {},
		"备份片":        {},
		"备份集":        {},
		"参数配置备份":     {},
		"备份配置":       {},
		"TOP SQL报告":  {"long_sql"},
		"TOP等待事件":    {"all_processlist", "pg_locks"},
		"事务响应时间趋势":   {"pg_stat_db", "pg_stat_bgwriter"},
		"缓存命中趋势":     {"pg_cache_hit"},
		"磁盘读取趋势":     {"pg_stat_bgwriter", "pg_stat_db"},
	},
}
