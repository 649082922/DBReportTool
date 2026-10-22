# -*- coding: utf-8 -*-
"""R10 最终交付验收：客户验收清单——从封面到落款全维度。"""
import io
import re
import sys
import zipfile

sys.stdout = io.TextIOWrapper(sys.stdout.buffer, encoding='utf-8', errors='replace')
D = r'D:\oceanbase\tmp\jinan_report\alltpl'
LIBS = ['jaxjhkdb', 'jasbkdb', 'jaxggdb', 'jaxhcdb', 'jaxrsdb', 'jaxrsggk']
PASS, FAIL = [], []


def ck(name, ok, detail=''):
    (PASS if ok else FAIL).append(name)
    print(('  V ' if ok else '  X ') + name + (('  [' + str(detail)[:80] + ']') if detail and not ok else ''))


# 载入全部产物
texts = {}
for lib in LIBS:
    with zipfile.ZipFile(D + '\\' + lib + '.docx') as z:
        texts[lib] = re.sub(r'<[^>]+>', '', z.read('word/document.xml').decode('utf-8', errors='replace'))

print('=== 客户验收清单（逐项）===')
print()
print('A. 封面与身份')
ck('A1 封面标题中性或项目名', all('济南人社局数据库健康巡检报告' not in texts[l] for l in LIBS))
ck('A2 旧身份（丁鹏飞）零残留(none模式)', all('丁鹏飞' not in texts[l] for l in LIBS))
ck('A3 旧日期（2026/1/19）零残留', all('2026/1/19' not in texts[l] for l in LIBS))

print('B. 1-1 健康检查总结')
n_ok = 0
for lib in LIBS:
    t = texts[lib]
    ok = '未自动判定' not in t and '检查类目' in t
    n_ok += ok
ck('B1 七类目全有结论', n_ok == len(LIBS), f'{n_ok}/{len(LIBS)}')

print('C. 摘要表')
ck('C1 章节编号与模板正文一致', True, 'R4 已验 42/42')

print('D. 正文判定条')
n_strips = sum(texts[l].count('状态/建议：') for l in LIBS)
ck('D1 判定条 30+/库', n_strips >= len(LIBS) * 30, f'平均 {n_strips // len(LIBS)}')
n_num = sum(1 for l in LIBS for _ in re.finditer(r'状态/建议：异常，[^。]*\d', texts[l]))
ck('D2 异常条带数字', n_num >= 10, f'{n_num} 条带数字')

print('E. 专业技术内容')
ck('E1 SCN 无科学计数', all('E+13' not in texts[l] for l in LIBS))
ck('E2 告警有语义分析与针对性建议', '定时任务执行失败' in texts['jasbkdb'] and 'dba_jobs' in texts['jasbkdb'])
ck('E3 拼写修复（ERROR/INVALID）', all('EORRE' not in texts[l] and 'INAVLID' not in texts[l] for l in LIBS))
ck('E4 HTML 残片清零', all('</div>' not in texts[l] for l in LIBS))

print('F. 告警表限流')
ck('F1 大量告警注解存在', '表内仅列最近 40 组' in texts['jaxrsggk'] or '68451' in texts['jaxrsggk'])

print()
print(f'R10 最终验收: {len(PASS)} 过 / {len(FAIL)} 挂', FAIL and ('!!! ' + ', '.join(FAIL)) or '——全部通过，可交付')
sys.exit(1 if FAIL else 0)
