# -*- coding: utf-8 -*-
import io
import sys
import re

sys.stdout = io.TextIOWrapper(sys.stdout.buffer, encoding='utf-8', errors='replace')
p = r'D:\oceanbase\tmp\jinan_report\jbk2_unzip\word\document.xml'
t = re.sub(r'<[^>]+>', '', open(p, encoding='utf-8').read())
print('=== 全部判定条 ===')
for m in re.finditer(r'状态/建议：([^<]{0,130})', t):
    seg = m.group(1)[:120]
    print('•', seg)
print()
i = t.find('告警日志情况')
print('=== 告警节附近 ===')
print(t[i:i+260].replace('\n', ' '))
