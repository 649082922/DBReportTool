# -*- coding: utf-8 -*-
"""Round 3: 双 GUI 实例并发 + 幂等性（同输入两次生成产物一致性）。"""
import io
import json
import sys
import urllib.request

sys.stdout = io.TextIOWrapper(sys.stdout.buffer, encoding='utf-8', errors='replace')
PASS, FAIL = [], []


def ck(name, ok, detail=''):
    (PASS if ok else FAIL).append(name)
    print(('  V ' if ok else '  X ') + name + (('  [' + str(detail)[:100] + ']') if detail and not ok else ''))


def scan_on(port):
    req = urllib.request.Request('http://127.0.0.1:' + port + '/api/scan',
                                 data=json.dumps({'root': r'F:\ai\incoming'}).encode(), method='POST',
                                 headers={'Content-Type': 'application/json'})
    return json.load(urllib.request.urlopen(req, timeout=120))


def gen_on(port, db, out):
    body = {'node1': db['nodeDirs'][0], 'node2': db['nodeDirs'][1] if len(db['nodeDirs']) > 1 else '',
            'template': db['template'], 'output': out, 'reportDate': '2026-10-20'}
    req = urllib.request.Request('http://127.0.0.1:' + port + '/api/generate',
                                 data=json.dumps(body).encode(), method='POST',
                                 headers={'Content-Type': 'application/json'})
    final = None
    for line in urllib.request.urlopen(req, timeout=300).read().decode('utf-8', errors='replace').splitlines():
        if line.startswith('data: ') and '"result"' in line:
            final = json.loads(line[6:])['result']
    return final


p1 = open(r'D:\oceanbase\tmp\jinan_report\gui_port_qa.txt').read().strip()
p2 = open(r'D:\oceanbase\tmp\jinan_report\gui_port_qa2.txt').read().strip()

# 1. 双实例各自扫描正常
try:
    d1, d2 = scan_on(p1), scan_on(p2)
    ck('双实例各自扫描', len(d1.get('dbs') or []) == 1 and len(d2.get('dbs') or []) == 1)
except Exception as e:
    ck('双实例各自扫描', False, e)

# 2. 双实例并发生成（不同输出）
try:
    import threading
    results = {}

    def run(name, port, out):
        d = scan_on(port)
        results[name] = gen_on(port, d['dbs'][0], out)

    t1 = threading.Thread(target=run, args=('a', p1, r'D:\oceanbase\tmp\jinan_report\qa\r3_duo_a.docx'))
    t2 = threading.Thread(target=run, args=('b', p2, r'D:\oceanbase\tmp\jinan_report\qa\r3_duo_b.docx'))
    t1.start(); t2.start(); t1.join(); t2.join()
    ck('双实例并发生成', results.get('a', {}).get('success') and results.get('b', {}).get('success'))
except Exception as e:
    ck('双实例并发生成', False, e)

# 3. 幂等：同实例同输入两次生成，关键指标一致
try:
    d = scan_on(p1)
    r1 = gen_on(p1, d['dbs'][0], r'D:\oceanbase\tmp\jinan_report\qa\r3_idem_1.docx')
    r2 = gen_on(p1, d['dbs'][0], r'D:\oceanbase\tmp\jinan_report\qa\r3_idem_2.docx')
    same = (r1.get('health') == r2.get('health')
            and r1.get('critical') == r2.get('critical')
            and r1.get('warning') == r2.get('warning')
            and len(r1.get('issues') or []) == len(r2.get('issues') or []))
    ck('幂等生成指标一致', same, f"{r1.get('health')}/{r2.get('health')}")
except Exception as e:
    ck('幂等生成', False, e)

print()
print(f'Round3: {len(PASS)} 过 / {len(FAIL)} 挂', FAIL and ('失败: ' + ', '.join(FAIL)) or '')
sys.exit(1 if FAIL else 0)
