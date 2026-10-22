// 多库扫描：巡检根目录 -> 库清单（GUI 用）。
package gui

import (
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
)

// ScanRoot 扫描巡检根目录，返回库清单。
//
// 目录形态：
//
//	根/libkey1_日期/dataCollector_*   + 根/libkey2_日期/dataCollector_*   （业务命名包裹）
//	根/dataCollector_jaxjhkdb1_日期/  + 根/dataCollector_jaxjhkdb2_日期/   （裸采集目录）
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
	byKey := map[string]*scannedDB{}
	var order []string
	get := func(key string) *scannedDB {
		if d, ok := byKey[key]; ok {
			return d
		}
		d := &scannedDB{Key: key}
		byKey[key] = d
		order = append(order, key)
		return d
	}
	var warnings []string

	entries, _ := os.ReadDir(root)
	for _, e := range entries {
		p := filepath.Join(root, e.Name())
		if !e.IsDir() {
			if matched, _ := regexp.MatchString(`^\d+\.\d+report_\d+\.html$`, e.Name()); matched {
				d := get("MongoDB")
				d.MongoHtml = append(d.MongoHtml, p)
				d.HasMongo = true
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
				d := get(key)
				if m[1] != key {
					d.AltKeys = appendUnique(d.AltKeys, m[1])
				}
				d.NodeDirs = appendUnique(d.NodeDirs, collector)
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
				d := get(key)
				d.NodeDirs = appendUnique(d.NodeDirs, sub)
			}
			continue
		}
		// 裸采集目录：dataCollector_<db><n>_日期
		if m := regexp.MustCompile(`^dataCollector_(.*?)(\d)_\d{8}$`).FindStringSubmatch(e.Name()); m != nil {
			if isCollectorDir(p) {
				key := m[1]
				d := get(key)
				d.NodeDirs = appendUnique(d.NodeDirs, p)
			}
			continue
		}
		// 其他子目录再向下找一层（业务命名但无日期后缀等）
		if sub := findCollectorDir(p); sub != "" {
			key := e.Name()
			d := get(key)
			d.NodeDirs = appendUnique(d.NodeDirs, sub)
		}
	}

	// 模板匹配（直接写 byKey，最终从 byKey 组装返回）
	for _, key := range order {
		if key == "MongoDB" {
			continue
		}
		// 模板查找链：巡检根目录 → exe 旁 templates/ → exe 同目录 → 内置空白底版。
		// 跳过生成报告目录，避免把本次输出误当成底版；key 匹配不到时用备用名兜底。
		tp2 := matchDocxChain(root, key)
		if tp2 == "" {
			for _, alt := range byKey[key].AltKeys {
				if tp2 = matchDocxChain(root, alt); tp2 != "" {
					break
				}
			}
		}
		if tp2 == "" {
			tp2 = "builtin:oracle" // 无任何模板 → 内置版式兜底
		}
		byKey[key].Template = tp2
	}
	var sorted []scannedDB
	for _, key := range order {
		sorted = append(sorted, *byKey[key])
	}
	return sorted, warnings
}

func contains(arr []string, s string) bool {
	for _, x := range arr {
		if x == s {
			return true
		}
	}
	return false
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
