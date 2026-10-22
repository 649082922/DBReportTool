package collect

import "dbreporttool/internal/sqlenc"

// QS 取 SQL 明文（密文表在 internal/sqlenc，verify/make_sqlenc.py 生成）。
func QS(id string) string { return sqlenc.QS(id) }
