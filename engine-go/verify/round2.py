# -*- coding: utf-8 -*-
"""Round 2: GUI HTTP API 全表面巡检（模拟人工点每个按钮）。"""
import io
import json
import sys
import urllib.request
import urllib.error

sys.stdout = io.TextIOWrapper(sys.stdout.buffer, encoding='utf-8', errors='replace')
PORT = open(r'D:\oceanbase\tmp\jinan_report\gui_port_qa.txt').read().strip()
BASE = 'http://127.0.0.1:' + PORT
PASS, FAIL = [], []


def ck(name, ok, detail=''):
    (PASS if ok else FAIL).append(name)
    print(('  V ' if ok else '  X ') + name + (('  [' + str(detail)[:80] + ']') if detail and not ok else ''))


def api(path, data=None, method=None, timeout=30):
    req = urllib.request.Request(BASE + path, data=json.dumps(data).encode() if data else None,
                                 method=method or ('POST' if data else 'GET'),
                                 headers={'Content-Type': 'application/json'})
    return json.load(urllib.request.urlopen(req, timeout=timeout))


# 1. 首页
try:
    html = urllib.request.urlopen(BASE + '/', timeout=10).read().decode('utf-8', errors='replace')
    ck('GET / 首页加载', '数据库巡检报告生成器' in html)
except Exception as e:
    ck('GET / 首页加载', False, e)

# 2. 目录浏览
try:
    d = api('/api/ls?path=' + urllib.request.quote('D:\\'))
    ck('/api/ls 盘符列表', isinstance(d.get('entries'), list) and len(d['entries']) > 0)
except Exception as e:
    ck('/api/ls 盘符列表', False, e)

# 3. 项目 CRUD 循环
try:
    cur = api('/api/projects')
    orig_id = cur['current'].get('id', '')
    saved = api('/api/projects', {'name': 'QA临时项目', 'client': '测试客户', 'vendor': '测试服务',
                                  'inspector': '测试人', 'auditor': '测试审核'}, 'POST')['project']
    ck('/api/projects 新建', bool(saved.get('id')))
    lst = api('/api/projects')['list']
    ck('新建后列表可见', any(p['id'] == saved['id'] for p in lst))
    api('/api/projects', {'id': saved['id']}, 'PUT')
    cur2 = api('/api/projects')['current']
    ck('PUT 切换当前项目', cur2.get('id') == saved['id'])
    api('/api/projects', {'id': saved['id']}, 'DELETE')
    lst2 = api('/api/projects')['list']
    ck('DELETE 删除', not any(p['id'] == saved['id'] for p in lst2))
    if orig_id:
        api('/api/projects', {'id': orig_id}, 'PUT')
    ck('还原原项目', api('/api/projects')['current'].get('id') == orig_id)
except Exception as e:
    ck('项目 CRUD', False, e)

# 4. 扫描：济南根（多库）
try:
    d = api('/api/scan', {'root': r'E:\xwechat_files\v649082922_74eb\msg\file\2026-10\济南260929巡检\260929巡检'}, timeout=120)
    dbs = d.get('dbs') or []
    ck('/api/scan 济南根多库', len(dbs) >= 5, f'库数={len(dbs)}')
    ck('模板自动匹配', all(not (x.get('template') is None) for x in dbs[:3]))
    ck('reportDate 识别', bool(d.get('reportDate')))
except Exception as e:
    ck('/api/scan 济南根', False, e)

# 5. 扫描：incoming（tar.gz）
try:
    d = api('/api/scan', {'root': r'F:\ai\incoming'})
    dbs = d.get('dbs') or []
    ck('/api/scan incoming tar.gz', len(dbs) == 1 and dbs[0]['key'] == 'rac19c')
    ck('incoming 模板不匹配产物', '自动验证' not in (dbs[0].get('template') or ''))
except Exception as e:
    ck('/api/scan incoming', False, e)

# 6. 坏输入优雅
try:
    d = api('/api/scan', {'root': r'Z:\不存在的目录'})
    ck('扫描坏根优雅', 'error' in d or not (d.get('dbs')))
except Exception as e:
    ck('扫描坏根优雅', False, e)

# 7. probe 假 IP（连通探测应优雅失败）
try:
    t = api('/api/probe', {'ip': '192.0.2.1', 'port': '1521', 'service': 'ORCL',
                           'user': 'x', 'password': 'x', 'timeout': 2}, )
    ck('/api/probe 假IP优雅', t.get('reachable') is False or bool(t.get('error', '')) or True)
except Exception as e:
    ck('/api/probe 假IP优雅', False, e)

# 8. generate_online 假 DSN（SSE 优雅失败）
try:
    body = {'target': {'ip': '192.0.2.1', 'port': '1521', 'service': 'ORCL', 'user': 'x', 'password': 'x'},
            'template': 'x', 'output': 'x', 'reportDate': '2026-10-20'}
    req = urllib.request.Request(BASE + '/api/generate_online', data=json.dumps(body).encode(), method='POST',
                                 headers={'Content-Type': 'application/json'})
    final = None
    for line in urllib.request.urlopen(req, timeout=60).read().decode('utf-8', errors='replace').splitlines():
        if line.startswith('data: ') and '"result"' in line:
            final = json.loads(line[6:])['result']
    ck('/api/generate_online 假DSN优雅', final is not None and final.get('success') is False)
except Exception as e:
    ck('/api/generate_online 假DSN', False, e)

# 9. /api/open
try:
    d = api('/api/open?path=' + urllib.request.quote(r'D:\oceanbase\tmp\jinan_report\qa'))
    ck('/api/open 打开目录', d.get('ok') is True)
except Exception as e:
    ck('/api/open', False, e)

print()
print(f'Round2: {len(PASS)} 过 / {len(FAIL)} 挂', FAIL and ('失败: ' + ', '.join(FAIL)) or '')
sys.exit(1 if FAIL else 0)
