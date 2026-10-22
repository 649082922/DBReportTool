# -*- coding: utf-8 -*-
"""内置底版产物专项：中性化（无旧身份/旧日期/旧标题）+ 项目注入正常。"""
import io
import re
import sys
import zipfile

sys.stdout = io.TextIOWrapper(sys.stdout.buffer, encoding='utf-8', errors='replace')
with zipfile.ZipFile(r'D:\oceanbase\tmp\jinan_report\qa\blank_test.docx') as z:
    xml = z.read('word/document.xml').decode('utf-8', errors='replace')
t = re.sub(r'<[^>]+>', '', xml)

checks = [
    ('旧标题清除', '济南人社局数据库健康巡检报告' not in t),
    ('旧身份丁鹏飞清除', '丁鹏飞' not in t),
    ('旧日期清除', '2026/1/19' not in t and '2026-01-19' not in t),
    ('项目标题注入', '数据库巡检报告' in t),
    ('判定条 30+', t.count('状态/建议：') >= 30),
    ('1-1 未自动判定', '未自动判定' in t),
    ('数据正常（表空间等）', '表空间' in t),
]
ok = True
for name, passed in checks:
    print(('  V ' if passed else '  X ') + name)
    ok = ok and passed
print('内置底版专项:', '全过' if ok else '有失败')
sys.exit(0 if ok else 1)
