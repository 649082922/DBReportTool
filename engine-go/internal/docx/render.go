// 表格/图片 XML 生成与文本替换。
package docx

import (
	"bytes"
	"fmt"
	"regexp"
	"sort"
	"strings"
	"time"

	"dbreporttool/internal/sandata"
)

var (
	reportDateLabelRe = regexp.MustCompile(`日期\s*[:：]\s*(20\d{2}/\d{1,2}/\d{1,2})`)
	collectionDateRe  = regexp.MustCompile(`数据收集主要集中在\s*(20\d{2}年\d{1,2}月\d{1,2}日)`)
)

// UpdateReportDate 自动识别模板封面/页眉的报告日期，以及引言中的数据收集日期，
// 并替换为本期日期。只替换这两类模板字段，不触碰备份记录等业务历史日期。
func (d *Document) UpdateReportDate(reportDate string) int {
	t, err := time.Parse("2006-01-02", reportDate)
	if err != nil {
		return 0
	}
	targetSlash := fmt.Sprintf("%04d/%02d/%02d", t.Year(), int(t.Month()), t.Day())
	targetChinese := fmt.Sprintf("%d年%d月%d日", t.Year(), int(t.Month()), t.Day())
	replacements := map[string]string{}
	for _, p := range paragraphs(d.XML()) {
		if m := reportDateLabelRe.FindStringSubmatch(p.Text); m != nil {
			replacements[m[1]] = targetSlash
		}
		if m := collectionDateRe.FindStringSubmatch(p.Text); m != nil {
			replacements[m[1]] = targetChinese
		}
	}
	count := 0
	for old, replacement := range replacements {
		count += d.ReplaceAcrossRuns(old, replacement)
	}
	return count
}

func xmlEscape(s string) string {
	r := strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;", `"`, "&quot;")
	return r.Replace(s)
}

// ParagraphXML 生成可直接插入单元格的普通段落。
func ParagraphXML(text string, bold bool, color string, halfPt int) []byte {
	if halfPt <= 0 {
		halfPt = 16
	}
	var b bytes.Buffer
	b.WriteString(`<w:p><w:pPr><w:spacing w:before="50" w:after="50"/>`)
	if bold {
		b.WriteString(`<w:keepNext/>`)
	}
	b.WriteString(`</w:pPr><w:r><w:rPr>`)
	if bold {
		b.WriteString(`<w:b/>`)
	}
	if color != "" {
		fmt.Fprintf(&b, `<w:color w:val="%s"/>`, xmlEscape(color))
	}
	fmt.Fprintf(&b, `<w:sz w:val="%d"/><w:szCs w:val="%d"/>`, halfPt, halfPt)
	fmt.Fprintf(&b, `</w:rPr><w:t xml:space="preserve">%s</w:t></w:r></w:p>`, xmlEscape(text))
	return b.Bytes()
}

// TableXML 生成嵌套表格 XML（对齐 sandata 观感：深蓝表头白字、斑马纹、红字告警）。
func TableXML(rows [][]sandata.Cell, rowLimit int, tailMode bool) []byte {
	return TableXMLSized(rows, rowLimit, tailMode, 16)
}

// fixHeaderTypos 修表头拼写错（含 sandata 源自带的）。
func fixHeaderTypos(s string) string {
	return strings.ReplaceAll(s, "Tablspace", "Tablespace")
}

// TableXMLSized halfPt 为半点字号（16=8pt，10=5pt 用于超宽矩阵表）。
func TableXMLSized(rows [][]sandata.Cell, rowLimit int, tailMode bool, halfPt int) []byte {
	if rowLimit > 0 && len(rows) > rowLimit {
		if tailMode {
			rows = append([][]sandata.Cell{rows[0]}, rows[len(rows)-rowLimit+1:]...)
		} else {
			rows = rows[:rowLimit]
		}
	}
	if len(rows) == 0 {
		return nil
	}
	nCols := 0
	for _, r := range rows {
		if len(r) > nCols {
			nCols = len(r)
		}
	}
	var b bytes.Buffer
	// 对齐 DBA学习之路 报告风格：一圈 outset 细外框、无内线、浅黄绿表头+深蓝粗体字、米白数据行
	b.WriteString(`<w:tbl><w:tblPr><w:tblW w:w="5000" w:type="pct"/>`)
	b.WriteString(`<w:tblBorders>`)
	for _, edge := range []string{"top", "left", "bottom", "right"} {
		fmt.Fprintf(&b, `<w:%s w:val="outset" w:sz="6" w:space="0" w:color="auto"/>`, edge)
	}
	b.WriteString(`</w:tblBorders>`)
	b.WriteString(`<w:tblCellMar><w:left w:w="40" w:type="dxa"/><w:right w:w="40" w:type="dxa"/></w:tblCellMar>`)
	b.WriteString(`</w:tblPr><w:tblGrid>`)
	for i := 0; i < nCols; i++ {
		b.WriteString(`<w:gridCol/>`)
	}
	b.WriteString(`</w:tblGrid>`)
	for i, r := range rows {
		b.WriteString(`<w:tr><w:trPr><w:cantSplit/>`)
		if i == 0 {
			// 首行=列头：跨页自动重复表头
			b.WriteString(`<w:tblHeader/>`)
		}
		b.WriteString(`</w:trPr>`)
		// 末3行段落与下文保持同页：表尾汇总行/判定条不孤悬
		keep := i >= len(rows)-3
		for j := 0; j < nCols; j++ {
			text, red := "", false
			if j < len(r) {
				text, red = r[j].Text, r[j].Red
			}
			if i == 0 {
				text = fixHeaderTypos(text)
			}
			b.WriteString(`<w:tc><w:tcPr><w:tcW w:w="0" w:type="auto"/>`)
			if i == 0 {
				// 表头：深蓝底白粗体
				b.WriteString(`<w:shd w:val="clear" w:fill="0066CC"/>`)
			} else if i%2 == 0 {
				// 偶数数据行：淡黄
				b.WriteString(`<w:shd w:val="clear" w:fill="FFFFCC"/>`)
			} else {
				// 奇数数据行：显式白（不透护眼绿）
				b.WriteString(`<w:shd w:val="clear" w:fill="FFFFFF"/>`)
			}
			b.WriteString(`</w:tcPr><w:p><w:pPr>`)
			if keep {
				b.WriteString(`<w:keepNext/>`)
			}
			b.WriteString(`<w:spacing w:before="0" w:after="0"/>`)
			// 段落标记同步字号：空单元格行高不回退文档默认字号（否则整行被撑高）
			fmt.Fprintf(&b, `<w:rPr><w:sz w:val="%d"/><w:szCs w:val="%d"/></w:rPr>`, halfPt, halfPt)
			b.WriteString(`</w:pPr><w:r><w:rPr>`)
			fmt.Fprintf(&b, `<w:sz w:val="%d"/><w:szCs w:val="%d"/>`, halfPt, halfPt)
			if i == 0 {
				b.WriteString(`<w:b/><w:color w:val="FFFFFF"/>`)
			}
			if red {
				b.WriteString(`<w:color w:val="990000"/>`)
			}
			fmt.Fprintf(&b, `</w:rPr><w:t xml:space="preserve">%s</w:t></w:r></w:p></w:tc>`, xmlEscape(text))
		}
		b.WriteString(`</w:tr>`)
	}
	b.WriteString(`</w:tbl><w:p/>`)
	return b.Bytes()
}

// ImagePNGParts 记录一张待插入图片。
type ImagePNGParts struct {
	PNG    []byte
	Rid    string
	Target string
}

var picSeq = 0

// AddImage 把 PNG 加入包（media + rels + Content_Types），返回 rId。
func (d *Document) AddImage(png []byte) string {
	picSeq++
	target := fmt.Sprintf("media/dbrt%d.png", picSeq)
	name := "word/" + target
	d.Files[name] = png
	d.Order = append(d.Order, name)
	// Content_Types 已有 png 默认类型则跳过
	ct := string(d.Files["[Content_Types].xml"])
	if !strings.Contains(ct, `Extension="png"`) {
		ct = strings.Replace(ct, "</Types>",
			`<Default Extension="png" ContentType="image/png"/></Types>`, 1)
		d.Files["[Content_Types].xml"] = []byte(ct)
	}
	// rels 追加
	rid := nextFreeRid(d)
	rels := string(d.Files["word/_rels/document.xml.rels"])
	rels = strings.Replace(rels, "</Relationships>",
		fmt.Sprintf(`<Relationship Id="%s" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/image" Target="%s"/></Relationships>`, rid, target), 1)
	d.Files["word/_rels/document.xml.rels"] = []byte(rels)
	return rid
}

var ridNumRe = regexp.MustCompile(`Id="rId(\d+)"`)

func nextFreeRid(d *Document) string {
	max := 0
	for _, m := range ridNumRe.FindAllStringSubmatch(string(d.Files["word/_rels/document.xml.rels"]), -1) {
		n := 0
		fmt.Sscanf(m[1], "%d", &n)
		if n > max {
			max = n
		}
	}
	return fmt.Sprintf("rId%d", max+1)
}

// ImageXML 生成 inline 图片 drawing XML（内联声明全部命名空间，
// 兼容根元素未声明 a/pic/wp/r 前缀的旧文档）。
func ImageXML(rid string, cxEMU, cyEMU int) []byte {
	docPr := fmt.Sprintf(`%d`, 900000+picSeq*100)
	const wpNs = `xmlns:wp="http://schemas.openxmlformats.org/drawingml/2006/wordprocessingDrawing"`
	const aNs = `xmlns:a="http://schemas.openxmlformats.org/drawingml/2006/main"`
	const picNs = `xmlns:pic="http://schemas.openxmlformats.org/drawingml/2006/picture"`
	const rNs = `xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships"`
	return []byte(fmt.Sprintf(`<w:p><w:pPr><w:jc w:val="center"/></w:pPr><w:r><w:drawing>`+
		`<wp:inline %s distT="0" distB="0" distL="0" distR="0">`+
		`<wp:extent cx="%d" cy="%d"/><wp:effectExtent l="0" t="0" r="0" b="0"/>`+
		`<wp:docPr id="%s" name="dbrt chart %s"/>`+
		`<wp:cNvGraphicFramePr><a:graphicFrameLocks %s noChangeAspect="1"/></wp:cNvGraphicFramePr>`+
		`<a:graphic %s><a:graphicData uri="http://schemas.openxmlformats.org/drawingml/2006/picture">`+
		`<pic:pic %s><pic:nvPicPr><pic:cNvPr id="%s" name="chart"/><pic:cNvPicPr/></pic:nvPicPr>`+
		`<pic:blipFill><a:blip %s r:embed="%s"/><a:stretch><a:fillRect/></a:stretch></pic:blipFill>`+
		`<pic:spPr><a:xfrm><a:off x="0" y="0"/><a:ext cx="%d" cy="%d"/></a:xfrm>`+
		`<a:prstGeom prst="rect"><a:avLst/></a:prstGeom></pic:spPr></pic:pic>`+
		`</a:graphicData></a:graphic></wp:inline></w:drawing></w:r></w:p>`,
		wpNs, cxEMU, cyEMU, docPr, docPr, aNs, aNs, picNs, docPr, rNs, rid, cxEMU, cyEMU))
}

// PNGSizeEMU 依据 PNG 尺寸与目标宽（毫米）计算 EMU。宽 160mm，高按比例。
func PNGSizeEMU(wPx, hPx int) (cx, cy int) {
	const mmPerEMU = 36000 // 1mm = 36000 EMU
	cx = 160 * mmPerEMU
	if wPx <= 0 {
		return cx, 100 * mmPerEMU
	}
	cy = cx * hPx / wPx
	return
}

// ---- 跨 run 文本替换 ----

type wtSpan struct{ start, end int } // w:t 内容区间

// ReplaceAcrossRuns 在整份 document.xml 做"拼接文本级"替换（日期等被拆分的串）。
// ReplaceAcrossRuns 跨 run 替换文本：一次收集 span、循环处理全部出现、统一写回。
// 旧实现每替换一处递归全文重扫，出现次数多时 O(n²) 直接卡死（189s CPU 不结束实测）。
func (d *Document) ReplaceAcrossRuns(oldStr, newStr string) int {
	if oldStr == "" || strings.Contains(newStr, oldStr) {
		return 0 // 空串 bytes.Index 恒 0 死循环；新串自含旧串则替换永无止境
	}
	x := d.XML()
	openRe := regexp.MustCompile(`<w:t(?:>| [^>]*/?>)`)
	closeTag := []byte(`</w:t>`)
	type span struct{ s, e int }
	var spans []span
	for _, m := range openRe.FindAllSubmatchIndex(x, -1) {
		tag := x[m[0]:m[1]]
		if bytes.HasSuffix(tag, []byte("/>")) { // 自闭合排除
			continue
		}
		s := m[1]
		e := bytes.Index(x[s:], closeTag)
		if e < 0 {
			continue
		}
		e += s
		// 内容里不允许出现 '<'（否则是跨标签误判）
		if bytes.ContainsRune(x[s:e], '<') {
			continue
		}
		spans = append(spans, span{s, e})
	}
	if len(spans) == 0 {
		return 0
	}
	prefixLen := make([]int, len(spans)+1) // span 起点在拼接文本中的偏移，O(1) 查
	var full bytes.Buffer
	for k, sp := range spans {
		prefixLen[k] = full.Len()
		full.Write(x[sp.s:sp.e])
	}
	prefixLen[len(spans)] = full.Len()

	// 循环找全部出现，按 span 记录新文本
	newTexts := map[int]string{}
	oldB := []byte(oldStr)
	f := full.Bytes()
	pos, count := 0, 0
	for {
		i := bytes.Index(f[pos:], oldB)
		if i < 0 {
			break
		}
		i += pos
		j := i + len(oldB)
		// 二分定位起止 span（prefixLen 有序）
		k0 := sort.SearchInts(prefixLen, i) // 第一个 prefixLen[k] > i 的 k-1 为起点
		if k0 > 0 && prefixLen[k0] > i {
			k0--
		}
		if k0 >= len(spans) || prefixLen[k0] > i || prefixLen[k0+1] <= i {
			// 不应发生（匹配必在文本内）；防御跳过
			pos = j
			continue
		}
		kL := sort.SearchInts(prefixLen, j)
		if kL > 0 && prefixLen[kL] >= j {
			kL--
		}
		if kL >= len(spans) || prefixLen[kL] >= j || prefixLen[kL+1] < j {
			pos = j
			continue
		}
		// 同一 span 的第二次匹配：偏移基于原文会算错，跳过兜底（单格双日期场景罕见）
		if _, hit := newTexts[k0]; hit {
			pos = j
			continue
		}
		off0 := i - prefixLen[k0]
		offL := j - prefixLen[kL]
		firstText := string(x[spans[k0].s:spans[k0].e])
		lastText := string(x[spans[kL].s:spans[kL].e])
		pre := firstText[:off0]
		suf := lastText[offL:]
		if k0 == kL {
			newTexts[k0] = pre + newStr + suf
		} else {
			newTexts[k0] = pre + newStr
			newTexts[kL] = suf
			for k := k0 + 1; k < kL; k++ {
				newTexts[k] = ""
			}
		}
		count++
		pos = j
	}
	if count == 0 {
		return 0
	}
	// 统一写回：按原文顺序重组，改写 span 用新文本
	var out []byte
	lastPos := 0
	for k, sp := range spans {
		if t, ok := newTexts[k]; ok {
			out = append(out, x[lastPos:sp.s]...)
			out = append(out, []byte(xmlEscape(t))...)
			lastPos = sp.e
		}
	}
	out = append(out, x[lastPos:]...)
	d.SetXML(out)
	return count
}

// ---- 状态字段 / 摘要表 ----

// SetStatusField 定位含 judgeKey 文本的表格，将其后 状态/建议 值更新。
func (d *Document) SetStatusField(judgeKey, status, advice string) bool {
	x := d.XML()
	tblRe := regexp.MustCompile(`(?s)<w:tbl>.*?</w:tbl>`)
	// 顶层表（简化：非嵌套表的正则够用，因为状态表不含子表）
	for _, m := range tblRe.FindAllSubmatchIndex(x, -1) {
		tbl := x[m[0]:m[1]]
		if !bytes.Contains(tbl, []byte(judgeKey)) {
			continue
		}
		changed := false
		if status != "" {
			tbl = replaceLabeledCell(tbl, "状态", status)
			changed = true
		}
		if advice != "" {
			tbl = replaceLabeledCell(tbl, "建议", advice)
			changed = true
		}
		if changed {
			out := append([]byte{}, x[:m[0]]...)
			out = append(out, tbl...)
			out = append(out, x[m[1]:]...)
			d.SetXML(out)
			return true
		}
	}
	return false
}

var trRe = regexp.MustCompile(`(?s)<w:tr[ >].*?</w:tr>`)

// replaceLabeledCell 把"标签行"（单元格文本=label）之后的值单元格文本替换。
func replaceLabeledCell(tbl []byte, label, value string) []byte {
	rows := trRe.FindAllSubmatchIndex(tbl, -1)
	for i, loc := range rows {
		row := tbl[loc[0]:loc[1]]
		if cellTextOfRow(row, 0) == label && i+1 < len(rows) {
			next := tbl[rows[i+1][0]:rows[i+1][1]]
			next2 := setFirstCellText(next, value)
			out := append([]byte{}, tbl[:rows[i+1][0]]...)
			out = append(out, next2...)
			out = append(out, tbl[rows[i+1][1]:]...)
			return out
		}
		// 也可能是同行：label 后一格
		if bytes.Contains(row, []byte(">"+label+"<")) {
			return setCellAfterLabel(row, label, value)
		}
	}
	return tbl
}

var tcRe = regexp.MustCompile(`(?s)<w:tc>.*?</w:tc>`)

func cellTextOfRow(row []byte, idx int) string {
	cells := tcRe.FindAllSubmatchIndex(row, -1)
	if idx >= len(cells) {
		return ""
	}
	cell := row[cells[idx][0]:cells[idx][1]]
	var sb bytes.Buffer
	for _, m := range wtRe.FindAllSubmatch(cell, -1) {
		sb.Write(m[1])
	}
	return sb.String()
}

// setFirstCellText 替换行内第一个 tc 的全部 w:t 为 value。
func setFirstCellText(row []byte, value string) []byte {
	loc := tcRe.FindSubmatchIndex(row)
	if loc == nil {
		return row
	}
	cell := row[loc[0]:loc[1]]
	cell2 := setCellText(cell, value)
	out := append([]byte{}, row[:loc[0]]...)
	out = append(out, cell2...)
	out = append(out, row[loc[1]:]...)
	return out
}

var paraOpenRe = regexp.MustCompile(`<w:p(?:>| [^>]*>)`)
var pPrCloseRe = regexp.MustCompile(`</w:pPr>`)
var anyRPrRe = regexp.MustCompile(`(?s)<w:rPr>.*?</w:rPr>`)

// firstRPrIn 取格内第一个 rPr（run 的优先，其次 pPr 里的段落标记 rPr）——空格注入时继承格式用。
func firstRPrIn(cell []byte) []byte {
	// 先找 run 级（在 <w:r> 内的）
	for _, m := range anyRPrRe.FindAllIndex(cell, -1) {
		if bytes.Contains(cell[maxIntB(0, m[0]-40):m[0]], []byte("<w:r")) &&
			!bytes.Contains(cell[maxIntB(0, m[0]-40):m[0]], []byte("<w:pPr")) {
			return cell[m[0]:m[1]]
		}
	}
	// 回落 pPr 内的 rPr（段落标记格式）
	if m := anyRPrRe.FindIndex(cell); m != nil {
		return cell[m[0]:m[1]]
	}
	return nil
}

func maxIntB(a, b int) int {
	if a > b {
		return a
	}
	return b
}

func setCellText(cell []byte, value string) []byte {
	loc := wtRe.FindSubmatchIndex(cell)
	if loc == nil {
		// 无 w:t：在第一个段落里加 run。
		// 插入点必须在 <w:p ...> 完整开标签（含属性）之后，且在 </w:pPr> 之后
		// （pPr 必须是段落首子元素）——只匹配到 "<w:p " 会把 run 插进属性区打碎 XML。
		ploc := paraOpenRe.FindSubmatchIndex(cell)
		if ploc == nil {
			return cell
		}
		at := ploc[1]
		if m := pPrCloseRe.FindIndex(cell[at:]); m != nil {
			at += m[1]
		}
		// 继承格内已有 rPr（pPr/rPr 或任一 run/rPr）——空格插入裸 run 会丢字号字体
		rpr := firstRPrIn(cell)
		run := []byte(`<w:r>`)
		if len(rpr) > 0 {
			run = append(run, rpr...)
		}
		run = append(run, []byte(fmt.Sprintf(`<w:t xml:space="preserve">%s</w:t></w:r>`, xmlEscape(value)))...)
		out := append([]byte{}, cell[:at]...)
		out = append(out, run...)
		out = append(out, cell[at:]...)
		return out
	}
	// 替换第一个 w:t 为新值，清空其余 w:t 内容（多 run 拆分防尾巴）
	out := append([]byte{}, cell[:loc[2]]...)
	out = append(out, []byte(xmlEscape(value))...)
	out = append(out, clearSubsequentWT(cell[loc[3]:])...)
	return out
}

// clearSubsequentWT 将片段内所有 w:t 的内容清空（保留开闭标签）。
func clearSubsequentWT(seg []byte) []byte {
	wtOpen := regexp.MustCompile(`<w:t(?:>| [^>]*/?>)`)
	closeTag := []byte(`</w:t>`)
	var out []byte
	last := 0
	for _, m := range wtOpen.FindAllSubmatchIndex(seg, -1) {
		e := bytes.Index(seg[m[1]:], closeTag)
		if e < 0 {
			continue
		}
		e += m[1]
		out = append(out, seg[last:m[1]]...)
		last = e
	}
	out = append(out, seg[last:]...)
	return out
}

func setCellAfterLabel(row []byte, label, value string) []byte {
	cells := tcRe.FindAllSubmatchIndex(row, -1)
	for i := 0; i+1 < len(cells); i++ {
		var sb bytes.Buffer
		for _, m := range wtRe.FindAllSubmatch(row[cells[i][0]:cells[i][1]], -1) {
			sb.Write(m[1])
		}
		if sb.String() == label {
			cell := row[cells[i+1][0]:cells[i+1][1]]
			cell2 := setCellText(cell, value)
			out := append([]byte{}, row[:cells[i+1][0]]...)
			out = append(out, cell2...)
			out = append(out, row[cells[i+1][1]:]...)
			return out
		}
	}
	return row
}

// ---- 摘要表 ----

// ResetSummary 清空摘要表数据行（表头含"问题描述"），并把首数据行留作样式模板。
func (d *Document) ResetSummary() bool {
	x := d.XML()
	tblRe := regexp.MustCompile(`(?s)<w:tbl>.*?</w:tbl>`)
	for _, m := range tblRe.FindAllSubmatchIndex(x, -1) {
		tbl := x[m[0]:m[1]]
		if !bytes.Contains(tbl, []byte("问题描述")) {
			continue
		}
		rows := trRe.FindAllSubmatchIndex(tbl, -1)
		if len(rows) < 2 {
			return true
		}
		// 首数据行存为样式模板（追加行克隆它：字号/字体/底色与模板一致）
		d.summaryStyleRow = append([]byte{}, tbl[rows[1][0]:rows[1][1]]...)
		// 删除第 2 行起（含表头后全部）
		newTbl := append([]byte{}, tbl[:rows[1][0]]...)
		newTbl = append(newTbl, tbl[rows[len(rows)-1][1]:]...)
		out := append([]byte{}, x[:m[0]]...)
		out = append(out, newTbl...)
		out = append(out, x[m[1]:]...)
		d.SetXML(out)
		return true
	}
	return false
}

// AppendSummaryRow 克隆模板首数据行为模板追加一行（样式原生一致；高级别红字）。
func (d *Document) AppendSummaryRow(seq, desc, section, level string) {
	if len(d.summaryStyleRow) == 0 {
		return
	}
	red := level == "高"
	fill := func(tr []byte, col int, val string) []byte {
		cells := tcRe.FindAllSubmatchIndex(tr, -1)
		if col >= len(cells) {
			return tr
		}
		cell := tr[cells[col][0]:cells[col][1]]
		cell2 := setCellTextStyled(cell, val, red && (col == 1 || col == 3))
		out := append([]byte{}, tr[:cells[col][0]]...)
		out = append(out, cell2...)
		return append(out, tr[cells[col][1]:]...)
	}
	newRow := append([]byte{}, d.summaryStyleRow...)
	newRow = fill(newRow, 0, seq)
	newRow = fill(newRow, 1, desc)
	newRow = fill(newRow, 2, section)
	newRow = fill(newRow, 3, level)

	x := d.XML()
	tblRe := regexp.MustCompile(`(?s)<w:tbl>.*?</w:tbl>`)
	for _, m := range tblRe.FindAllSubmatchIndex(x, -1) {
		tbl := x[m[0]:m[1]]
		if !bytes.Contains(tbl, []byte("问题描述")) {
			continue
		}
		rows := trRe.FindAllSubmatchIndex(tbl, -1)
		if len(rows) == 0 {
			return
		}
		end := rows[len(rows)-1][1]
		newTbl := append([]byte{}, tbl[:end:end]...)
		newTbl = append(newTbl, newRow...)
		newTbl = append(newTbl, tbl[end:]...)
		out := append([]byte{}, x[:m[0]:m[0]]...)
		out = append(out, newTbl...)
		out = append(out, x[m[1]:]...)
		d.SetXML(out)
		return
	}
}

// replaceSeqRow 把模板行的 4 个 tc 文本依次替换。
func replaceSeqRow(tr []byte, vals ...string) []byte {
	cells := tcRe.FindAllSubmatchIndex(tr, -1)
	out := append([]byte{}, tr[:0]...)
	last := 0
	for i := 0; i < len(cells) && i < len(vals); i++ {
		cell := tr[cells[i][0]:cells[i][1]]
		cell2 := setCellText(cell, vals[i])
		out = append(out, tr[last:cells[i][0]]...)
		out = append(out, cell2...)
		last = cells[i][1]
	}
	out = append(out, tr[last:]...)
	return out
}

// ReplaceFill 全文档替换单元格底色（模板遗留配色统一）。
func (d *Document) ReplaceFill(from, to string) {
	x := d.XML()
	x = bytes.ReplaceAll(x, []byte(`w:fill="`+from+`"`), []byte(`w:fill="`+to+`"`))
	d.SetXML(x)
}

// ---- 孤儿 media 清理（先删 rels 条目再删文件，其他部件 rels 不动） ----

func (d *Document) StripOrphanMedia() {
	x := d.XML()
	used := map[string]bool{}
	for _, m := range regexp.MustCompile(`r:(?:embed|id|link)="(rId\d+)"`).FindAllStringSubmatch(string(x), -1) {
		used[m[1]] = true
	}
	relsKey := "word/_rels/document.xml.rels"
	rels := string(d.Files[relsKey])
	dropped := map[string]bool{}
	keep := func(m []string) string {
		// m: 完整 Relationship 标签
		tag := m[0]
		rid := regexp.MustCompile(`Id="(rId\d+)"`).FindStringSubmatch(tag)
		tgt := regexp.MustCompile(`Target="([^"]+)"`).FindStringSubmatch(tag)
		if rid != nil && tgt != nil && strings.Contains(tgt[1], "media/") && !used[rid[1]] {
			dropped["word/"+strings.TrimPrefix(tgt[1], "/")] = true
			return ""
		}
		return tag
	}
	var sb strings.Builder
	last := 0
	for _, m := range regexp.MustCompile(`<Relationship\b[^>]*/>`).FindAllStringIndex(rels, -1) {
		sb.WriteString(rels[last:m[0]])
		sb.WriteString(keep([]string{rels[m[0]:m[1]]}))
		last = m[1]
	}
	sb.WriteString(rels[last:])
	d.Files[relsKey] = []byte(sb.String())
	// 其他部件 rels 引用的 media 保留
	for name, data := range d.Files {
		if strings.HasSuffix(name, ".rels") && name != relsKey {
			for _, m := range regexp.MustCompile(`Target="([^"]*media/[^"]+)"`).FindAllStringSubmatch(string(data), -1) {
				delete(dropped, "word/"+strings.TrimPrefix(m[1], "/"))
			}
		}
	}
	for name := range dropped {
		delete(d.Files, name)
	}
	var order []string
	for _, n := range d.Order {
		if _, ok := d.Files[n]; ok {
			order = append(order, n)
		}
	}
	d.Order = order
}
