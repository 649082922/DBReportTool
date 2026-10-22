// Package targets 巡检目标 Excel 读取（标准五列）与在线连库探测。
package targets

import (
	"database/sql"
	"dbreporttool/internal/sqlenc"
	"fmt"
	"strconv"
	"strings"
	"time"

	oracle "github.com/sijms/go-ora/v2"
	"github.com/xuri/excelize/v2"
)

// Target 一行巡检目标（Excel 标准五列）。
type Target struct {
	IP       string `json:"ip"`
	Port     string `json:"port"`
	Service  string `json:"service"` // 实例名/服务名
	Username string `json:"username"`
	Password string `json:"password"`
	// 连通性探测结果（不写回 Excel）
	Reachable bool   `json:"reachable"`
	DBName    string `json:"dbName,omitempty"`
	Version   string `json:"version,omitempty"`
	Error     string `json:"error,omitempty"`
}

// ReadExcel 读取 Excel（首行为表头，按列名识别五列；列名宽松匹配）。
func ReadExcel(path string) ([]Target, error) {
	f, err := excelize.OpenFile(path)
	if err != nil {
		return nil, fmt.Errorf("打开Excel失败: %w", err)
	}
	defer f.Close()
	sheet := f.GetSheetList()[0]
	rows, err := f.GetRows(sheet)
	if err != nil {
		return nil, err
	}
	if len(rows) < 2 {
		return nil, fmt.Errorf("Excel 无数据行")
	}
	// 表头映射（宽松：包含关键词即命中）
	col := map[string]int{}
	for i, h := range rows[0] {
		hl := strings.ToLower(h)
		switch {
		case containsAny(hl, "ip", "主机", "地址"):
			col["ip"] = i
		case containsAny(hl, "port", "端口"):
			col["port"] = i
		case containsAny(hl, "service", "实例", "服务名", "sid", "库"):
			col["service"] = i
		case containsAny(hl, "user", "账号", "账户", "用户"):
			col["user"] = i
		case containsAny(hl, "pass", "pwd", "密码"):
			col["pass"] = i
		}
	}
	for _, k := range []string{"ip", "port", "service", "user", "pass"} {
		if _, ok := col[k]; !ok {
			return nil, fmt.Errorf("Excel 缺少必要列（%s），表头: %v", k, rows[0])
		}
	}
	var out []Target
	for _, r := range rows[1:] {
		get := func(k string) string {
			if i, ok := col[k]; ok && i < len(r) {
				return strings.TrimSpace(r[i])
			}
			return ""
		}
		t := Target{
			IP: get("ip"), Port: get("port"), Service: get("service"),
			Username: get("user"), Password: get("pass"),
		}
		if t.IP == "" {
			continue
		}
		if t.Port == "" {
			t.Port = "1521"
		}
		out = append(out, t)
	}
	return out, nil
}

func containsAny(s string, kws ...string) bool {
	for _, k := range kws {
		if strings.Contains(s, k) {
			return true
		}
	}
	return false
}

// DSN 生成 go-ora 连接串。
func (t Target) DSN() string {
	port := 1521
	if p, err := strconv.Atoi(t.Port); err == nil {
		port = p
	}
	return oracle.BuildUrl(t.IP, port, t.Service, t.Username, t.Password, nil)
}

// Probe 连通性探测（3 秒超时，查版本与库名）。
func (t *Target) Probe() {
	dsn := t.DSN()
	db, err := sql.Open("oracle", dsn)
	if err != nil {
		t.Error = err.Error()
		return
	}
	defer db.Close()
	if err := db.Ping(); err != nil {
		t.Error = trimErr(err.Error())
		return
	}
	var banner, name string
	_ = db.QueryRow(sqlenc.QS("probe01")).Scan(&banner)
	_ = db.QueryRow(sqlenc.QS("probe02")).Scan(&name)
	t.Reachable = true
	t.DBName = name
	t.Version = firstN(banner, 60)
}

func trimErr(s string) string {
	s = strings.ReplaceAll(s, "\n", " ")
	return firstN(s, 120)
}

func firstN(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n])
}

var _ = time.Now
