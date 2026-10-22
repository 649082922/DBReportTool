// 内置空白底版：目录无模板时的兜底（Oracle 版先行，其他库型后续按同构方式追加）。
package docx

import (
	"bytes"
	_ "embed"
)

//go:embed blank_oracle.docx
var blankOracle []byte

// BlankTemplates 内置底版注册表：key 为库型（"oracle"），值为 docx 字节。
var BlankTemplates = map[string][]byte{
	"oracle": blankOracle,
}

// IsBuiltinTemplate 判断模板参数是否内置底版引用（形如 "builtin:oracle"）。
func IsBuiltinTemplate(tpl string) (string, bool) {
	const prefix = "builtin:"
	if len(tpl) > len(prefix) && tpl[:len(prefix)] == prefix {
		return tpl[len(prefix):], true
	}
	return "", false
}

// OpenBlank 打开内置空白底版。
func OpenBlank(kind string) (*Document, error) {
	data, ok := BlankTemplates[kind]
	if !ok {
		// 唯一注册的就是 oracle，宽松回落（后续多库型再收紧）
		data = blankOracle
	}
	r := bytes.NewReader(data)
	return openFromReader(r, int64(len(data)))
}
