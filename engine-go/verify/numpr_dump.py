# -*- coding: utf-8 -*-
"""列出模板中所有带自动编号引用（numPr）的正文段落：层级结构一目了然。"""
import io
import re
import sys
import zipfile

sys.stdout = io.TextIOWrapper(sys.stdout.buffer, encoding='utf-8', errors='replace')
TPL = r'E:\xwechat_files\v649082922_74eb\msg\file\2026-10\济南260929巡检\260929巡检\济南人社局数据库健康巡检报告jasbkdb.docx'
with zipfile.ZipFile(TPL) as z:
    xml = z.read('word/document.xml').decode('utf-8', errors='replace')

for m in re.finditer(r'(?s)<w:p(?:>| [^>]*>).*?</w:p>', xml):
    seg = m.group(0)
    if 'PAGEREF' in seg:
        continue
    num = re.search(r'<w:numId w:val="(\d+)"', seg)
    if not num:
        continue
    ilvl = re.search(r'<w:ilvl w:val="(\d+)"', seg)
    st = re.search(r'<w:pStyle w:val="([^"]+)"', seg)
    t = ''.join(re.findall(r'<w:t[^>]*>([^<]*)</w:t>', seg)).strip()
    if t:
        print('num=%s ilvl=%s 样式=%-4s %s' % (num.group(1), ilvl.group(1) if ilvl else '-',
                                                 st.group(1) if st else '-', t[:30]))
