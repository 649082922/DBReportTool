// 报告落盘：目标被占用（Word 正打开）时自动改写到 <名>_新.docx，不再硬失败。
package engine

import (
	"fmt"
	"strings"

	"dbreporttool/internal/docx"
)

// saveReport 保存报告。被其他进程占用时写到 _新.docx 并返回实际路径与提示。
func saveReport(doc *docx.Document, output string) (string, error) {
	err := doc.Save(output)
	if err == nil {
		return output, nil
	}
	if !isLocked(err) {
		return "", err
	}
	// 目标被占用（常见：Word 正开着该文件）→ 同目录换名保存
	alt := strings.TrimSuffix(output, ".docx")
	if alt == output {
		alt = output + "_新"
	} else {
		alt = alt + "_新.docx"
	}
	if err2 := doc.Save(alt); err2 != nil {
		return "", fmt.Errorf("原文件被占用（%v），改写 %s 也失败：%w", err, alt, err2)
	}
	return alt, nil
}

// isLocked 判断是否文件占用类错误（Windows 共享冲突/锁定违规文案）。
func isLocked(err error) bool {
	if err == nil {
		return false
	}
	msg := strings.ToLower(err.Error())
	return strings.Contains(msg, "being used by another process") ||
		strings.Contains(msg, "sharing violation") ||
		strings.Contains(msg, "share violation") ||
		strings.Contains(msg, "lock violation") ||
		strings.Contains(msg, "另一个程序") ||
		strings.Contains(msg, "拒绝访问")
}
