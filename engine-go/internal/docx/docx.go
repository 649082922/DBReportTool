// Package docx 实现上期 docx 底版的原生改造（字节级 OOXML 操作，
// 与 2026-09 手工批量流程同路线，不依赖任何第三方 docx 库）。
package docx

import (
	"archive/zip"
	"bytes"
	"io"
	"os"
	"regexp"
	"strings"
)

// Document 是一个已解包的 docx。
type Document struct {
	Files map[string][]byte // zip 内全部条目
	Order []string          // 保持条目顺序

	summaryStyleRow []byte // 摘要表首数据行样式模板（ResetSummary 抓取，AppendSummaryRow 克隆）
}

// Open 解包 docx 到内存。
func Open(path string) (*Document, error) {
	r, err := zip.OpenReader(path)
	if err != nil {
		return nil, err
	}
	defer r.Close()
	return openFromZipReader(&r.Reader)
}

// openFromReader 从字节流解包（内置底版用）。
func openFromReader(r io.ReaderAt, size int64) (*Document, error) {
	zr, err := zip.NewReader(r, size)
	if err != nil {
		return nil, err
	}
	return openFromZipReader(zr)
}

func openFromZipReader(zr *zip.Reader) (*Document, error) {
	d := &Document{Files: map[string][]byte{}}
	for _, f := range zr.File {
		rc, err := f.Open()
		if err != nil {
			return nil, err
		}
		data, err := io.ReadAll(rc)
		rc.Close()
		if err != nil {
			return nil, err
		}
		d.Files[f.Name] = data
		d.Order = append(d.Order, f.Name)
	}
	return d, nil
}

// CleanProps 清理模板遗留的文档元数据（上期第三方 title/author/company/custom 属性），
// 换成干净标题；删除 custom.xml/app.xml（Word 保存时自动再生）。
// 同时打开 settings.xml 的 updateFields——Word 打开时提示更新域，
// 目录（TOC）的页码/节序不再停留在上期缓存。
func (d *Document) CleanProps(title string) {
	core := `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>
<cp:coreProperties xmlns:cp="http://schemas.openxmlformats.org/package/2006/metadata/core-properties" xmlns:dc="http://purl.org/dc/elements/1.1/" xmlns:dcterms="http://purl.org/dc/terms/" xmlns:xsi="http://www.w3.org/2001/XMLSchema-instance"><dc:title>` + title + `</dc:title><dc:creator></dc:creator><cp:lastModifiedBy></cp:lastModifiedBy></cp:coreProperties>`
	d.Files["docProps/core.xml"] = []byte(core)
	delete(d.Files, "docProps/custom.xml")
	delete(d.Files, "docProps/app.xml")
	d.enableUpdateFields()
}

// enableUpdateFields 在 settings.xml 注入 <w:updateFields w:val="true"/>。
func (d *Document) enableUpdateFields() {
	const name = "word/settings.xml"
	s, ok := d.Files[name]
	if !ok {
		return
	}
	x := string(s)
	if strings.Contains(x, "updateFields") {
		return
	}
	// 注入到 <w:settings ...> 开标签之后（先定位 <w:settings 再找其 ">"，跳过 XML 声明）
	h := strings.Index(x, "<w:settings")
	if h < 0 {
		return
	}
	i := strings.Index(x[h:], ">")
	if i < 0 {
		return
	}
	at := h + i + 1
	x = x[:at] + `<w:updateFields w:val="true"/>` + x[at:]
	d.Files[name] = []byte(x)
}

// Save 重新打包。
func (d *Document) Save(path string) error {
	var buf bytes.Buffer
	w := zip.NewWriter(&buf)
	for _, name := range d.Order {
		data, ok := d.Files[name]
		if !ok {
			continue
		}
		fw, err := w.Create(name)
		if err != nil {
			return err
		}
		if _, err := fw.Write(data); err != nil {
			return err
		}
	}
	if err := w.Close(); err != nil {
		return err
	}
	return writeFile(path, buf.Bytes())
}

// XML 返回 document.xml 内容。
func (d *Document) XML() []byte { return d.Files["word/document.xml"] }

// SetXML 更新 document.xml。
func (d *Document) SetXML(x []byte) { d.Files["word/document.xml"] = x }

// ---- 段落文本抽取 ----

var wtRe = regexp.MustCompile(`<w:t[^>]*>([^<]*)</w:t>`)
var wtOpenRe = regexp.MustCompile(`<w:t[^>]*>`)

// Paragraphs 顺序返回 (start, end, text)；end 为 </w:p> 结束位置。
type Para struct {
	Start, End int
	Text       string
}

var wpRe = regexp.MustCompile(`<w:p[ >].*?</w:p>|<w:p[ />]`)

func paragraphs(x []byte) []Para {
	var out []Para
	for _, loc := range wpRe.FindAllSubmatchIndex(x, -1) {
		p := Para{Start: loc[0], End: loc[1]}
		var sb strings.Builder
		for _, m := range wtRe.FindAllSubmatch(x[loc[0]:loc[1]], -1) {
			sb.Write(m[1])
		}
		p.Text = sb.String()
		out = append(out, p)
	}
	return out
}

// HeadingStyleOf 返回段落样式（无则空）。
func headingStyleOf(x []byte, p Para) string {
	seg := x[p.Start:min(p.Start+300, p.End)]
	m := regexp.MustCompile(`<w:pStyle w:val="([^"]+)"`).FindSubmatch(seg)
	if m == nil {
		return ""
	}
	return string(m[1])
}

func min(a, b int) int {
	if a < b {
		return a
	}
	return b
}

// ---- Slot 收集：表格单元格里的图位 ----

type Slot struct {
	TcStart, TcEnd int // 含图 <w:tc> 块的字节区间
	Section        string
}

// CollectSlots 按文档顺序收集"巡检表格里含 drawing 的单元格"及其节标题。
func (d *Document) CollectSlots() []Slot {
	x := d.XML()
	var slots []Slot
	cur := ""
	i := 0
	isTag := func(pos int, tag string) bool {
		open := []byte("<" + tag)
		if !bytes.HasPrefix(x[pos:], open) {
			return false
		}
		next := pos + len(open)
		if next >= len(x) {
			return false
		}
		c := x[next]
		return c == '>' || c == ' ' || c == '/' || c == '\t' || c == '\n'
	}
	// 顺序遍历顶层元素：段落（更新节标题）与表格（收集图位）
	for i < len(x) {
		switch {
		case isTag(i, "w:p"):
			end := elementEnd(x, i, "w:p")
			if end < 0 {
				end = i + 5
			}
			p := Para{Start: i, End: end, Text: paraText(x[i:end])}
			style := headingStyleOf(x, p)
			if (strings.HasPrefix(style, "Heading") || regexp.MustCompile(`^[123]\d*$`).MatchString(style)) &&
				strings.TrimSpace(p.Text) != "" {
				cur = truncate(strings.TrimSpace(p.Text), 40)
			}
			i = end
		case isTag(i, "w:tbl"):
			end := elementEnd(x, i, "w:tbl")
			if end < 0 {
				end = i + 7
			}
			slots = append(slots, slotsInTable(x, i, end, cur)...)
			i = end
		default:
			i++
		}
	}
	return slots
}

func slotsInTable(x []byte, tblStart, tblEnd int, section string) []Slot {
	var slots []Slot
	body := x[tblStart:tblEnd]
	isTc := func(pos int) bool {
		if !bytes.HasPrefix(body[pos:], []byte("<w:tc")) {
			return false
		}
		next := pos + len("<w:tc")
		if next >= len(body) {
			return false
		}
		c := body[next]
		return c == '>' || c == ' ' || c == '/'
	}
	i := 0
	for i < len(body) {
		if isTc(i) {
			end := elementEnd(body, i, "w:tc")
			if end < 0 {
				break
			}
			cell := body[i:end]
			if bytes.Contains(cell, []byte("<w:drawing")) {
				slots = append(slots, Slot{TcStart: tblStart + i, TcEnd: tblStart + end, Section: section})
			}
			i = end
		} else {
			i++
		}
	}
	return slots
}

func paraText(seg []byte) string {
	var sb strings.Builder
	for _, m := range wtRe.FindAllSubmatch(seg, -1) {
		sb.Write(m[1])
	}
	return sb.String()
}

func truncate(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n])
}

// elementEnd 找从 start 开始的配对闭合标签位置（含 </tag>）。
// 支持嵌套；精确匹配标签名（<w:p> 不吞 <w:pPr>）。
func elementEnd(x []byte, start int, tag string) int {
	open := []byte("<" + tag)
	closeTag := []byte("</" + tag + ">")
	isOpen := func(pos int) bool {
		if !bytes.HasPrefix(x[pos:], open) {
			return false
		}
		next := pos + len(open)
		if next >= len(x) {
			return false
		}
		c := x[next]
		return c == '>' || c == ' ' || c == '/' || c == '\t' || c == '\n'
	}
	depth := 0
	i := start
	for i < len(x) {
		if isOpen(i) {
			depth++
			i += len(open)
			continue
		}
		if bytes.HasPrefix(x[i:], closeTag) {
			depth--
			i += len(closeTag)
			if depth == 0 {
				return i
			}
			continue
		}
		i++
	}
	return -1
}

// ---- 单元格操作 ----

// ClearSlotDrawings 删除 slot 单元格内的全部 drawing（旧图）。
// 返回新的 document.xml（区间变化需整体重算，调用方应重收集）。
func (d *Document) ClearSlotDrawings(s Slot) {
	x := d.XML()
	cell := x[s.TcStart:s.TcEnd]
	cell2 := removeDrawings(cell)
	out := make([]byte, 0, len(x)-len(cell)+len(cell2))
	out = append(out, x[:s.TcStart]...)
	out = append(out, cell2...)
	out = append(out, x[s.TcEnd:]...)
	d.SetXML(out)
}

var drawingRe = regexp.MustCompile(`(?s)<w:drawing>.*?</w:drawing>`)

func removeDrawings(cell []byte) []byte {
	return drawingRe.ReplaceAll(cell, nil)
}

// InsertIntoSlot 在 slot 单元格内（</w:tc> 之前）插入 XML 片段，同时清掉旧图。
func (d *Document) InsertIntoSlot(s Slot, fragment []byte) {
	x := d.XML()
	cell := removeDrawings(x[s.TcStart:s.TcEnd])
	closeTag := []byte("</w:tc>")
	if !bytes.HasSuffix(cell, closeTag) {
		return
	}
	cell = append(cell[:len(cell)-len(closeTag):len(cell)-len(closeTag)], fragment...)
	cell = append(cell, closeTag...)
	out := make([]byte, 0, len(x))
	out = append(out, x[:s.TcStart]...)
	out = append(out, cell...)
	out = append(out, x[s.TcEnd:]...)
	d.SetXML(out)
}

func writeFile(path string, data []byte) error {
	return os.WriteFile(path, data, 0644)
}
