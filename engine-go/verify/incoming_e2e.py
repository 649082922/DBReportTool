# -*- coding: utf-8 -*-
"""incoming 端到端：扫描(自动解压) -> 生成 -> 验证。"""
import io
import json
import sys
import urllib.request

sys.stdout = io.TextIOWrapper(sys.stdout.buffer, encoding='utf-8', errors='replace')
PORT = open(r'D:\oceanbase\tmp\jinan_report\gui_port_inc.txt').read().strip()
BASE = 'http://127.0.0.1:' + PORT


def api(path, data=None, method=None):
    req = urllib.request.Request(BASE + path, data=json.dumps(data).encode() if data else None,
                                 method=method or ('POST' if data else 'GET'),
                                 headers={'Content-Type': 'application/json'})
    return json.load(urllib.request.urlopen(req))


d = api('/api/scan', {'root': r'F:\ai\incoming'})
print('warnings:', d.get('warnings') or [])
dbs = d.get('dbs') or []
for db in dbs:
    print('db:', db['key'], '| 节点数:', len(db.get('nodeDirs') or []), '| 模板:', (db.get('template') or '无')[-46:])
print('reportDate:', d.get('reportDate'))
if not dbs:
    print('!! 扫描无结果')
    sys.exit(1)

db = dbs[0]
nd = db['nodeDirs']
body = {
    'node1': nd[0], 'node2': (nd[1] if len(nd) > 1 else ''),
    'template': db['template'],
    'output': r'F:\ai\incoming\rac19c_自动验证.docx',
    'reportDate': d.get('reportDate') or '2026-10-20',
}
req = urllib.request.Request(BASE + '/api/generate', data=json.dumps(body).encode(), method='POST',
                             headers={'Content-Type': 'application/json'})
final = None
for line in urllib.request.urlopen(req).read().decode('utf-8', errors='replace').splitlines():
    if line.startswith('data: ') and '"result"' in line:
        final = json.loads(line[6:])['result']
print('生成 success:', final.get('success'), '| error:', final.get('error'))
if final.get('success'):
    print('health:', final.get('health'), '| routed:', final.get('routed'), '/', final.get('totalSlots'),
          '| applied:', len(final.get('projectApplied') or []))
    print('issues:', len(final.get('issues') or []))
