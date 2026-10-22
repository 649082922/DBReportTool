# -*- coding: utf-8 -*-
"""GUI 端到端复现：表单保存(带审核人) -> 生成 -> 验证输出 docx 的审阅者行。"""
import io
import sys
import json
import urllib.request

sys.stdout = io.TextIOWrapper(sys.stdout.buffer, encoding='utf-8', errors='replace')
PORT = open(r'D:\oceanbase\tmp\jinan_report\gui_port.txt').read().strip()
BASE = 'http://127.0.0.1:' + PORT
R = r'E:\xwechat_files\v649082922_74eb\msg\file\2026-10\济南260929巡检\260929巡检'


def api(path, data=None, method=None):
    req = urllib.request.Request(BASE + path, data=json.dumps(data).encode() if data else None,
                                 method=method or ('POST' if data else 'GET'),
                                 headers={'Content-Type': 'application/json'})
    return json.load(urllib.request.urlopen(req))


# 1) 模拟 GUI 表单保存（用户操作：填审核人 -> 生成前的 saveProj(true)）
cur = api('/api/projects')['current']
print('1) 当前项目:', ascii(cur['name']), '| auditor(改前):', ascii(cur.get('auditor', '')))
saved = api('/api/projects', {**cur, 'auditor': '界面审核人'}, 'POST')['project']
print('2) 表单保存 auditor:', ascii(saved['auditor']))
back = api('/api/projects')['current']
print('3) store 回读 auditor:', ascii(back.get('auditor', '')))

# 4) 生成（SSE 流，读到底）
body = json.dumps({
    'node1': R + r'\dataCollector_jaxjhkdb1_20260929',
    'node2': R + r'\dataCollector_jaxjhkdb2_20260929',
    'template': R + r'\济南人社局数据库健康巡检报告jaxjhkdb.docx',
    'output': r'D:\oceanbase\tmp\jinan_report\gui_e2e_out.docx',
    'reportDate': '2026-09-29',
}).encode()
req = urllib.request.Request(BASE + '/api/generate', data=body, method='POST',
                             headers={'Content-Type': 'application/json'})
resp = urllib.request.urlopen(req)
final = None
for line in resp.read().decode('utf-8', errors='replace').splitlines():
    if line.startswith('data: ') and '"result"' in line:
        final = json.loads(line[6:])['result']
print('4) 生成 success:', final.get('success'))

# 5) 解包验证审阅者
import zipfile
import re
with zipfile.ZipFile(r'D:\oceanbase\tmp\jinan_report\gui_e2e_out.docx') as z:
    t = re.sub(r'<[^>]+>', '', z.read('word/document.xml').decode('utf-8'))
i = t.find('审阅者')
print('5) 审阅者行:', t[i:i+22])
print('   界面审核人 in doc:', '界面审核人' in t)
