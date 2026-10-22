# -*- coding: utf-8 -*-
"""从 jaxjhkdb 原始模板清洗 Oracle 通用空白底版。

清洗点位（全部经 dump 核实）：
1. 大标题（sz>=40 段）→ "数据库巡检报告"
2. 文档信息表值格：项目名称/主题/作者/日期 → 清空（保留标签）
3. 来自/给于/版本历史表：首数据行文本清空
4. 全局旧身份/旧日期（>text< 形态字节替换）
结构（标题/判定壳/图位 drawing/1-1/摘要表骨架）全保留——运行时回填。
"""
import io
import re
import shutil
import sys
import zipfile

sys.stdout = io.TextIOWrapper(sys.stdout.buffer, encoding='utf-8', errors='replace')
SRC = r'E:\xwechat_files\v649082922_74eb\msg\file\2026-10\济南260929巡检\260929巡检\济南人社局数据库健康巡检报告jaxjhkdb.docx'
OUT = r'F:\ai\开源软件\DBReportTool\engine-go\internal\docx\blank_oracle.docx'

with zipfile.ZipFile(SRC) as z:
    names = z.namelist()
    parts = {n: z.read(n) for n in names}

xml = parts['word/document.xml'].decode('utf-8')

# --- 1) 大标题 ---
def rewrite_para(seg, text):
    m = re.search(r'(?s)<w:t[^>]*>.*?</w:t>', seg)
    if not m:
        return seg
    head = seg[:m.start()] + '<w:t xml:space="preserve">%s</w:t>' % text
    rest = seg[m.end():]
    open_re = re.compile(r'<w:t(?:>| [^>]*/?>)')
    out, last = [], 0
    for mm in open_re.finditer(rest):
        e = rest.find('</w:t>', mm.end())
        if e < 0:
            continue
        out.append(rest[last:mm.end()])
        last = e
    out.append(rest[last:])
    return head + ''.join(out)

title_done = False
def title_sub(m):
    global title_done
    seg = m.group(0)
    if title_done:
        return seg
    plain = re.sub(r'<[^>]+>', '', seg)
    if '巡检报告' in plain and len(plain) <= 120 and re.search(r'<w:sz w:val="[3-9]\d"', seg):
        title_done = True
        return rewrite_para(seg, '数据库巡检报告')
    return seg

xml = re.sub(r'(?s)<w:p[ >].*?</w:p>', title_sub, xml)
print('1. 标题中性化:', title_done)

# --- 2) 文档信息表值格 ---
i = xml.find('项目名称')
tblS = xml.rfind('<w:tbl>', 0, i)
depth, j, end = 0, tblS, -1
while j < len(xml):
    if xml[j:j+7] == '<w:tbl>':
        depth += 1; j += 7
    elif xml[j:j+8] == '</w:tbl>':
        depth -= 1; j += 8
        if depth == 0:
            end = j; break
    else:
        j += 1
tbl = xml[tblS:end]

def clear_row_value(tbl, label):
    """清标签行值格的首 w:t 内容（标签格文本保留）。"""
    for m in re.finditer(r'(?s)<w:tr(?:>| [^>]*>).*?</w:tr>', tbl):
        row = m.group(0)
        if label not in re.sub(r'<[^>]+>', '', row):
            continue
        cells = list(re.finditer(r'(?s)<w:tc>.*?</w:tc>', row))
        for cm in cells:
            ctext = re.sub(r'<[^>]+>', '', cm.group(0))
            if label in ctext:  # 标签格
                continue
        # 值格 = 标签格的下一格：找标签格索引
        for k, cm in enumerate(cells):
            if label in re.sub(r'<[^>]+>', '', cm.group(0)) and k + 1 < len(cells):
                vm = cells[k + 1]
                vcell = vm.group(0)
                # 三格 [标签][:][值] 跳冒号
                if re.sub(r'<[^>]+>', '', vcell).strip() in (':', '：') and k + 2 < len(cells):
                    vm = cells[k + 2]
                    vcell = vm.group(0)
                nv = re.sub(r'(?s)(<w:t[^>]*>)[^<]*(</w:t>)', r'\1\2', vcell, count=1)
                tbl = tbl.replace(vcell, nv, 1)
                return tbl
    return tbl

for label in ['项目名称', '作者', '主题', '文档版本日期', '审阅日期', '审阅者']:
    tbl = clear_row_value(tbl, label)
xml = xml[:tblS] + tbl + xml[end:]
print('2. 文档信息表值格清空 ✓')

# --- 3) 来自/给于/版本历史 首数据行清空 ---
for label in ['来自', '给于', '版本编号']:
    ii = xml.find(label)
    if ii < 0:
        continue
    ts = xml.rfind('<w:tbl>', 0, ii)
    # 找该表完整范围
    d2, jj, e2 = 0, ts, -1
    while jj < len(xml):
        if xml[jj:jj+7] == '<w:tbl>':
            d2 += 1; jj += 7
        elif xml[jj:jj+8] == '</w:tbl>':
            d2 -= 1; jj += 8
            if d2 == 0:
                e2 = jj; break
        else:
            jj += 1
    t2 = xml[ts:e2]
    rows = list(re.finditer(r'(?s)<w:tr(?:>| [^>]*>).*?</w:tr>', t2))
    if len(rows) >= 2:
        r1 = rows[1].group(0)
        nr = re.sub(r'(?s)(<w:t[^>]*>)[^<]*(</w:t>)', r'\1\2', r1)
        t2 = t2.replace(r1, nr, 1)
        xml = xml[:ts] + t2 + xml[e2:]
print('3. 来自/给于/版本历史清空 ✓')

# --- 4) 全局旧身份/旧日期 ---
for old in ['丁鹏飞', '济南人社局', '2026/1/19', '2026-01-19', '2026年1月19日']:
    xml = xml.replace('>' + old + '<', '><')
print('4. 旧身份/日期清除 ✓')

parts['word/document.xml'] = xml.encode('utf-8')

# 校验合法性
import xml.dom.minidom as md
md.parseString(xml)
print('XML 合法 ✓')

with zipfile.ZipFile(OUT, 'w', zipfile.ZIP_DEFLATED) as z:
    for n in names:
        z.writestr(n, parts[n])
print('空白底版已生成:', OUT)
