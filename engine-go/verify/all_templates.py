# -*- coding: utf-8 -*-
"""全模板回归：每个库用真实模板生成 + verify + 章节编号一致性（PDF 层）。"""
import io
import json
import os
import re
import subprocess
import sys
import zipfile

sys.stdout = io.TextIOWrapper(sys.stdout.buffer, encoding='utf-8', errors='replace')
EXE = r'F:\ai\开源软件\DBReportTool\engine-go\dbrt.exe'
ROOT = r'E:\xwechat_files\v649082922_74eb\msg\file\2026-10\济南260929巡检\260929巡检'
OUTDIR = r'D:\oceanbase\tmp\jinan_report\alltpl'
os.makedirs(OUTDIR, exist_ok=True)

# 库 -> (node1 相对路径, node2 相对路径)  嵌套的用内层 dataCollector
LIBS = {
    'jaxjhkdb': (r'dataCollector_jaxjhkdb1_20260929', r'dataCollector_jaxjhkdb2_20260929'),
    'jasbkdb': (r'jasbkdb1_20260929\dataCollector_jaxrsdbadm01_20260929',
                r'jasbkdb2_20260929\dataCollector_jaxrsdbadm02_20260929'),
    'jaxggdb': (r'jaxggdb1_20260929', r'jaxggdb2_20260929'),
    'jaxhcdb': (r'jaxhcdb1_20260929', r'jaxhcdb2_20260929'),
    'jaxrsdb': (r'jaxrsdb1_20260929', r'jaxrsdb2_20260929'),
    'jaxrsggk': (r'jaxrsggk1_20260929', r'jaxrsggk2_20260929'),
}

results = {}
for lib, (n1rel, n2rel) in LIBS.items():
    tpl = os.path.join(ROOT, '济南人社局数据库健康巡检报告%s.docx' % lib)
    n1, n2 = os.path.join(ROOT, n1rel), os.path.join(ROOT, n2rel)
    out = os.path.join(OUTDIR, lib + '.docx')
    def is_collector(p):
        return os.path.isdir(p) and os.path.isfile(os.path.join(p, 'index.html'))

    if not (is_collector(n1) and os.path.isfile(tpl)):
        # 嵌套形式：外层目录里找 dataCollector_* 子目录
        sub = None
        base = os.path.join(ROOT, n1rel)
        if os.path.isdir(base):
            for e in sorted(os.listdir(base)):
                if e.startswith('dataCollector_') and is_collector(os.path.join(base, e)):
                    sub = os.path.join(base, e)
                    break
        n1 = sub or n1
    if not is_collector(n2):
        sub2 = None
        base2 = os.path.join(ROOT, n2rel)
        if os.path.isdir(base2):
            for e in sorted(os.listdir(base2)):
                if e.startswith('dataCollector_') and is_collector(os.path.join(base2, e)):
                    sub2 = os.path.join(base2, e)
                    break
        n2 = sub2 or n2
    if not (is_collector(n1) and os.path.isfile(tpl)):
        print('[%s] SKIP 数据/模板不全 (n1=%s tpl=%s)' % (lib, n1, tpl))
        continue
    p = subprocess.run([EXE, 'oracle', '--input', n1, '--node2', n2, '--template', tpl,
                        '--output', out, '--report-date', '2026-09-29', '--project', 'none'],
                       capture_output=True, timeout=300)
    line = p.stdout.decode('utf-8', errors='replace').strip().splitlines()[-1] if p.stdout.strip() else '{}'
    try:
        r = json.loads(line)
    except Exception:
        r = {'success': False, 'error': 'parse:' + line[:60]}
    results[lib] = (r.get('success'), r.get('health'), r.get('routed'), r.get('totalSlots'), r.get('error'))
    print('[%s] success=%s health=%s routed=%s/%s %s' % (lib, r.get('success'), r.get('health'),
                                                          r.get('routed'), r.get('totalSlots'), r.get('error') or ''))

print()
print('=== verify + 章节编号提取 ===')
for lib in results:
    out = os.path.join(OUTDIR, lib + '.docx')
    v = subprocess.run(['py', r'F:\ai\开源软件\DBReportTool\engine-go\verify\verify_report.py', out],
                       capture_output=True, timeout=120)
    vline = v.stdout.decode('utf-8', errors='replace').strip().splitlines()[-1] if v.stdout.strip() else '?'
    # 摘要表章节编号
    try:
        with zipfile.ZipFile(out) as z:
            t = re.sub(r'<[^>]+>', '', z.read('word/document.xml').decode('utf-8', errors='replace'))
        secs = re.findall(r'(\d+\.\d+\.\d+)\.[\w一-鿿]+', t)[:3]
    except Exception as e:
        secs = ['ERR:' + str(e)[:40]]
    print('[%s] %s | 摘要表编号样例: %s' % (lib, vline, secs))
