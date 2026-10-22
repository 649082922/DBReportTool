// 项目信息注入封面：作者/项目名称/主题替换 + 服务商 Logo 图片替换。
package docx

import (
	"bytes"
	"os"
	"path"
	"regexp"
	"strings"
)

var authorRe = regexp.MustCompile(`作者[:：]\s*`)
var titleSizeRe = regexp.MustCompile(`<w:sz w:val="[3-9]\d"`)

// ProjectInfo 封面注入参数。
type ProjectInfo struct {
	Name           string // 项目名称（封面大标题与"项目名称"格首选）
	Client         string // 客户公司
	Vendor         string // 服务公司
	Inspector      string // 巡检人员
	Auditor        string // 审核人（封面"审阅者"行）
	ReportDate     string // 报告日期 YYYY-MM-DD（来自/版本历史表的日期）
	CoverLogo      []byte // 内置封面 Logo
	HeaderLogo     []byte // 内置页头 Logo
	CoverLogoPath  string // 自定义封面 Logo 路径
	HeaderLogoPath string // 自定义页头 Logo 路径
	LogoPath       string // 旧版字段：作为页头 Logo 兼容
}

// ApplyProjectInfo 把项目信息写进封面：
//   - 正文大标题 → 客户公司+数据库巡检报告（跟随项目，不再留模板旧标题）
//   - 正文"作者: xxx" → 巡检人员
//   - 文档信息表：项目名称值与主题值 → 客户公司+数据库巡检报告（两格保持一致）
//   - Logo：替换封面/页眉上的服务商横幅图（media 里第一张 png，等比调整显示尺寸）
func (d *Document) ApplyProjectInfo(info ProjectInfo) []string {
	var applied []string
	// 封面主文案：项目名称优先（用户填什么封面写什么），回落 客户公司+数据库巡检报告；
	// 两者皆空时清成中性标题——绝不让模板旧标题（含客户名/库名）残留
	titleText := info.Name
	if titleText == "" && info.Client != "" {
		titleText = info.Client + "数据库巡检报告"
	}
	if titleText == "" {
		titleText = "数据库巡检报告"
	}
	// "项目名称"格文案：同源；两者皆空时不动模板
	infoCellText := info.Name
	if infoCellText == "" && info.Client != "" {
		infoCellText = info.Client + " 数据库巡检报告"
	}
	x := d.XML()

	// 0) 正文大标题（大字号段落含"巡检报告"）→ 项目名称/客户名标题
	if titleText != "" {
		newTitle := titleText
		for _, m := range paraRe.FindAllSubmatchIndex(x, -1) {
			seg := x[m[0]:m[1]]
			plain := string(stripTags(seg))
			if !strings.Contains(plain, "巡检报告") || len(plain) > 120 {
				continue
			}
			// 大字号（sz>=30）才是封面标题，避免误伤正文小字
			if !titleSizeRe.Match(seg) {
				continue
			}
			newSeg := rewriteParaText(seg, []byte(newTitle))
			x = bytes.Replace(x, seg, newSeg, 1)
			applied = append(applied, "标题→"+newTitle)
			break
		}
	}

	// 1) "作者: xxx" 段 → 巡检人员（为空也清掉模板旧作者，防上期身份残留）
	{
		authorVal := info.Inspector
		for _, m := range paraRe.FindAllSubmatchIndex(x, -1) {
			seg := x[m[0]:m[1]]
			plain := string(stripTags(seg))
			if authorRe.FindStringIndex(plain) != nil {
				newSeg := rewriteParaText(seg, []byte("作者: "+authorVal))
				x = bytes.Replace(x, seg, newSeg, 1)
				if authorVal != "" {
					applied = append(applied, "作者→"+authorVal)
				}
				break
			}
		}
	}

	// 2) 文档信息表（首表）：项目名称 / 作者 / 主题 / 审阅者
	// 任何字段为空也进入——作者/审阅者为空时清模板旧身份，防 none/半配置模式残留
	{
		i := bytes.Index(x, []byte("项目名称"))
		if i > 0 {
			tblS := bytes.LastIndex(x[:i], []byte("<w:tbl>"))
			if tblS >= 0 {
				end := matchTblEnd(x, tblS)
				if end > 0 {
					tbl := x[tblS:end]
					newTbl := tbl
					if infoCellText != "" && bytes.Contains(tbl, []byte("项目名称")) {
						newTbl = replaceRowValue(newTbl, "项目名称", infoCellText)
						applied = append(applied, "项目名称→"+infoCellText)
					}
					titleVal := infoCellText
					if bytes.Contains(newTbl, []byte("作者")) {
						// 巡检人为空也覆盖（清模板旧作者，防残留）
						newTbl = replaceRowValue(newTbl, "作者", info.Inspector)
					}
					if bytes.Contains(newTbl, []byte("主题")) {
						// 主题与项目名称保持一致（用户要求）
						v := titleVal
						if v == "" {
							v = info.Vendor
						}
						if v != "" {
							newTbl = replaceRowValue(newTbl, "主题", v)
						}
					}
					if bytes.Contains(newTbl, []byte("审阅者")) {
						// 审阅人有值写入；为空清为占位——不留上期审阅人残影（巡检人已换、审阅人还是旧人会显得错乱）
						v := info.Auditor
						if v == "" {
							v = "—"
						} else {
							applied = append(applied, "审阅者→"+info.Auditor)
						}
						newTbl = replaceRowValue(newTbl, "审阅者", v)
					}
					x = bytes.Replace(x, tbl, newTbl, 1)
				}
			}
		}
	}

	// 3) 分发表（给于）：首数据行 -> 客户
	if info.Client != "" {
		if nx, ok := setCoverCell(x, "给于", 1, 0, info.Client); ok {
			x = nx
			applied = append(applied, "分发→"+info.Client)
		}
	}
	// 4) 来自表 + 版本历史表：本期人员与日期（空值也清掉模板旧身份，防残留）
	rd := strings.ReplaceAll(info.ReportDate, "-", "/")
	insp := info.Inspector
	{
		if nx, ok := setCoverCell(x, "来自", 1, 0, insp); ok {
			x = nx
		}
		if rd != "" {
			if nx, ok := setCoverCell(x, "来自", 1, 1, rd); ok {
				x = nx
			}
		}
		if nx, ok := setCoverCell(x, "版本编号", 1, 1, rd); ok {
			x = nx
		}
		if nx, ok := setCoverCell(x, "版本编号", 1, 2, insp); ok {
			x = nx
		}
		if insp != "" || rd != "" {
			if nx, ok := setCoverCell(x, "版本编号", 1, 3, "本期巡检报告"); ok {
				x = nx
				applied = append(applied, "版本历史→本期")
			}
		}
	}
	d.SetXML(x)

	// 3) Logo 分角色替换。内置品牌直接使用嵌入字节；自定义品牌读取路径。
	cover := logoBytes(info.CoverLogo, info.CoverLogoPath)
	headerPath := info.HeaderLogoPath
	if headerPath == "" {
		headerPath = info.LogoPath // 兼容旧项目配置
	}
	header := logoBytes(info.HeaderLogo, headerPath)
	if len(cover) > 100 && d.ReplaceCoverLogo(cover) {
		applied = append(applied, "封面Logo")
	}
	if len(header) > 100 && d.ReplaceHeaderLogo(header) {
		applied = append(applied, "页头Logo")
	}
	return applied
}

// setCoverCell 定位含标签文本的首个顶层表，改其第 row 行（0 基、含表头行）第 col 格文本。
// 每次调用重新定位，前序改写不影响后续。
func setCoverCell(x []byte, label string, row, col int, val string) ([]byte, bool) {
	i := bytes.Index(x, []byte(label))
	if i <= 0 {
		return x, false
	}
	tblS := bytes.LastIndex(x[:i], []byte("<w:tbl>"))
	if tblS < 0 {
		return x, false
	}
	end := matchTblEnd(x, tblS)
	if end < 0 {
		return x, false
	}
	tbl := x[tblS:end]
	rows := directRows(tbl)
	if row >= len(rows) {
		return x, false
	}
	r := tbl[rows[row][0]:rows[row][1]]
	cells := directCells(r)
	if col >= len(cells) {
		return x, false
	}
	newCell := setCellText(r[cells[col][0]:cells[col][1]], val)
	newRow := append(append([]byte{}, r[:cells[col][0]]...), newCell...)
	newRow = append(newRow, r[cells[col][1]:]...)
	newTbl := append(append([]byte{}, tbl[:rows[row][0]]...), newRow...)
	newTbl = append(newTbl, tbl[rows[row][1]:]...)
	out := append(append([]byte{}, x[:tblS]...), newTbl...)
	out = append(out, x[end:]...)
	return out, true
}

func logoBytes(embedded []byte, filePath string) []byte {
	if len(embedded) > 100 {
		return embedded
	}
	if filePath == "" {
		return nil
	}
	b, _ := os.ReadFile(filePath)
	return b
}

// rewriteParaText 重写段落：首个 w:t = newText，其余 w:t 清空。
func rewriteParaText(seg, newText []byte) []byte {
	loc := wtRe.FindIndex(seg)
	if loc == nil {
		return seg
	}
	out := append([]byte{}, seg[:loc[0]]...)
	out = append(out, `<w:t xml:space="preserve">`...)
	out = append(out, escapeXMLText(string(newText))...)
	out = append(out, []byte(`</w:t>`)...)
	rest := clearSubsequentWT(seg[loc[1]:])
	out = append(out, rest...)
	return out
}

// replaceRowValue 在表格中找标签格（含 label），替换同行值格（返回完整表）。
// 三格结构 [标签][:][值] 时跳过纯冒号格，写真正的值格。
func replaceRowValue(tbl []byte, label, value string) []byte {
	rows := trRe.FindAllIndex(tbl, -1)
	for _, loc := range rows {
		row := tbl[loc[0]:loc[1]]
		if !bytes.Contains(stripTags(row), []byte(label)) {
			continue
		}
		cells := tcRe.FindAllIndex(row, -1)
		for ci, cl := range cells {
			if !bytes.Contains(stripTags(row[cl[0]:cl[1]]), []byte(label)) || ci+1 >= len(cells) {
				continue
			}
			vi := ci + 1
			// 下一格是纯冒号（标签带冒号拆格的版式）→ 值在再下一格
			if t := strings.TrimSpace(string(stripTags(row[cells[vi][0]:cells[vi][1]]))); t == ":" || t == "：" {
				if vi+1 >= len(cells) {
					continue
				}
				vi++
			}
			newCell := setCellText(row[cells[vi][0]:cells[vi][1]], value)
			newRow := append([]byte{}, row[:cells[vi][0]]...)
			newRow = append(newRow, newCell...)
			newRow = append(newRow, row[cells[vi][1]:]...)
			// 完整表 = 行前 + 新行 + 行后
			out := append([]byte{}, tbl[:loc[0]]...)
			out = append(out, newRow...)
			out = append(out, tbl[loc[1]:]...)
			return out
		}
	}
	return tbl
}

func stripTags(b []byte) []byte {
	out := make([]byte, 0, len(b))
	depth := 0
	for i := 0; i < len(b); i++ {
		if b[i] == '<' {
			depth++
		} else if b[i] == '>' {
			if depth > 0 {
				depth--
			}
		} else if depth == 0 {
			out = append(out, b[i])
		}
	}
	return out
}

// ReplaceFirstImage 用新图文件替换 media 里第一张 png（字节级，显示尺寸按新图比例调整）。
func (d *Document) ReplaceFirstImage(imgPath string) bool {
	data, err := readFileAll(imgPath)
	if err != nil || len(data) < 100 {
		return false
	}
	return d.ReplaceHeaderLogo(data)
}

var embedRidRe = regexp.MustCompile(`r:embed="(rId\d+)"`)

// ReplaceCoverLogo 替换正文中第一个图片引用（巡检模板封面 Logo）。
func (d *Document) ReplaceCoverLogo(data []byte) bool {
	return d.replaceFirstImageInPart("word/document.xml", "word/_rels/document.xml.rels", data)
}

// ReplaceHeaderLogo 替换每个页头部件中的首张图片。多个页头可共用或各自使用素材。
func (d *Document) ReplaceHeaderLogo(data []byte) bool {
	replaced := false
	for _, name := range d.Order {
		if !strings.HasPrefix(name, "word/header") || !strings.HasSuffix(name, ".xml") {
			continue
		}
		base := path.Base(name)
		relName := "word/_rels/" + base + ".rels"
		if d.replaceFirstImageInPart(name, relName, data) {
			replaced = true
		}
	}
	return replaced
}

func (d *Document) replaceFirstImageInPart(partName, relName string, data []byte) bool {
	w, h, isPNG := pngDims(data)
	if len(data) < 100 || !isPNG {
		return false
	}
	part := d.Files[partName]
	m := embedRidRe.FindSubmatch(part)
	if m == nil {
		return false
	}
	rid := string(m[1])
	target := targetOfRid(d.Files[relName], rid)
	if target == "" {
		return false
	}
	mediaName := path.Clean(path.Join(path.Dir(partName), target))
	if _, ok := d.Files[mediaName]; !ok {
		return false
	}
	d.Files[mediaName] = data
	d.resizeImageInPart(partName, rid, w, h)
	return true
}

func targetOfRid(rels []byte, rid string) string {
	for _, sm := range relPairRe.FindAllSubmatch(rels, -1) {
		if string(sm[1]) == rid {
			return string(sm[2])
		}
	}
	return ""
}

// RidOfMedia 由 media 目标名反查 rId。
func (d *Document) RidOfMedia(target string) string {
	rels := d.Files["word/_rels/document.xml.rels"]
	for _, sm := range relPairRe.FindAllSubmatch(rels, -1) {
		if string(sm[2]) == target {
			return string(sm[1])
		}
	}
	return ""
}

var relPairRe = regexp.MustCompile(`Id="(rId\d+)"[^>]+Target="([^"]+)"`)

// ResizeImageByRid 按新图宽高比调整引用 rId 的 drawing extent（保持宽度）。
func (d *Document) ResizeImageByRid(rid string, wPx, hPx int) {
	d.resizeImageInPart("word/document.xml", rid, wPx, hPx)
}

func (d *Document) resizeImageInPart(partName, rid string, wPx, hPx int) {
	x := d.Files[partName]
	for _, dm := range drawingRe.FindAllIndex(x, -1) {
		seg := x[dm[0]:dm[1]]
		if !bytes.Contains(seg, []byte(`r:embed="`+rid+`"`)) {
			continue
		}
		mext := extRe.FindSubmatch(seg)
		if mext == nil {
			continue
		}
		cx := parseInt(mext[1])
		newCy := int(float64(cx) * float64(hPx) / float64(wPx))
		cxStr := string(mext[1])
		newSeg := bytes.Replace(seg, mext[0], []byte(`<wp:extent cx="`+cxStr+`" cy="`+itoa(newCy)+`"/>`), 1)
		// a:ext 同步
		newSeg = aextRe.ReplaceAllFunc(newSeg, func(b []byte) []byte {
			return []byte(`<a:ext cx="` + cxStr + `" cy="` + itoa(newCy) + `"/>`)
		})
		x = bytes.Replace(x, seg, newSeg, 1)
		d.Files[partName] = x
		return
	}
}

var (
	extRe  = regexp.MustCompile(`<wp:extent cx="(\d+)" cy="(\d+)"/>`)
	aextRe = regexp.MustCompile(`<a:ext cx="\d+" cy="\d+"/>`)
)

func hasSuffix(s, suf string) bool { return len(s) >= len(suf) && s[len(s)-len(suf):] == suf }

func readFileAll(p string) ([]byte, error) {
	return os.ReadFile(p)
}

func parseInt(b []byte) int {
	n := 0
	for _, c := range b {
		if c < '0' || c > '9' {
			return n
		}
		n = n*10 + int(c-'0')
	}
	return n
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var buf [20]byte
	i := len(buf)
	for n > 0 {
		i--
		buf[i] = byte('0' + n%10)
		n /= 10
	}
	return string(buf[i:])
}

// pngDims 读 PNG IHDR 宽高。
func pngDims(data []byte) (int, int, bool) {
	if len(data) < 24 || data[0] != 0x89 || data[1] != 'P' {
		return 0, 0, false
	}
	w := int(data[16])<<24 | int(data[17])<<16 | int(data[18])<<8 | int(data[19])
	h := int(data[20])<<24 | int(data[21])<<16 | int(data[22])<<8 | int(data[23])
	return w, h, w > 0 && h > 0
}
