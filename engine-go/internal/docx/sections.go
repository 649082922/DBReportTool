// 从模板自动提取章节编号（替代硬编码 3.x 映射）。
// 原理：正文标题挂同一 numId 的自动多级列表（ilvl 0/1/2 = 一/二/三级），
// 按文档顺序计数即可复现 Word 渲染的 a.b.c 编号。
package docx

import (
	"regexp"
	"strconv"
	"strings"
)

var (
	numIdRe = regexp.MustCompile(`<w:numId w:val="(\d+)"`)
	ilvlRe  = regexp.MustCompile(`<w:ilvl w:val="(\d+)"`)
)

// SectionNumbers 提取"归一节标题 → 编号"映射（如 "文件系统使用情况"→"3.1.2"）。
// 只统计挂自动编号的段落；ilvl 超过 2 级忽略。同名标题以首次出现为准。
func (d *Document) SectionNumbers() map[string]string {
	out := map[string]string{}
	x := d.XML()
	// 主 numId = 出现次数最多的那个（正文标题组）
	nidCount := map[string]int{}
	for _, m := range numIdRe.FindAllSubmatch(x, -1) {
		nidCount[string(m[1])]++
	}
	mainNid, best := "", 0
	for k, v := range nidCount {
		if v > best {
			mainNid, best = k, v
		}
	}
	if mainNid == "" {
		return out
	}
	c1, c2, c3 := 0, 0, 0
	for _, m := range paraRe.FindAll(x, -1) {
		seg := m
		if bytesContains(seg, pAGEREF) {
			continue
		}
		nm := numIdRe.FindSubmatch(seg)
		if nm == nil || string(nm[1]) != mainNid {
			continue
		}
		im := ilvlRe.FindSubmatch(seg)
		if im == nil {
			continue
		}
		lvl, _ := strconv.Atoi(string(im[1]))
		if lvl > 2 {
			continue
		}
		switch lvl {
		case 0:
			c1++
			c2, c3 = 0, 0
		case 1:
			c2++
			c3 = 0
		case 2:
			c3++
		}
		var sb strings.Builder
		sb.WriteString(strconv.Itoa(c1))
		if lvl >= 1 {
			sb.WriteByte('.')
			sb.WriteString(strconv.Itoa(c2))
		}
		if lvl == 2 {
			sb.WriteByte('.')
			sb.WriteString(strconv.Itoa(c3))
		}
		// 段标题文本（去空白）
		var t strings.Builder
		for _, w := range wtRe.FindAllSubmatch(seg, -1) {
			t.Write(w[1])
		}
		name := strings.TrimSpace(t.String())
		if name == "" {
			continue
		}
		norm := normHeading(name)
		if _, dup := out[norm]; !dup {
			out[norm] = sb.String()
		}
	}
	return out
}

var pAGEREF = []byte("PAGEREF")

func bytesContains(b, sub []byte) bool {
	return len(sub) > 0 && indexOfBytes(b, sub) >= 0
}

func indexOfBytes(b, sub []byte) int {
	for i := 0; i+len(sub) <= len(b); i++ {
		match := true
		for j := range sub {
			if b[i+j] != sub[j] {
				match = false
				break
			}
		}
		if match {
			return i
		}
	}
	return -1
}
