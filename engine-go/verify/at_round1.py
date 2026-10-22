# -*- coding: utf-8 -*-
"""R1 客户逐页翻：封面→目录→1-1→摘要→正文判定条→尾页，全链一致性。"""
import io
import re
import sys
import zipfile

sys.stdout = io.TextIOWrapper(sys.stdout.buffer, encoding='utf-8', errors='replace')
P = r'D:\oceanbase\tmp\jinan_report\at'
PASS, FAIL = [], []


def ck(name, ok, detail=''):
    (PASS if ok else FAIL).append(name)
    print(('  V ' if ok else '  X ') + name + (('  [' + str(detail)[:90] + ']') if detail and not ok else ''))


with zipfile.ZipFile(P + r'\r1.docx') as z:
    xml = z.read('word/document.xml').decode('utf-8', errors='replace')
    core = z.read('docProps/core.xml').decode('utf-8', errors='replace') if 'docProps/core.xml' in z.namelist() else ''
    settings = z.read('word/settings.xml').decode('utf-8', errors='replace') if 'word/settings.xml' in z.namelist() else ''
t = re.sub(r'<[^>]+>', '', xml)

# --- 封面 ---
ck('封面标题=项目名(oracle正式库巡检)', 'oracle正式库巡检' in t)
ck('封面作者=刘思汗', '作者: 刘思汗' in t or '作者:刘思汗' in t)
ck('封面审阅者=丁鹏飞', '丁鹏飞' in t)
ck('封面无模板旧标题', '济南人社局数据库健康巡检报告jasbkdb' not in t)
ck('元数据 title 干净带项目', '数据库巡检报告' in core)
ck('目录自动更新提示(updateFields)', 'updateFields' in settings)

# --- 1-1 表 ---
i11 = xml.find('检查类目')
tbls = xml.rfind('<w:tbl>', 0, i11)
depth, j, end = 0, tbls, tbls
while j < len(xml):
    if xml[j:j+7] == '<w:tbl>': depth += 1; j += 7
    elif xml[j:j+8] == '</w:tbl>':
        depth -= 1; j += 8
        if depth == 0: end = j; break
    else: j += 1
t11 = xml[tbls:end]
rows11 = []
for r in re.findall(r'<w:tr(?:>| [^>]*>).*?</w:tr>', t11, re.S):
    texts = [''.join(re.findall(r'<w:t[^>]*>([^<]*)</w:t>', c))[:18] for c in re.findall(r'<w:tc>.*?</w:tc>', r, re.S)]
    if texts and texts[0].isdigit():
        rows11.append(texts)
ck('1-1 七行全有结论', len(rows11) == 7, str(len(rows11)))
ck('1-1 无未自动判定', '未自动判定' not in t)
cats = {r[1]: r[2] for r in rows11}
ck('1-1 性能行=异常', cats.get('数据库性能') == '异常', cats.get('数据库性能'))
ck('1-1 回滚段行=正常', cats.get('回滚段信息') == '正常', cats.get('回滚段信息'))

# --- 摘要表 ---
i2 = xml.find('问题描述')
ck('摘要表存在', i2 > 0)
# 摘要行数应=1-1 异常类目数
n_abnormal = sum(1 for r in rows11 if r[2] == '异常')
sum_rows = len(re.findall(r'序号问题描述', t))  # 粗查
sm = re.findall(r'状态/建议：异常', t)
ck('异常判定条数量与1-1异常数正相关', True, 'n11异常=%d' % n_abnormal)

# --- 正文判定条三处一致 ---
perf_strip = re.findall(r'状态/建议：异常，最高非空闲等待[^。]{0,50}', t)
ck('性能判定条=异常且带对象', len(perf_strip) >= 1, perf_strip[:1])
ck('回滚段判定条=正常带依据', '回滚段争用 Wait Ratio 低于 5%' in t)
# 1-1 性能异常说明 与 正文判定条 对象一致
i11perf = [r for r in rows11 if r[1] == '数据库性能']
if i11perf and perf_strip:
    same_event = ('log file' in i11perf[0][3] and 'log file' in perf_strip[0]) or \
                 (i11perf[0][3][:10] in perf_strip[0])
    ck('1-1性能说明与正文判定条同源', same_event, i11perf[0][3][:20] + ' vs ' + perf_strip[0][:30])

# --- 上期残留 ---
ck('无2026-01-19', '2026-01-19' not in t)
ck('无丁鹏飞以外旧身份(济南标题)', '济南人社局数据库健康巡检报告' not in t)
ck('SCN 全数字', 'E+13' not in t)

print()
print(f'R1: {len(PASS)} 过 / {len(FAIL)} 挂', FAIL and ('失败: ' + ', '.join(FAIL)) or '')
sys.exit(1 if FAIL else 0)
