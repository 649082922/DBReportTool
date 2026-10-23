// 判定表壳处理。
// 方案B3（当前）：SlimJudgeShells 拆壳换判定条——数据表前移，每节跟一条通栏判定条（状态/建议 + 判断标准）；
// 按规则计算值回填 状态/建议 两行（判断标准维持模板口径），异常状态红字。
// 方案A（备用）：StripJudgeShells 整壳拆除，改由 AppendAnalysis 补一行"分析："结论。
package docx

import (
	"bytes"
	"fmt"
	"html"
	"math"
	"regexp"
	"strings"
)

var hasJudge = regexp.MustCompile(`判断标准`)

// StripJudgeShells 拆除全部判定表壳（含“判断标准”的表格）。
// conclusions: 节名关键词 -> 分析文字（无匹配时用通用结论）。
// 返回拆除数量。
func (d *Document) StripJudgeShells(conclusions map[string]string) int {
	x := d.XML()
	n := 0
	// 深度配对切出全部顶层 <w:tbl>，含"判断标准"的整壳替换为其嵌套数据内容
	var out []byte
	i := 0
	last := 0
	for i < len(x) {
		if !bytes.HasPrefix(x[i:], []byte("<w:tbl>")) {
			i++
			continue
		}
		// 找配对闭合
		depth := 0
		j := i
		end := -1
		for j < len(x) {
			if bytes.HasPrefix(x[j:], []byte("<w:tbl>")) {
				depth++
				j += 7
			} else if bytes.HasPrefix(x[j:], []byte("</w:tbl>")) {
				depth--
				j += 8
				if depth == 0 {
					end = j
					break
				}
			} else {
				j++
			}
		}
		if end < 0 {
			break
		}
		tbl := x[i:end]
		if hasJudge.Match(tbl) {
			out = append(out, x[last:i]...)
			out = append(out, extractInner(tbl)...)
			last = end
			n++
		}
		i = end
	}
	out = append(out, x[last:]...)
	d.SetXML(out)
	_ = conclusions
	return n
}

// extractInner 抽出判定表里嵌套的数据表（我们引擎插入的）与图片段。
func extractInner(tbl []byte) []byte {
	// 嵌套表：非最外层的 <w:tbl>（找第二层）
	var out []byte
	depth := 0
	i := 0
	startInner := -1
	for i < len(tbl) {
		if bytes.HasPrefix(tbl[i:], []byte("<w:tbl>")) {
			depth++
			if depth == 2 && startInner < 0 {
				startInner = i
			}
			i += 7
			continue
		}
		if bytes.HasPrefix(tbl[i:], []byte("</w:tbl>")) {
			depth--
			if depth == 1 && startInner >= 0 {
				out = append(out, tbl[startInner:i+8]...)
				startInner = -1
			}
			i += 8
			continue
		}
		i++
	}
	// 图片段落（w:drawing 所在 <w:p>）——保留
	if bytes.Contains(tbl, []byte("<w:drawing")) {
		out = append(out, extractDrawingParas(tbl)...)
	}
	// "注："说明段（如切换矩阵的边界天尾注）——保留
	out = append(out, extractNoteParas(tbl)...)
	return out
}

// extractNoteParas 抽出含"注："文本的说明段。
func extractNoteParas(tbl []byte) []byte {
	var out []byte
	for _, m := range paraRe.FindAll(tbl, -1) {
		if bytes.Contains(m, []byte(">注：")) {
			out = append(out, m...)
		}
	}
	return out
}

var paraRe = regexp.MustCompile(`(?s)<w:p[ >].*?</w:p>`)

func extractDrawingParas(tbl []byte) []byte {
	var out []byte
	for _, m := range paraRe.FindAll(tbl, -1) {
		if bytes.Contains(m, []byte("<w:drawing")) {
			out = append(out, m...)
		}
	}
	return out
}

// ---- 方案B：判定壳回填 ----

// JudgeFill 一个判定壳的回填值。
type JudgeFill struct {
	Status   string
	Desc     string // 异常细节（含具体对象，如"节点二 /oracle(97%)"）
	Advice   string // 空则写"无"
	Abnormal bool   // 状态红字
}

// SlimJudgeShells 判定壳瘦身（全覆盖）：拆除"检查内容"包裹行（其内数据表/图前移为正文），
// 全部壳保留 判断标准 + 状态/建议（合并行）两行小表——规则命中的节回填计算值（异常红字），
// 未命中的节沿用模板自带的 状态/建议 值合并。
// 返回成功回填的节名集合（未命中的节由调用方走 AppendAnalysis 兜底）。
func (d *Document) SlimJudgeShells(bySection map[string]JudgeFill) map[string]bool {
	filled := map[string]bool{}
	x := d.XML()
	// 表区间（标题只认正文，表内段不算）
	type iv struct{ a, b int }
	var tblIvs []iv
	{
		depth := 0
		start := -1
		for j := 0; j < len(x); j++ {
			if bytes.HasPrefix(x[j:], []byte("<w:tbl>")) {
				if depth == 0 {
					start = j
				}
				depth++
				j += 6
			} else if bytes.HasPrefix(x[j:], []byte("</w:tbl>")) {
				depth--
				j += 7
				if depth == 0 && start >= 0 {
					tblIvs = append(tblIvs, iv{start, j})
					start = -1
				}
			}
		}
	}
	inTbl := func(p int) bool {
		for _, t := range tblIvs {
			if p >= t.a && p < t.b {
				return true
			}
		}
		return false
	}
	// 节标题序列（跳过 TOC 域与表内段）
	type hpos struct {
		pos  int
		text string
	}
	var heads []hpos
	for _, m := range paraRe.FindAllSubmatchIndex(x, -1) {
		if inTbl(m[0]) {
			continue
		}
		seg := x[m[0]:m[1]]
		if bytes.Contains(seg, []byte("PAGEREF")) || bytes.Contains(seg, []byte("instrText")) {
			continue
		}
		if !headingStyleRe.Match(seg) {
			continue
		}
		var sb bytes.Buffer
		for _, t := range wtRe.FindAllSubmatch(seg, -1) {
			sb.Write(t[1])
		}
		if s := normHeading(sb.String()); s != "" {
			heads = append(heads, hpos{m[0], s})
		}
	}
	var out []byte
	last := 0
	hi := 0
	curHead := ""
	i := 0
	for i < len(x) {
		if !bytes.HasPrefix(x[i:], []byte("<w:tbl>")) {
			i++
			continue
		}
		depth, j, end := 0, i, -1
		for j < len(x) {
			if bytes.HasPrefix(x[j:], []byte("<w:tbl>")) {
				depth++
				j += 7
			} else if bytes.HasPrefix(x[j:], []byte("</w:tbl>")) {
				depth--
				j += 8
				if depth == 0 {
					end = j
					break
				}
			} else {
				j++
			}
		}
		if end < 0 {
			break
		}
		tbl := x[i:end]
		if hasJudge.Match(tbl) {
			for hi < len(heads) && heads[hi].pos < i {
				curHead = heads[hi].text
				hi++
			}
			inner := extractInner(tbl)
			criterion, st, ad := shellParts(tbl)
			merged, abnormal := combinePlain(st, ad), strings.Contains(st, "异常")
			if fill, ok := bySection[curHead]; ok {
				merged, abnormal = combineRule(fill), fill.Abnormal
				filled[curHead] = true
			}
			out = append(out, x[last:i]...)
			out = append(out, inner...)
			out = append(out, judgmentStripXML(fixCriterionTypos(criterion), merged, stripAccent(merged, abnormal))...)
			last = end
		}
		i = end
	}
	out = append(out, x[last:]...)
	d.SetXML(out)
	return filled
}

// AlignTemplateTables 归一模板静态表与正文引擎表的左右边缘：
// 引擎表渲染基线 = 左 57.75pt / 右 543.70pt（9719 缇通栏，ind=0）；
// 模板静态表（ind=-5 族）实测左缘 54.1pt → ind 补 +73 缇并按比例缩放至通栏。
// SCN 旧表（ind=-52 族）只对齐左缘。封面表（ind=108/70）不动。
func (d *Document) AlignTemplateTables() {
	x := d.XML()
	var out []byte
	last := 0
	i := 0
	for i < len(x) {
		if !bytes.HasPrefix(x[i:], []byte("<w:tbl>")) {
			i++
			continue
		}
		end := matchTblEnd(x, i)
		if end < 0 {
			break
		}
		tbl := x[i:end]
		if t2, ok := alignOneTable(tbl); ok {
			out = append(out, x[last:i]...)
			out = append(out, t2...)
			last = end
		}
		i = end
	}
	if last == 0 {
		return
	}
	out = append(out, x[last:]...)
	d.SetXML(out)
}

var (
	tblWRe     = regexp.MustCompile(`<w:tblW w:w="(-?\d+)" w:type="dxa"/>`)
	gridColWRe = regexp.MustCompile(`<w:gridCol w:w="(\d+)"/>`)
	tcWDxaRe   = regexp.MustCompile(`<w:tcW w:w="(\d+)" w:type="dxa"/>`)
	tblIndRe   = regexp.MustCompile(`<w:tblInd w:w="(-?\d+)" w:type="dxa"/>`)
	attrNumRe  = regexp.MustCompile(`w:w="-?\d+"`)
)

// alignOneTable 命中标记的模板静态表做几何归一，返回（新表, 是否改动）。
// 匹配用去标签全文（表头文字常被 XML run 切开，裸 Contains 匹配不到）。
func alignOneTable(tbl []byte) ([]byte, bool) {
	pt := plainText(tbl)
	// SCN 旧数据表（表头 "SCN Value"）：只对齐左缘
	// 实测：ind=-52→54.9，ind=5→60.3，ind=-22→59.0 → 目标 57.75 → ind=-47
	// 不能用 "Headroom" 判——1-1/摘要表的说明列也含 "SCN Headroom=..."
	if strings.Contains(pt, "SCN Value") && !strings.Contains(pt, "判断标准") {
		return setTblInd(tbl, -47), true
	}
	hit := strings.Contains(pt, "IP地址") && strings.Contains(pt, "内存") // §2.2 基本信息表
	if !hit {
		for _, m := range []string{"检查类目", "问题描述", "具体检查内容"} {
			if strings.Contains(pt, m) {
				hit = true
				break
			}
		}
	}
	if !hit {
		return tbl, false
	}
	const targetW = 9719
	wm := tblWRe.FindSubmatch(tbl)
	if wm == nil {
		return tbl, false
	}
	curW := 0
	fmt.Sscanf(string(wm[1]), "%d", &curW)
	if curW <= 0 {
		return tbl, false
	}
	f := float64(targetW) / float64(curW)
	scaleAttr := func(tag []byte) []byte {
		m := regexp.MustCompile(`w:w="(-?\d+)"`).FindSubmatch(tag)
		if m == nil {
			return tag
		}
		var n int
		fmt.Sscanf(string(m[1]), "%d", &n)
		nv := int(math.Round(float64(n) * f))
		return attrNumRe.ReplaceAll(tag, []byte(fmt.Sprintf(`w:w="%d"`, nv)))
	}
	t2 := gridColWRe.ReplaceAllFunc(tbl, scaleAttr)
	t2 = tcWDxaRe.ReplaceAllFunc(t2, scaleAttr)
	t2 = tblWRe.ReplaceAll(t2, []byte(fmt.Sprintf(`<w:tblW w:w="%d" w:type="dxa"/>`, targetW)))
	// ind 校准（W 锁定 9719 后实测）：ind=1 渲染 59.8pt，目标 57.75 → 每缇约 1:1 → ind=-40
	return setTblInd(t2, -40), true
}

// setTblInd 设置/替换 tblInd（无则插在 tblW 之后）。
func setTblInd(tbl []byte, ind int) []byte {
	ni := []byte(fmt.Sprintf(`<w:tblInd w:w="%d" w:type="dxa"/>`, ind))
	if tblIndRe.Match(tbl) {
		return tblIndRe.ReplaceAll(tbl, ni)
	}
	if w := tblWRe.FindIndex(tbl); w != nil {
		at := w[1]
		out := append([]byte{}, tbl[:at]...)
		out = append(out, ni...)
		return append(out, tbl[at:]...)
	}
	return tbl
}

// AdjustSummaryTable 调问题摘要表（表头含"问题描述"+"相关章节"）列宽：
// 序号收窄、相关章节加宽，容纳"3.1.2.文件系统使用情况"式全章节名。须在 AlignTemplateTables 之后调用。
func (d *Document) AdjustSummaryTable() {
	x := d.XML()
	i := 0
	for i < len(x) {
		if !bytes.HasPrefix(x[i:], []byte("<w:tbl>")) {
			i++
			continue
		}
		end := matchTblEnd(x, i)
		if end < 0 {
			return
		}
		tbl := x[i:end]
		if bytes.Contains(tbl, []byte("问题描述")) && bytes.Contains(tbl, []byte("相关章节")) {
			out := append([]byte{}, x[:i]...)
			out = append(out, resizeSummaryCols(tbl)...)
			out = append(out, x[end:]...)
			d.SetXML(out)
			return
		}
		i = end
	}
}

// summaryCols 序号/问题描述/相关章节/问题级别（合计 9719 通栏）。
var summaryCols = []int{500, 4700, 3219, 1300}

func resizeSummaryCols(tbl []byte) []byte {
	gi := 0
	t2 := gridColWRe.ReplaceAllFunc(tbl, func(m []byte) []byte {
		if gi >= len(summaryCols) {
			return m
		}
		w := summaryCols[gi]
		gi++
		return []byte(fmt.Sprintf(`<w:gridCol w:w="%d"/>`, w))
	})
	// 表头行前 4 个 dxa tcW 同步
	ti := 0
	t2 = tcWDxaRe.ReplaceAllFunc(t2, func(m []byte) []byte {
		if ti >= len(summaryCols) {
			return m
		}
		w := summaryCols[ti]
		ti++
		return []byte(fmt.Sprintf(`<w:tcW w:w="%d" w:type="dxa"/>`, w))
	})
	// 固定布局保证列宽确定生效
	if !bytes.Contains(t2, []byte("<w:tblLayout")) {
		if w := tblWRe.FindIndex(t2); w != nil {
			at := w[1]
			nv := append([]byte{}, t2[:at]...)
			nv = append(nv, []byte(`<w:tblLayout w:type="fixed"/>`)...)
			t2 = append(nv, t2[at:]...)
		}
	}
	return t2
}

// directSpans 返回 seg 内"直接"子元素区间：仅取嵌套表深度为 want 的 openTag..closeTag
// （跳过嵌套表内部的同名元素，避免非贪婪正则切出跨层缝合区间）。
// want：行在表 seg 内为 1（容器自身 <w:tbl> 使深度从 0 升 1）；格在行 seg 内为 0。
// openTag 须含边界（如 "<w:tc>"）；行用 "<w:tr" 自动校验后随字符（> 或空格），防误配 <w:trPr>。
func directSpans(seg []byte, openTag, closeTag string, want int) [][2]int {
	var out [][2]int
	closeLen := len(closeTag)
	tagBoundary := func(at int) bool {
		if strings.HasSuffix(openTag, ">") {
			return true
		}
		c := seg[at]
		return c == '>' || c == ' '
	}
	depth := 0
	i := 0
	for i < len(seg) {
		if bytes.HasPrefix(seg[i:], []byte("<w:tbl>")) {
			depth++
			i += 7
			continue
		}
		if bytes.HasPrefix(seg[i:], []byte("</w:tbl>")) {
			depth--
			i += 8
			continue
		}
		if depth == want && bytes.HasPrefix(seg[i:], []byte(openTag)) && tagBoundary(i+len(openTag)) {
			start := i
			j := i
			d := 0
			for j < len(seg) {
				if bytes.HasPrefix(seg[j:], []byte("<w:tbl>")) {
					d++
					j += 7
				} else if bytes.HasPrefix(seg[j:], []byte("</w:tbl>")) {
					d--
					j += 8
				} else if d == 0 && bytes.HasPrefix(seg[j:], []byte(closeTag)) {
					out = append(out, [2]int{start, j + closeLen})
					break
				} else {
					j++
				}
			}
			i = j // 推进（j 可能 == len(seg)，外层循环自然结束）
			continue
		}
		i++
	}
	return out
}

// directRows 表内直接行区间（不含嵌套表内部的行）。
func directRows(tbl []byte) [][2]int {
	return directSpans(tbl, "<w:tr", "</w:tr>", 1)
}

// directCells 行内直接格区间（不含嵌套表内部的格）。
func directCells(row []byte) [][2]int {
	return directSpans(row, "<w:tc>", "</w:tc>", 0)
}

// judgmentStripXML 判定条：通栏两行小表——
// 行1 状态/建议（加粗、按状态着色）、行2 判断标准（小号灰字、编号条款分行）。
// accent 色值贯穿两行左侧色条（红 990000 / 橙 E36C09 / 蓝 0066CC），固定通栏宽，外圈与数据表同款 outset 细框。
// 前置小间距段防与上方数据表贴死/相邻表合并。
func judgmentStripXML(criterion, merged, accent string) []byte {
	const width = 9020 // 与模板数据表同宽（dxa）
	var b bytes.Buffer
	// 间距段（6pt 小空段，keepNext 与判定条同页）
	b.WriteString(`<w:p><w:pPr><w:keepNext/><w:spacing w:before="0" w:after="0" w:line="120" w:lineRule="exact"/><w:rPr><w:sz w:val="4"/></w:rPr></w:pPr></w:p>`)
	b.WriteString(`<w:tbl><w:tblPr>`)
	fmt.Fprintf(&b, `<w:tblW w:w="%d" w:type="dxa"/>`, width)
	// 左侧粗色条(sz18)中心落在表框线上会外扩约2pt，缩进40缇补回，与数据表左边框对齐
	b.WriteString(`<w:tblInd w:w="40" w:type="dxa"/>`)
	b.WriteString(`<w:tblBorders><w:top w:val="outset" w:sz="6" w:space="0" w:color="auto"/><w:bottom w:val="outset" w:sz="6" w:space="0" w:color="auto"/><w:right w:val="outset" w:sz="6" w:space="0" w:color="auto"/></w:tblBorders>`)
	b.WriteString(`<w:tblLayout w:type="fixed"/><w:tblCellMar><w:top w:w="30" w:type="dxa"/><w:left w:w="80" w:type="dxa"/><w:bottom w:w="30" w:type="dxa"/><w:right w:w="80" w:type="dxa"/></w:tblCellMar></w:tblPr>`)
	fmt.Fprintf(&b, `<w:tblGrid><w:gridCol w:w="%d"/></w:tblGrid>`, width)
	// 行1：状态/建议
	fmt.Fprintf(&b, `<w:tr><w:tc><w:tcPr><w:tcW w:w="%d" w:type="dxa"/><w:tcBorders><w:left w:val="single" w:sz="18" w:space="0" w:color="%s"/></w:tcBorders><w:shd w:val="clear" w:fill="F5F8FC"/></w:tcPr><w:p><w:pPr><w:spacing w:before="0" w:after="0"/></w:pPr><w:r><w:rPr><w:b/><w:sz w:val="18"/><w:szCs w:val="18"/><w:color w:val="%s"/></w:rPr><w:t xml:space="preserve">状态/建议：%s</w:t></w:r></w:p></w:tc></w:tr>`, width, accent, accent, xmlEscape(merged))
	// 行2：判断标准（编号条款分行，悬挂缩进对齐到文字起点）
	fmt.Fprintf(&b, `<w:tr><w:tc><w:tcPr><w:tcW w:w="%d" w:type="dxa"/><w:tcBorders><w:left w:val="single" w:sz="18" w:space="0" w:color="%s"/></w:tcBorders><w:shd w:val="clear" w:fill="FFFFFF"/></w:tcPr><w:p><w:pPr><w:spacing w:before="0" w:after="0"/><w:ind w:left="800" w:hanging="800"/></w:pPr><w:r><w:rPr><w:sz w:val="16"/><w:szCs w:val="16"/><w:color w:val="595959"/></w:rPr><w:t xml:space="preserve">判断标准：</w:t></w:r>`, width, accent)
	for i, line := range criterionLines(criterion) {
		if i > 0 {
			b.WriteString(`<w:r><w:rPr><w:sz w:val="16"/><w:szCs w:val="16"/><w:color w:val="595959"/></w:rPr><w:br/></w:r>`)
		}
		fmt.Fprintf(&b, `<w:r><w:rPr><w:sz w:val="16"/><w:szCs w:val="16"/><w:color w:val="595959"/></w:rPr><w:t xml:space="preserve">%s</w:t></w:r>`, xmlEscape(line))
	}
	b.WriteString(`</w:p></w:tc></w:tr></w:tbl><w:p/>`)
	return b.Bytes()
}

// fixCriterionTypos 修模板判定文案的历史拼写错（EORRE/INAVLID/asmadin）。
func fixCriterionTypos(s string) string {
	s = strings.ReplaceAll(s, "EORRE", "ERROR")
	s = strings.ReplaceAll(s, "INAVLID", "INVALID")
	s = strings.ReplaceAll(s, "asmadin", "asmadmin")
	s = strings.ReplaceAll(s, "asmdin", "asmadmin")
	return s
}

// stripAccent 判定条色档：异常红 / 风险词橙 / 其余蓝。
func stripAccent(merged string, abnormal bool) string {
	if abnormal || strings.Contains(merged, "异常") {
		return "990000"
	}
	for _, kw := range []string{"较低", "不足", "较多", "升级", "超"} {
		if strings.Contains(merged, kw) {
			return "E36C09"
		}
	}
	return "0066CC"
}

// criterionLines 编号条款（"1.xx2.yy3.zz"）按编号拆行；无编号则原样一行。
func criterionLines(c string) []string {
	if c == "" {
		return []string{"—"}
	}
	var idx []int
	for i := 0; i < len(c); i++ {
		if c[i] >= '2' && c[i] <= '9' && i+1 < len(c) && c[i+1] == '.' {
			if i == 0 || (c[i-1] >= '0' && c[i-1] <= '9') {
				continue // 行首不拆；前邻数字视为小数
			}
			idx = append(idx, i)
		}
	}
	if len(idx) == 0 {
		return []string{c}
	}
	lines := []string{c[:idx[0]]}
	for j, p := range idx {
		end := len(c)
		if j+1 < len(idx) {
			end = idx[j+1]
		}
		lines = append(lines, c[p:end])
	}
	return lines
}

// combineRule 规则结果的合并文案：异常带具体对象与建议；
// 正常且描述里有数值的带上数值（如"正常，最近备份集 2026-09-28"），泛化描述只留状态词。
func combineRule(f JudgeFill) string {
	if f.Status == "异常" {
		a := f.Advice
		if a == "" {
			a = "无"
		}
		a = strings.TrimPrefix(a, "建议") // 防止"建议：建议扩展…"重字
		if f.Desc != "" {
			return "异常，" + f.Desc + "。建议：" + a
		}
		return "异常，建议：" + a
	}
	if f.Status == "正常" && hasDigitStr(f.Desc) {
		d := strings.TrimSuffix(f.Desc, "，正常")
		d = strings.TrimSuffix(d, "，正常。")
		d = strings.TrimPrefix(d, "备份正常，")
		if d != "" && !strings.HasSuffix(d, "正常") {
			return "正常，" + d
		}
	}
	return f.Status
}

func hasDigitStr(s string) bool {
	for _, c := range s {
		if c >= '0' && c <= '9' {
			return true
		}
	}
	return false
}

// shellParts 读壳表模板自带的 判断标准/状态/建议 值。
func shellParts(tbl []byte) (criterion, st, ad string) {
	for _, loc := range directRows(tbl) {
		row := tbl[loc[0]:loc[1]]
		cells := directCells(row)
		if len(cells) < 2 {
			continue
		}
		switch plainText(row[cells[0][0]:cells[0][1]]) {
		case "判断标准":
			criterion = plainText(row[cells[1][0]:cells[1][1]])
		case "状态":
			st = plainText(row[cells[1][0]:cells[1][1]])
		case "建议":
			ad = plainText(row[cells[1][0]:cells[1][1]])
		}
	}
	return criterion, st, ad
}

// combinePlain 模板值的合并文案：状态 + 有意义的建议。
func combinePlain(st, ad string) string {
	if st == "" {
		return "无"
	}
	if ad != "" && ad != "无" {
		return st + "，" + ad
	}
	return st
}

// plainText 取片段内全部 w:t 文本（反转义 XML 实体，防模板里的 &gt; 等二次转义成乱码）。
func plainText(seg []byte) string {
	var sb strings.Builder
	for _, m := range wtRe.FindAllSubmatch(seg, -1) {
		sb.Write(m[1])
	}
	return html.UnescapeString(sb.String())
}

var (
	runOpenRe = regexp.MustCompile(`<w:r>|<w:r [^>]*>`)
	colorRe   = regexp.MustCompile(`<w:color [^>]*/>`)
)

// setCellTextStyled 替换单元格文本，red 时首 run 红字（990000）。
func setCellTextStyled(cell []byte, value string, red bool) []byte {
	c := setCellText(cell, value)
	if !red {
		return c
	}
	c = colorRe.ReplaceAll(c, []byte(""))
	ri := runOpenRe.FindSubmatchIndex(c)
	if ri == nil {
		return c
	}
	runSeg := c[ri[1]:]
	limit := len(runSeg)
	if ti := bytes.Index(runSeg, []byte("<w:t")); ti >= 0 {
		limit = ti
	}
	color := []byte(`<w:color w:val="990000"/>`)
	if p := bytes.Index(runSeg[:limit], []byte("<w:rPr>")); p >= 0 {
		at := ri[1] + p + len("<w:rPr>")
		out := append([]byte{}, c[:at]...)
		out = append(out, color...)
		return append(out, c[at:]...)
	}
	at := ri[1]
	out := append([]byte{}, c[:at]...)
	out = append(out, []byte("<w:rPr>")...)
	out = append(out, color...)
	out = append(out, []byte("</w:rPr>")...)
	return append(out, c[at:]...)
}

var headingNumPrefix = regexp.MustCompile(`^[\s0-9.、．]+`)

// normHeading 归一节标题：去编号前缀与首尾空白。
func normHeading(s string) string {
	return strings.TrimSpace(headingNumPrefix.ReplaceAllString(s, ""))
}

// AppendAnalysis 在指定节标题后追加一行“分析：”结论段。
// 节定位：标题段落文本包含 section 关键词。
func (d *Document) AppendAnalysis(section, text string) bool {
	x := d.XML()
	// 找标题段（含节名且是 Heading 样式）
	loc := findHeadingAfter(x, section)
	if loc < 0 {
		return false
	}
	p := fmt.Sprintf(`<w:p><w:pPr><w:spacing w:before="60" w:after="60"/></w:pPr><w:r><w:rPr><w:b/><w:color w:val="336699"/></w:rPr><w:t xml:space="preserve">分析：%s</w:t></w:r></w:p>`, escapeXMLText(text))
	out := append([]byte{}, x[:loc]...)
	out = append(out, []byte(p)...)
	out = append(out, x[loc:]...)
	d.SetXML(out)
	return true
}

// findHeadingAfter 找包含 section 的标题段的结束位置（在其后插入）。
// 跳过 TOC 域内的段落（含 PAGEREF/instrText 特征），否则刷新目录会清掉分析行。
func findHeadingAfter(x []byte, section string) int {
	for _, m := range paraRe.FindAllIndex(x, -1) {
		seg := x[m[0]:m[1]]
		if bytes.Contains(seg, []byte("PAGEREF")) || bytes.Contains(seg, []byte("instrText")) {
			continue // TOC 域
		}
		if bytes.Contains(seg, []byte(section)) {
			if headingStyleRe.Match(seg) {
				return m[1]
			}
		}
	}
	return -1
}

var headingStyleRe = regexp.MustCompile(`<w:pStyle w:val="(?:Heading|\d)`)

func escapeXMLText(s string) string {
	r := bytes.NewBuffer(nil)
	for _, c := range s {
		switch c {
		case '&':
			r.WriteString("&amp;")
		case '<':
			r.WriteString("&lt;")
		case '>':
			r.WriteString("&gt;")
		default:
			r.WriteRune(c)
		}
	}
	return r.String()
}

// RemoveTemplateSCNTable 删除模板残留的 SCN 旧值小表（含 "SCN Report" 文本且非我们生成的表）。
// 壳（含"判断标准"的判定表壳）不删——SCN 壳检查内容格自带 "SCN Report" 题注，
// 整壳删除会连带杀掉已插入的新表；壳内旧三元组由 UpdateSCNShell 覆写。
func (d *Document) RemoveTemplateSCNTable() {
	d.RemoveTemplateMetricTables("SCN Report")
}

// RemoveTemplateMetricTables 删除模板内旧指标值小表，同时保留外层“判断标准/状态/建议”壳。
func (d *Document) RemoveTemplateMetricTables(markers ...string) {
	x := d.XML()
	if len(markers) == 0 {
		return
	}
	type interval struct{ start, end int }
	var removals []interval
	for i := 0; i < len(x); i++ {
		if !bytes.HasPrefix(x[i:], []byte("<w:tbl>")) {
			continue
		}
		end := matchTblEnd(x, i)
		if end < 0 {
			break
		}
		tbl := x[i:end]
		matched := false
		for _, marker := range markers {
			if marker != "" && bytes.Contains(tbl, []byte(marker)) {
				matched = true
				break
			}
		}
		if matched && !bytes.Contains(tbl, []byte("判断标准")) {
			removals = append(removals, interval{i, end})
		}
	}
	if len(removals) == 0 {
		return
	}
	for i := len(removals) - 1; i >= 0; i-- {
		r := removals[i]
		x = append(append([]byte{}, x[:r.start]...), x[r.end:]...)
	}
	d.SetXML(x)
}

// RemoveSCNValueParas 清理散落在正文（表外）的旧 SCN 值段（"513.x"/"512.x"/"2.0763E+13" 等裸值行）。
// 表内段落不动（壳内旧三元组由 UpdateSCNShell 覆写）。
func (d *Document) RemoveSCNValueParas() {
	x := d.XML()
	oldVal := regexp.MustCompile(`51[23]\.[0-9]|2\.07[0-9]+E\+13`)
	// 表区间（表内段跳过）
	type iv struct{ a, b int }
	var tbls []iv
	depth := 0
	start := -1
	for j := 0; j < len(x); j++ {
		if bytes.HasPrefix(x[j:], []byte("<w:tbl>")) {
			if depth == 0 {
				start = j
			}
			depth++
			j += 6
		} else if bytes.HasPrefix(x[j:], []byte("</w:tbl>")) {
			depth--
			j += 7
			if depth == 0 && start >= 0 {
				tbls = append(tbls, iv{start, j})
				start = -1
			}
		}
	}
	inTbl := func(p int) bool {
		for _, t := range tbls {
			if p >= t.a && p < t.b {
				return true
			}
		}
		return false
	}
	var out []byte
	last := 0
	for _, m := range paraRe.FindAllIndex(x, -1) {
		if inTbl(m[0]) {
			continue
		}
		seg := x[m[0]:m[1]]
		if !oldVal.Match(seg) {
			continue
		}
		out = append(out, x[last:m[0]]...)
		last = m[1]
	}
	out = append(out, x[last:]...)
	d.SetXML(out)
}

// UpdateSCNShell 更新 SCN 数据表日期行的三元组（Time/SCN Value/Headroom），Headroom 负数红字。
// 定位：含 "Headroom" 表头且带日期数据行的表（模板旧 SCN 表，顶层独立或在壳内均可）。
// 返回是否更新成功。
func (d *Document) UpdateSCNShell(timeStr, value, headroom string) bool {
	x := d.XML()
	i := 0
	for i < len(x) {
		if !bytes.HasPrefix(x[i:], []byte("<w:tbl>")) {
			i++
			continue
		}
		end := matchTblEnd(x, i)
		if end < 0 {
			return false
		}
		tbl := x[i:end]
		if bytes.Contains(tbl, []byte("Headroom")) {
			if newTbl, ok := updateSCNRow(tbl, timeStr, value, headroom); ok {
				out := append([]byte{}, x[:i]...)
				out = append(out, newTbl...)
				out = append(out, x[end:]...)
				d.SetXML(out)
				return true
			}
		}
		i = end
	}
	return false
}

var scnDateRow = regexp.MustCompile(`^\d{4}-\d{2}-\d{2}`)

// updateSCNRow 改写壳内日期行（前 3 格：日期/值/Headroom）。
// 日期行在壳的直接行或壳内嵌套表（旧 SCN 表）的行里，两处都找，命中一处即止。
func updateSCNRow(tbl []byte, timeStr, value, headroom string) ([]byte, bool) {
	if newTbl, ok := updateSCNRowIn(tbl, timeStr, value, headroom); ok {
		return newTbl, true
	}
	// 嵌套表（深度 2）内找
	var out []byte
	last := 0
	done := false
	depth := 0
	start := -1
	i := 0
	for i < len(tbl) {
		if bytes.HasPrefix(tbl[i:], []byte("<w:tbl>")) {
			depth++
			if depth == 2 {
				start = i
			}
			i += 7
			continue
		}
		if bytes.HasPrefix(tbl[i:], []byte("</w:tbl>")) {
			if depth == 2 && start >= 0 {
				nested := tbl[start : i+8]
				if newNested, ok := updateSCNRowIn(nested, timeStr, value, headroom); ok {
					out = append(out, tbl[last:start]...)
					out = append(out, newNested...)
					last = i + 8
					done = true
				}
				start = -1
			}
			depth--
			i += 8
			continue
		}
		i++
	}
	out = append(out, tbl[last:]...)
	return out, done
}

// updateSCNRowIn 在（子）表的直接行里找日期行并改写。
func updateSCNRowIn(tbl []byte, timeStr, value, headroom string) ([]byte, bool) {
	var out []byte
	last := 0
	for _, loc := range directRows(tbl) {
		row := tbl[loc[0]:loc[1]]
		cells := directCells(row)
		if len(cells) >= 3 && scnDateRow.MatchString(strings.TrimSpace(plainText(row[cells[0][0]:cells[0][1]]))) {
			newRow := row
			newRow = replaceRowCell(newRow, 0, timeStr, false)
			newRow = replaceRowCell(newRow, 1, value, false)
			newRow = replaceRowCell(newRow, 2, headroom, strings.HasPrefix(strings.TrimSpace(headroom), "-"))
			out = append(out, tbl[last:loc[0]]...)
			out = append(out, newRow...)
			last = loc[1]
			return append(out, tbl[last:]...), true
		}
	}
	return tbl, false
}

// replaceRowCell 重写行内第 n 个直接格文本（保留格式，red 红字）。
func replaceRowCell(row []byte, n int, text string, red bool) []byte {
	cells := directCells(row)
	if n >= len(cells) {
		return row
	}
	newCell := setCellTextStyled(row[cells[n][0]:cells[n][1]], text, red)
	out := append([]byte{}, row[:cells[n][0]]...)
	out = append(out, newCell...)
	return append(out, row[cells[n][1]:]...)
}
