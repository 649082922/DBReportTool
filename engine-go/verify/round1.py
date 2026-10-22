# -*- coding: utf-8 -*-
"""R1-T3: rac19c 经 F:\ai\incoming（tar.gz 自动解压路径，走 GUI API 模拟人工）。"""
import io
import json
import sys
import urllib.request

sys.stdout = io.TextIOWrapper(sys.stdout.buffer, encoding='utf-8', errors='replace')
PORT = open(r'D:\oceanbase\tmp\jinan_report\gui_port_qa.txt').read().strip()
BASE = 'http://127.0.0.1:' + PORT


def api(path, data=None, method=None):
    req = urllib.request.Request(BASE + path, data=json.dumps(data).encode() if data else None,
                                 method=method or ('POST' if data else 'GET'),
                                 headers={'Content-Type': 'application/json'})
    return json.load(urllib.request.urlopen(req))


d = api('/api/scan', {'root': r'F:\ai\incoming'})
dbs = d.get('dbs') or []
print('scan dbs:', [(x['key'], len(x['nodeDirs']), bool(x.get('template'))) for x in dbs])
assert dbs, '扫描无结果'
db = next((x for x in dbs if 'rac19c' in x['key'].lower() or 'ora19c' in x['key'].lower()), dbs[0])
nd = db['nodeDirs']
body = {
    'node1': nd[0], 'node2': (nd[1] if len(nd) > 1 else ''),
    'template': db['template'],
    'output': r'D:\oceanbase\tmp\jinan_report\qa\r1_rac19c.docx',
    'reportDate': '2026-10-20',
}
req = urllib.request.Request(BASE + '/api/generate', data=json.dumps(body).encode(), method='POST',
                             headers={'Content-Type': 'application/json'})
final = None
for line in urllib.request.urlopen(req).read().decode('utf-8', errors='replace').splitlines():
    if line.startswith('data: ') and '"result"' in line:
        final = json.loads(line[6:])['result']
print('rac19c success:', final.get('success'), '| health:', final.get('health'),
      '| error:', final.get('error'))
