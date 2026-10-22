# -*- coding: utf-8 -*-
"""方案③ SQL 密文化生成器（sql_plain.json 驱动，幂等）。

维护流程：
  1. 在 internal/collect/*.go 里写/改 SQL：新 SQL 直接写成 QS("新id")，并在 verify/sql_plain.json 增加 "新id": "SQL明文"
  2. 跑本脚本：collect 里的明文 SQL（与 json 值完全一致的反引号串）替换为 QS(id)，并重生成 internal/sqlenc/sqlenc.go
用法：py verify/make_sqlenc.py （engine-go 目录下）
"""
import base64
import io
import json
import os
import sys

sys.stdout = io.TextIOWrapper(sys.stdout.buffer, encoding='utf-8', errors='replace')
ROOT = os.path.dirname(os.path.dirname(os.path.abspath(__file__)))
FILES = ['internal/collect/collect.go', 'internal/collect/collect2.go', 'internal/targets/targets.go']
KEY = bytes(range(0x5A, 0x3A, -1)) * 7


def enc(s):
    b = s.encode('utf-8')
    return base64.b64encode(bytes(b[i] ^ KEY[i % len(KEY)] for i in range(len(b)))).decode()


def main():
    plain = json.load(open(os.path.join(ROOT, 'verify/sql_plain.json'), encoding='utf-8'))
    # 1) 调用点替换：明文反引号串 -> QS(id)
    replaced = 0
    for rel in FILES:
        p = os.path.join(ROOT, rel)
        src = open(p, encoding='utf-8').read()
        for sid, sql in plain.items():
            lit = '`' + sql + '`'
            dst = 'QS("%s")' % sid if 'collect' in rel else 'sqlenc.QS("%s")' % sid
            if lit in src:
                src = src.replace(lit, dst)
                replaced += 1
            dq = '"' + sql.replace('\\', '\\\\').replace('"', '\\"') + '"'
            if dq in src:
                src = src.replace(dq, dst)
                replaced += 1
        open(p, 'w', encoding='utf-8', newline='').write(src)
    # 2) 重生成共享密文包
    entries = []
    for sid, sql in plain.items():
        entries.append('\t// %s: %s' % (sid, sql.strip().split('\n')[0][:60]))
        entries.append('\t"%s": "%s",' % (sid, enc(sql)))
    go = '''// SQL 密文表（verify/make_sqlenc.py 由 verify/sql_plain.json 生成，勿手改密文）。
// 防反编译方案③：源码可读（明文在 sql_plain.json），二进制里 SQL 密文存储、运行时解码。
package sqlenc

import (
	"encoding/base64"
	"sync"
)

var xorKey = []byte{90, 89, 88, 87, 86, 85, 84, 83, 82, 81, 80, 79, 78, 77, 76, 75, 74, 73, 72, 71, 70, 69, 68, 67, 66, 65, 64, 63, 62, 61, 60, 59, 90, 89, 88, 87, 86, 85, 84, 83, 82, 81, 80, 79, 78, 77, 76, 75, 74, 73, 72, 71, 70, 69, 68, 67, 66, 65, 64, 63, 62, 61, 60, 59}

var sqlCipher = map[string]string{
%s
}

var (
	once  sync.Once
	plain map[string]string
)

func decode(c string) string {
	b, err := base64.StdEncoding.DecodeString(c)
	if err != nil {
		return ""
	}
	for i := range b {
		b[i] ^= xorKey[i%%len(xorKey)]
	}
	return string(b)
}

// QS 按 id 取 SQL 明文。
func QS(id string) string {
	once.Do(func() {
		plain = make(map[string]string, len(sqlCipher))
		for k, v := range sqlCipher {
			plain[k] = decode(v)
		}
	})
	return plain[id]
}
''' % '\n'.join(entries)
    open(os.path.join(ROOT, 'internal/sqlenc/sqlenc.go'), 'w', encoding='utf-8', newline='').write(go)
    print(f'完成：替换 {replaced} 处明文；密文表 {len(plain)} 条（幂等，重跑无副作用）')


if __name__ == '__main__':
    main()
