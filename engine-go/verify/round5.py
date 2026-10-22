# -*- coding: utf-8 -*-
"""Round 5: 破坏性输入健壮性（CLI 侧）。"""
import io
import json
import subprocess
import sys

sys.stdout = io.TextIOWrapper(sys.stdout.buffer, encoding='utf-8', errors='replace')
PASS, FAIL = [], []
EXE = r'F:\ai\开源软件\DBReportTool\engine-go\dbrt.exe'
R = r'E:\xwechat_files\v649082922_74eb\msg\file\2026-10\济南260929巡检\260929巡检'


def ck(name, ok, detail=''):
    (PASS if ok else FAIL).append(name)
    print(('  V ' if ok else '  X ') + name + (('  [' + str(detail)[:80] + ']') if detail and not ok else ''))


def run(args, timeout=120):
    p = subprocess.run([EXE, 'oracle'] + args, capture_output=True, timeout=timeout)
    out = p.stdout.decode('utf-8', errors='replace').strip()
    try:
        return json.loads(out.splitlines()[-1]) if out else {}, p.returncode
    except Exception:
        return {}, p.returncode


GOOD_IN = R + r'\dataCollector_jaxjhkdb1_20260929'
GOOD_TPL = R + r'\济南人社局数据库健康巡检报告jaxjhkdb.docx'

# 1. 坏模板（随便一个非 docx 文件）
bad = r'D:\oceanbase\tmp\jinan_report\qa\bad_tpl.docx'
open(bad, 'w').write('this is not a docx')
r, code = run(['--input', GOOD_IN, '--template', bad, '--output', r'D:\oceanbase\tmp\jinan_report\qa\x.docx'])
ck('坏模板优雅失败', r.get('success') is False and code == 2, f'code={code}')

# 2. 模板不存在
r, code = run(['--input', GOOD_IN, '--template', r'Z:\no.tpl', '--output', r'D:\oceanbase\tmp\jinan_report\qa\x.docx'])
ck('模板缺失优雅', r.get('success') is False, f'code={code}')

# 3. 采集目录不存在
r, code = run(['--input', r'Z:\nodir', '--template', GOOD_TPL, '--output', r'D:\oceanbase\tmp\jinan_report\qa\x.docx'])
ck('采集目录缺失优雅', r.get('success') is False, f'code={code}')

# 4. 缺必填参数
r, code = run([])
ck('缺参提示用法', code == 1)

# 5. 空 reportDate（应回落当前日期不崩）
r, code = run(['--input', GOOD_IN, '--template', GOOD_TPL,
               '--output', r'D:\oceanbase\tmp\jinan_report\qa\r5_nodate.docx'])
ck('空日期正常生成', r.get('success') is True, r.get('error', ''))

# 6. 损坏 zip 当采集包（GUI 路径已在 round2 验过 corrupt archive warning）
# CLI 侧: 目录存在但 AWR_Reports 为空
empty_dir = r'D:\oceanbase\tmp\jinan_report\qa\empty_collector'
import os
os.makedirs(empty_dir + r'\AWR_Reports', exist_ok=True)
os.makedirs(empty_dir + r'\OS_Info', exist_ok=True)
r, code = run(['--input', empty_dir, '--template', GOOD_TPL, '--output', r'D:\oceanbase\tmp\jinan_report\qa\x.docx'])
ck('空采集目录优雅', r.get('success') is False and 'sandata' in str(r.get('error', '')), r.get('error', ''))

# 7. --project 不存在的 id（回落 current 不崩）
r, code = run(['--input', GOOD_IN, '--template', GOOD_TPL,
               '--output', r'D:\oceanbase\tmp\jinan_report\qa\r5_ghostproj.docx',
               '--project', 'p_nonexistent'])
ck('幽灵项目ID回落', r.get('success') is True, r.get('error', ''))

print()
print(f'Round5: {len(PASS)} 过 / {len(FAIL)} 挂', FAIL and ('失败: ' + ', '.join(FAIL)) or '')
sys.exit(1 if FAIL else 0)
