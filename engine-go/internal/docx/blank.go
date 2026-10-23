// 内置空白底版：目录无模板时按数据库类型选择对应底版。
package docx

import (
	"bytes"
	_ "embed"
	"fmt"
)

//go:embed blank_oracle.docx
var blankOracle []byte

//go:embed blank_mysql.docx
var blankMySQL []byte

//go:embed blank_dm8.docx
var blankDM8 []byte

//go:embed blank_kingbasees.docx
var blankKingbaseES []byte

//go:embed blank_postgresql.docx
var blankPostgreSQL []byte

// BlankTemplates 内置底版注册表：key 为库型，值为 docx 字节。
var BlankTemplates = map[string][]byte{
	"oracle":     blankOracle,
	"mysql":      blankMySQL,
	"dm8":        blankDM8,
	"kingbasees": blankKingbaseES,
	"postgresql": blankPostgreSQL,
}

// IsBuiltinTemplate 判断模板参数是否内置底版引用（形如 "builtin:oracle"）。
func IsBuiltinTemplate(tpl string) (string, bool) {
	const prefix = "builtin:"
	if len(tpl) > len(prefix) && tpl[:len(prefix)] == prefix {
		return tpl[len(prefix):], true
	}
	return "", false
}

// HasBuiltinTemplate 判断指定库型是否注册了内置模板。
func HasBuiltinTemplate(kind string) bool {
	_, ok := BlankTemplates[kind]
	return ok
}

// OpenBlank 打开内置空白底版。
func OpenBlank(kind string) (*Document, error) {
	data, ok := BlankTemplates[kind]
	if !ok {
		return nil, fmt.Errorf("未找到内置模板 builtin:%s", kind)
	}
	r := bytes.NewReader(data)
	return openFromReader(r, int64(len(data)))
}
