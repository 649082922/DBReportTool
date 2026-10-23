package main

import (
	"fmt"
	"os"
	"path/filepath"

	"dbreporttool/internal/docx"
)

type replacement struct {
	old string
	new string
}

type profile struct {
	kind         string
	title        string
	tool         string
	client       string
	performance  string
	dbUsers      string
	dbGroups     string
	errorText    string
	replacements []replacement
}

func main() {
	base := filepath.Join("internal", "docx", "blank_oracle.docx")
	profiles := []profile{
		{
			kind:        "mysql",
			title:       "MySQL数据库健康检查报告",
			tool:        "MySQL巡检HTML和系统命令进行数据库整体健康信息收集",
			client:      "mysql客户端",
			performance: "Performance Schema和慢查询日志进行数据库性能资料的收集",
			dbUsers:     "mysql用户",
			dbGroups:    "数据库运行用户及所属用户组配置正确",
			errorText:   "没有MySQL ERROR报错",
			replacements: []replacement{
				{"SCN Headroom大于零为正常", "连接数和线程使用率处于合理范围为正常"},
				{"1.日志文件多路复用为正常", "1.二进制日志已启用且保留策略合理"},
				{"2.日志文件尺寸大于默认值为正常", "2.错误日志和慢查询日志配置合理"},
				{"归档开启为正常", "二进制日志按需启用为正常"},
				{"建议升级19c", "建议升级至受支持的MySQL版本"},
				{"日志文件切换频率", "二进制日志切换情况"},
				{"ASM实例告警日志情况", "InnoDB与错误日志情况"},
				{"回滚段保留参数", "事务隔离参数"},
				{"回滚段统计信息", "事务统计信息"},
				{"SCN Headroom情况", "连接与线程情况"},
				{"系统表空间对象", "系统库对象"},
				{"控制文件备份", "配置文件备份"},
				{"参数文件备份", "参数配置备份"},
				{"TOP AWR报告", "慢SQL与TOP SQL"},
				{"数据库和实例情况", "数据库实例运行情况"},
				{"初始化参数", "运行参数"},
				{"回滚段争用", "锁等待情况"},
				{"回滚段空间", "Undo日志空间"},
				{"回滚段信息", "事务与锁信息"},
				{"ASM磁盘组", "存储引擎"},
				{"ASM磁盘", "数据目录"},
				{"SCN Report", "Connection Report"},
				{"SCN Value", "Connections"},
				{"Headroom", "Threads"},
				{"SCN", "连接"},
				{"表空间", "Schema空间"},
				{"数据文件", "数据目录"},
				{"控制文件", "配置文件"},
				{"日志文件", "二进制日志"},
				{"无效对象", "无效索引"},
				{"备份片", "备份文件"},
				{"备份集", "备份记录"},
				{"AWR报告", "性能统计报告"},
				{"DB Time趋势", "查询响应时间趋势"},
				{"逻辑读趋势", "Buffer Pool读取趋势"},
				{"物理读趋势", "磁盘读取趋势"},
			},
		},
		{
			kind:        "dm8",
			title:       "DM8数据库健康检查报告",
			tool:        "达梦巡检HTML和系统命令进行数据库整体健康信息收集",
			client:      "disql客户端",
			performance: "达梦性能视图和AWR信息进行数据库性能资料的收集",
			dbUsers:     "dmdba用户",
			dbGroups:    "dmdba用户及所属用户组配置正确",
			errorText:   "没有达梦数据库错误",
			replacements: []replacement{
				{"SCN Headroom大于零为正常", "LSN安全余量充足为正常"},
				{"建议升级19c", "建议升级至受支持的DM8版本"},
				{"ASM实例告警日志情况", "达梦存储实例告警日志情况"},
				{"SCN Headroom情况", "LSN安全余量情况"},
				{"TOP AWR报告", "TOP SQL与AWR"},
				{"ASM磁盘组", "达梦存储磁盘组"},
				{"ASM磁盘", "达梦存储磁盘"},
				{"SCN Report", "LSN Report"},
				{"SCN Value", "LSN Value"},
				{"Headroom", "安全余量"},
				{"SCN", "LSN"},
				{"回滚段信息", "回滚与事务信息"},
				{"回滚段保留参数", "回滚保留参数"},
				{"回滚段争用", "事务争用"},
				{"回滚段统计信息", "事务统计信息"},
				{"回滚段空间", "回滚空间"},
			},
		},
		{
			kind:        "kingbasees",
			title:       "KingbaseES数据库健康检查报告",
			tool:        "KingbaseES巡检HTML和系统命令进行数据库整体健康信息收集",
			client:      "ksql客户端",
			performance: "KWR和sys_stat_statements进行数据库性能资料的收集",
			dbUsers:     "kingbase用户",
			dbGroups:    "KingbaseES运行用户及所属用户组配置正确",
			errorText:   "没有KingbaseES ERROR报错",
			replacements: []replacement{
				{"SCN Headroom大于零为正常", "事务ID年龄低于告警阈值为正常"},
				{"1.日志文件多路复用为正常", "1.WAL归档或流复制配置合理"},
				{"2.日志文件尺寸大于默认值为正常", "2.WAL保留参数满足恢复需求"},
				{"归档开启为正常", "WAL归档按需启用为正常"},
				{"建议升级19c", "建议升级至受支持的KingbaseES版本"},
				{"日志文件切换频率", "WAL切换情况"},
				{"ASM实例告警日志情况", "流复制与错误日志情况"},
				{"回滚段保留参数", "事务保留参数"},
				{"回滚段统计信息", "事务统计信息"},
				{"SCN Headroom情况", "事务ID年龄情况"},
				{"系统表空间对象", "系统Schema对象"},
				{"控制文件备份", "配置文件备份"},
				{"参数文件备份", "参数配置备份"},
				{"TOP AWR报告", "TOP SQL报告"},
				{"数据库和实例情况", "数据库实例运行情况"},
				{"初始化参数", "运行参数"},
				{"回滚段争用", "锁等待情况"},
				{"回滚段空间", "事务日志空间"},
				{"回滚段信息", "事务与WAL信息"},
				{"ASM磁盘组", "表空间与存储"},
				{"ASM磁盘", "数据目录"},
				{"SCN Report", "Transaction ID Report"},
				{"SCN Value", "Transaction ID"},
				{"Headroom", "剩余年龄"},
				{"SCN", "事务ID"},
				{"数据文件", "数据目录"},
				{"控制文件", "配置文件"},
				{"日志文件", "WAL日志"},
				{"无效对象", "无效索引"},
				{"AWR报告", "KWR性能报告"},
				{"DB Time趋势", "事务响应时间趋势"},
				{"逻辑读趋势", "缓存命中趋势"},
				{"物理读趋势", "磁盘读取趋势"},
			},
		},
		{
			kind:        "postgresql",
			title:       "PostgreSQL数据库健康检查报告",
			tool:        "PostgreSQL巡检HTML和系统命令进行数据库整体健康信息收集",
			client:      "psql客户端",
			performance: "pg_stat_statements和统计视图进行数据库性能资料的收集",
			dbUsers:     "postgres用户",
			dbGroups:    "PostgreSQL运行用户及所属用户组配置正确",
			errorText:   "没有PostgreSQL ERROR报错",
			replacements: []replacement{
				{"SCN Headroom大于零为正常", "事务ID年龄低于告警阈值为正常"},
				{"1.日志文件多路复用为正常", "1.WAL归档或流复制配置合理"},
				{"2.日志文件尺寸大于默认值为正常", "2.WAL保留参数满足恢复需求"},
				{"归档开启为正常", "WAL归档按需启用为正常"},
				{"建议升级19c", "建议升级至受支持的PostgreSQL版本"},
				{"日志文件切换频率", "WAL切换情况"},
				{"ASM实例告警日志情况", "流复制与错误日志情况"},
				{"回滚段保留参数", "事务保留参数"},
				{"回滚段统计信息", "事务统计信息"},
				{"SCN Headroom情况", "事务ID年龄情况"},
				{"系统表空间对象", "系统Schema对象"},
				{"控制文件备份", "配置文件备份"},
				{"参数文件备份", "参数配置备份"},
				{"TOP AWR报告", "TOP SQL报告"},
				{"数据库和实例情况", "数据库实例运行情况"},
				{"初始化参数", "运行参数"},
				{"回滚段争用", "锁等待情况"},
				{"回滚段空间", "事务日志空间"},
				{"回滚段信息", "事务与WAL信息"},
				{"ASM磁盘组", "表空间与存储"},
				{"ASM磁盘", "数据目录"},
				{"SCN Report", "Transaction ID Report"},
				{"SCN Value", "Transaction ID"},
				{"Headroom", "剩余年龄"},
				{"SCN", "事务ID"},
				{"数据文件", "数据目录"},
				{"控制文件", "配置文件"},
				{"日志文件", "WAL日志"},
				{"无效对象", "无效索引"},
				{"AWR报告", "SQL性能报告"},
				{"DB Time趋势", "事务响应时间趋势"},
				{"逻辑读趋势", "缓存命中趋势"},
				{"物理读趋势", "磁盘读取趋势"},
			},
		},
	}

	for _, p := range profiles {
		if err := generate(base, p); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
	}
}

func generate(base string, p profile) error {
	d, err := docx.Open(base)
	if err != nil {
		return err
	}
	replacements := []replacement{
		{"数据库巡检报告", p.title},
		{"ORACLE工具AHF进行数据库整体健康信息收集", p.tool},
		{"SQL命令在ORACLE工具SQL*PLUS中运行", "SQL命令在" + p.client + "中运行"},
		{"ORACLE工具AWR（适用10G以上版本）进行数据库性能资料的收集", p.performance},
		{"存在oracle，grid用户为正常", "存在" + p.dbUsers + "为正常"},
		{"存在oinstall,dba,asmdba,asmoper,asmadin组为正常", p.dbGroups},
		{"没有ORA报错为正常", p.errorText + "为正常"},
		{"ORACLE", productName(p.kind)},
	}
	replacements = append(replacements, p.replacements...)
	for _, r := range replacements {
		d.ReplaceAcrossRuns(r.old, r.new)
	}
	d.CleanProps(p.title)
	output := filepath.Join("internal", "docx", "blank_"+p.kind+".docx")
	if err := d.Save(output); err != nil {
		return err
	}
	fmt.Println("generated", output)
	return nil
}

func productName(kind string) string {
	switch kind {
	case "mysql":
		return "MySQL"
	case "dm8":
		return "DM8"
	case "kingbasees":
		return "KingbaseES"
	case "postgresql":
		return "PostgreSQL"
	default:
		return kind
	}
}
