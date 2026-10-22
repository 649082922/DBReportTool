# -*- coding: utf-8 -*-
"""验证新文件名跟随项目：扫描 incoming → 单库生成 → 检查文件名。"""
import io
import json
import os
import sys
import urllib.request

sys.stdout = io.TextIOWrapper(sys.stdout.buffer, encoding='utf-8', errors='replace')
PORT = open(r'D:\oceanbase\tmp\jinan_report\gui_fn_port.txt').read().strip()
BASE = 'http://127.0.0.1:' + PORT
OUTDIR = r'D:\oceanbase\tmp\jinan_report\qa'


def api(path, data=None, method=None):
    req = urllib.request.Request(BASE + path, data=json.dumps(data).encode() if data else None,
                                 method=method or ('POST' if data else 'GET'),
                                 headers={'Content-Type': 'application/json'})
    return json.load(urllib.request.urlopen(req, timeout=120))


d = api('/api/scan', {'root': r'F:\ai\incoming'})
dbs = d.get('dbs') or []
db = dbs[0]
cur = api('/api/projects')['current']
print('当前项目名称:', cur.get('name'), '| 客户:', cur.get('client'))
print('库:', db['key'])

# 清空输出目录里的旧测试件
for f in os.listdir(OUTDIR):
    if f.startswith('oracle') or f.startswith('数据库巡检报告_'):
        os.remove(os.path.join(OUTDIR, f))

body = {'node1': db['nodeDirs'][0], 'node2': db['nodeDirs'][1] if len(db['nodeDirs']) > 1 else '',
       'template': db['template'], 'output': os.path.join(OUTDIR, 'wontmatter.docx'), 'reportDate': '2026-10-20'}
# 模拟 GUI 的文件名拼接逻辑（前端行为，后端只收 output）
baseName = (cur.get('name') or cur.get('client') or '数据库巡检报告').strip() or '数据库巡检报告'
suffix = '20261020'
fn = f'{baseName}_{suffix}.docx'
body['output'] = os.path.join(OUTDIR, fn)

req = urllib.request.Request(BASE + '/api/generate', data=json.dumps(body).encode(), method='POST',
                             headers={'Content-Type': 'application/json'})
final = None
for line in urllib.request.urlopen(req, timeout=600).read().decode('utf-8', errors='replace').splitlines():
    if line.startswith('data: ') and '"result"' in line:
        final = json.loads(line[6:])['result']
print('生成:', final.get('success'))
print('产物文件名:', fn, '| 存在:', os.path.isfile(os.path.join(OUTDIR, fn)))
# 再扫一次：新产物不应被当模板
d2 = api('/api/scan', {'root': r'F:\ai\incoming'})
tpl2 = (d2.get('dbs') or [{}])[0].get('template', '')
print('复扫模板未被产物污染:', 'oracle正式库巡检' not in tpl2 and fn not in tpl2, '->', tpl2[-40:])
