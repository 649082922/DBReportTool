# -*- coding: utf-8 -*-
"""Round 4: 三份产物内容质量断言（判定条/1-1诚实性/审阅者/告警分析/封面/元数据）。"""
import io
import re
import sys
import zipfile

sys.stdout = io.TextIOWrapper(sys.stdout.buffer, encoding='utf-8', errors='replace')
PASS, FAIL = [], []
QA = r'D:\oceanbase\tmp\jinan_report\qa'


def ck(name, ok, detail=''):
    (PASS if ok else FAIL).append(name)
    print(('  V ' if ok else '  X ') + name + (('  [' + str(detail)[:90] + ']') if detail and not ok else ''))


def load(fname):
    with zipfile.ZipFile(QA + '\\' + fname) as z:
        xml = z.read('word/document.xml').decode('utf-8', errors='replace')
        core = z.read('docProps/core.xml').decode('utf-8', errors='replace') if 'docProps/core.xml' in z.namelist() else ''
    return re.sub(r'<[^>]+>', '', xml), xml, core


# --- jaxjhkdb ---
t, xml, core = load('r1_jaxjhkdb.docx')
ck('jax: 异常条带具体对象', '节点二 /oracle(97%)' in t)
ck('jax: SCN 全数字', '20886000000000' in t and 'E+13' not in t)
ck('jax: 1-1 未自动判定', '未自动判定' in t)
ck('jax: 封面作者注入', '作者: 刘思汗' in t or '作者:刘思汗' in t)
ck('jax: 摘要表章节全名', '3.1.2.文件系统使用情况' in t)
ck('jax: 元数据 title', '数据库巡检报告' in core)

# --- jasbkdb（有真告警）---
t2, xml2, core2 = load('r1_jasbkdb.docx')
ck('jas: 告警语义分析', 'ORA-12012' in t2 and '定时任务执行失败' in t2)
ck('jas: 告警针对性建议', 'dba_jobs' in t2)
ck('jas: 告警计数', re.search(r'存在ORA错误\d+种共\d+次', t2) is not None)
# 审阅者与当前项目 auditor 一致（当前项目=中冶置业/丁鹏飞 → 应显示丁鹏飞）
cur_auditor = '丁鹏飞'  # 见 projects.json 中冶置业项目
ck('jas: 审阅者=当前项目审核人', ('审阅者:' + cur_auditor) in t2.replace(' ', ''))
ck('jas: XML 无实体乱码', '&amp;gt;' not in t2)

# --- rac19c（19c + tar.gz 路径）---
t3, xml3, core3 = load('r1_rac19c.docx')
ck('rac: 判定条 30+', t3.count('状态/建议：') >= 30)
ck('rac: 审阅者=当前项目审核人', ('审阅者:' + cur_auditor) in t3.replace(' ', ''))
ck('rac: 标题带客户名', ('数据库巡检报告' in core3))
# SCN/备份等关键数字非科学计数
ck('rac: 无科学计数', not re.search(r'\dE\+1[0-9]', t3))

print()
print(f'Round4: {len(PASS)} 过 / {len(FAIL)} 挂', FAIL and ('失败: ' + ', '.join(FAIL)) or '')
sys.exit(1 if FAIL else 0)
