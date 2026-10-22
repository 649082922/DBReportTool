# -*- coding: utf-8 -*-
"""看 awr.ParseHead 实际抽到的 TopEvents/LoadProfile 行样例（写个小 Go 探针不划算，直接解析源 AWR）。"""
import io
import re
import sys

sys.stdout = io.TextIOWrapper(sys.stdout.buffer, encoding='utf-8', errors='replace')
p = r'E:\xwechat_files\v649082922_74eb\msg\file\2026-10\济南260929巡检\260929巡检\jasbkdb1_20260929\dataCollector_jaxrsdbadm01_20260929\AWR_Reports'
import os
for f in sorted(os.listdir(p)):
    if f.startswith('awrrpt') and f.endswith('.html'):
        html = open(os.path.join(p, f), encoding='utf-8', errors='replace').read()
        i = html.find('Total Wait Time')
        if i < 0:
            continue
        seg = html[i-200:i+3000]
        txt = re.sub(r'<[^>]+>', '|', seg)
        txt = re.sub(r'\|+', '|', txt)
        print(os.path.basename(f)[:40])
        print(txt[:700].replace('\n', ''))
        break
