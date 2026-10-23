// 多库扫描：巡检根目录 -> 库清单（GUI 用）。
package gui

import (
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"dbreporttool/internal/docx"
)

// ScanRoot 扫描巡检根目录，返回库清单。
//
// 目录形态：
//
//	根/libkey1_日期/dataCollector_*   + 根/libkey2_日期/dataCollector_*   （业务命名包裹）
//	根/dataCollector_jaxjhkdb1_日期/  + 根/dataCollector_jaxjhkdb2_日期/   （裸采集目录）
//	根/MySQL_192.168.1.10_巡检报告.html                              （独立 HTML 报告）
//	根/104.xxxreport_日期.html                                            （Mongo 巡检）
//
// 模板：根目录下 济南人社局数据库健康巡检报告<libkey>.docx 自动匹配。
func ScanRoot(root string) []scannedDB {
	dbs, _ := ScanRootDetailed(root)
	return dbs
}

// ScanRootDetailed 在普通目录扫描之外，支持直接读取 tar/tar.gz/tgz 采集包，
// 并返回无法解压或结构不完整的包作为警告。
func ScanRootDetailed(root string) ([]scannedDB, []string) {
	byID := map[string]*scannedDB{}
	var order []string
	get := func(id, key, dbType, sourceKind string, canGenerate bool) *scannedDB {
		if d, ok := byID[id]; ok {
			return d
		}
		d := &scannedDB{
			Key:         key,
			DBType:      dbType,
			SourceKind:  sourceKind,
			CanGenerate: canGenerate,
		}
		byID[id] = d
		order = append(order, id)
		return d
	}
	getOracle := func(key string) *scannedDB {
		return get("collector\x00"+strings.ToLower(key), key, "Oracle", "collector", true)
	}
	var warnings []string

	entries, _ := os.ReadDir(root)
	for _, e := range entries {
		p := filepath.Join(root, e.Name())
		if !e.IsDir() {
			if m := standaloneHTMLReportRe.FindStringSubmatch(e.Name()); m != nil {
				dbType := canonicalDBType(m[1])
				key := dbType + "_" + m[2]
				d := get("html\x00"+strings.ToLower(p), key, dbType, "html", false)
				d.HTMLFiles = appendUnique(d.HTMLFiles, p)
				continue
			}
			if matched, _ := regexp.MatchString(`^\d+\.\d+report_\d+\.html$`, e.Name()); matched {
				d := get("html\x00mongodb", "MongoDB", "MongoDB", "html", false)
				d.HTMLFiles = appendUnique(d.HTMLFiles, p)
				d.MongoHtml = append(d.MongoHtml, p)
				d.HasMongo = true
				continue
			}
			if m := archiveNameParts(e.Name()); m != nil {
				extracted, err := extractCollectorArchive(p)
				if err != nil {
					warnings = append(warnings, e.Name()+"："+err.Error())
					continue
				}
				collector := findCollectorDirRecursive(extracted, 3)
				if collector == "" {
					warnings = append(warnings, e.Name()+"：包内未找到包含 index.html 的 dataCollector 目录")
					continue
				}
				// key 以包内 dataCollector_ 目录名为准（采集端命名），
				// 外层压缩包名可能是别名（如 ORA19C1 vs 内部 rac19c1）——
				// 别名记入 AltKeys 作模板匹配兜底（反之内部名是通用主机名时靠别名匹配）
				key := m[1]
				if k2 := regexp.MustCompile(`^dataCollector_(.*?)(\d)_\d{8}$`).FindStringSubmatch(filepath.Base(collector)); k2 != nil && k2[1] != key {
					key = k2[1]
				}
				d := getOracle(key)
				if m[1] != key {
					d.AltKeys = appendUnique(d.AltKeys, m[1])
				}
				addCollectorNode(d, collector, false)
			}
			continue
		}
		// 业务命名包裹：libkey1_日期/dataCollector_*（或目录本身就是采集目录）
		if m := regexp.MustCompile(`^(.*?)(\d)_\d{8}$`).FindStringSubmatch(e.Name()); m != nil {
			key := m[1]
			sub := findCollectorDir(p)
			if sub == "" && isCollectorDir(p) {
				sub = p // 裸采集目录形态（dataCollector_<db><n>_日期）
				if k2 := regexp.MustCompile(`^dataCollector_(.*)$`).FindStringSubmatch(key); k2 != nil {
					key = k2[1]
				}
			}
			if sub != "" {
				d := getOracle(key)
				addCollectorNode(d, sub, true)
			}
			continue
		}
		// 裸采集目录：dataCollector_<db><n>_日期
		if m := regexp.MustCompile(`^dataCollector_(.*?)(\d)_\d{8}$`).FindStringSubmatch(e.Name()); m != nil {
			if isCollectorDir(p) {
				key := m[1]
				d := getOracle(key)
				addCollectorNode(d, p, true)
			}
			continue
		}
		// 其他子目录再向下找一层（业务命名但无日期后缀等）
		if sub := findCollectorDir(p); sub != "" {
			key := e.Name()
			d := getOracle(key)
			addCollectorNode(d, sub, true)
		}
	}

	// 两类来源分别匹配模板；没有外部模板时按数据库类型选择对应内置底版。
	for _, id := range order {
		d := byID[id]
		for _, key := range templateMatchKeys(*d) {
			if d.Template = matchDocxChain(root, key); d.Template != "" {
				break
			}
		}
		if d.SourceKind == "collector" && d.Template == "" {
			d.Template = "builtin:oracle"
		}
		if d.SourceKind == "html" && d.Template == "" {
			if kind := builtinTemplateKind(d.DBType); docx.HasBuiltinTemplate(kind) {
				d.Template = "builtin:" + kind
			}
		}
		if d.SourceKind == "html" && builtinTemplateKind(d.DBType) != "" && d.Template != "" {
			d.CanGenerate = true
		}
	}
	var sorted []scannedDB
	for _, id := range order {
		sorted = append(sorted, *byID[id])
	}
	return sorted, warnings
}

var standaloneHTMLReportRe = regexp.MustCompile(`(?i)^(DM8|KingbaseES|MySQL|PostgreSQL)_([^_]+)_巡检报告\.html$`)

func canonicalDBType(value string) string {
	switch strings.ToLower(value) {
	case "dm8":
		return "DM8"
	case "kingbasees":
		return "KingbaseES"
	case "mysql":
		return "MySQL"
	case "postgresql":
		return "PostgreSQL"
	}
	return value
}

func builtinTemplateKind(dbType string) string {
	switch dbType {
	case "DM8":
		return "dm8"
	case "KingbaseES":
		return "kingbasees"
	case "MySQL":
		return "mysql"
	case "PostgreSQL":
		return "postgresql"
	default:
		return ""
	}
}

func templateMatchKeys(db scannedDB) []string {
	if db.SourceKind == "collector" {
		return append([]string{db.Key}, db.AltKeys...)
	}
	switch db.DBType {
	case "DM8":
		return []string{db.Key, "DM8", "达梦"}
	case "KingbaseES":
		return []string{db.Key, "KingbaseES", "Kingbase", "人大金仓"}
	case "MySQL":
		return []string{db.Key, "MySQL"}
	case "PostgreSQL":
		return []string{db.Key, "PostgreSQL", "PG"}
	default:
		return nil
	}
}

func addCollectorNode(db *scannedDB, path string, preferPath bool) {
	base := filepath.Base(filepath.Clean(path))
	for i, current := range db.NodeDirs {
		if strings.EqualFold(filepath.Base(filepath.Clean(current)), base) {
			if preferPath {
				db.NodeDirs[i] = path
			}
			return
		}
	}
	db.NodeDirs = append(db.NodeDirs, path)
}

func isCollectorDir(p string) bool {
	st, err := os.Stat(filepath.Join(p, "index.html"))
	return err == nil && !st.IsDir()
}

func findCollectorDir(p string) string {
	entries, err := os.ReadDir(p)
	if err != nil {
		return ""
	}
	for _, e := range entries {
		if e.IsDir() && strings.HasPrefix(e.Name(), "dataCollector_") {
			sub := filepath.Join(p, e.Name())
			if isCollectorDir(sub) {
				return sub
			}
		}
	}
	return ""
}

func findCollectorDirRecursive(root string, maxDepth int) string {
	root = filepath.Clean(root)
	var found string
	_ = filepath.WalkDir(root, func(path string, d os.DirEntry, err error) error {
		if err != nil || found != "" {
			return err
		}
		rel, relErr := filepath.Rel(root, path)
		if relErr != nil {
			return nil
		}
		depth := 0
		if rel != "." {
			depth = len(strings.Split(rel, string(filepath.Separator)))
		}
		if d.IsDir() && depth > maxDepth {
			return filepath.SkipDir
		}
		if d.IsDir() && strings.HasPrefix(d.Name(), "dataCollector_") && isCollectorDir(path) {
			found = path
			return filepath.SkipDir
		}
		return nil
	})
	return found
}

// outputLikeRe 生成产物文件特征：结尾 "_yyyymmdd.docx" / "_yyyymmdd_hhmmss.docx"
// （GUI 输出命名 = 报告名_<日期>[_<时间>].docx）。
var outputLikeRe = regexp.MustCompile(`_\d{6,8}(_\d{0,6})?\.docx$`)

// matchDocxChain 模板查找链：巡检根目录 → exe 旁 templates/ → exe 同目录。
func matchDocxChain(root, key string) string {
	if p := matchDocx(root, key); p != "" {
		return p
	}
	if exe, err := os.Executable(); err == nil {
		dir := filepath.Dir(exe)
		if p := matchDocx(filepath.Join(dir, "templates"), key); p != "" {
			return p
		}
		if p := matchDocx(dir, key); p != "" {
			return p
		}
	}
	return ""
}

func matchDocx(root, key string) string {
	keyLower := strings.ToLower(key)
	type candidate struct {
		path  string
		score int
	}
	var found []candidate
	_ = filepath.WalkDir(root, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if d.IsDir() {
			name := strings.ToLower(d.Name())
			if path != root && (name == "生成报告" || strings.HasPrefix(name, ".dbrt")) {
				return filepath.SkipDir
			}
			return nil
		}
		name := strings.ToLower(d.Name())
		if filepath.Ext(name) != ".docx" || !strings.Contains(name, keyLower) {
			return nil
		}
		// 产物特征（报告_<日期>.docx / <key>_自动验证 等）不能当模板——
		// 生成物当底版会把上一次的损坏/旧数据代代相传
		if outputLikeRe.MatchString(name) {
			return nil
		}
		score := 10
		if name == keyLower+"巡检报告.docx" {
			score = 0
		} else if strings.HasSuffix(name, keyLower+"巡检报告.docx") {
			score = 1
		}
		found = append(found, candidate{path: path, score: score})
		return nil
	})
	sort.Slice(found, func(i, j int) bool {
		if found[i].score != found[j].score {
			return found[i].score < found[j].score
		}
		return len(found[i].path) < len(found[j].path)
	})
	if len(found) == 0 {
		return ""
	}
	return found[0].path
}

func appendUnique(values []string, value string) []string {
	for _, current := range values {
		if strings.EqualFold(filepath.Clean(current), filepath.Clean(value)) {
			return values
		}
	}
	return append(values, value)
}
