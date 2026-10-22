# -*- coding: utf-8 -*-
import io
import re
import sys
import zipfile

sys.stdout = io.TextIOWrapper(sys.stdout.buffer, encoding='utf-8', errors='replace')
with zipfile.ZipFile(r'E:\xwechat_files\v649082922_74eb\msg\file\2026-10\济南260929巡检\260929巡检\济南人社局数据库健康巡检报告jasbkdb.docx') as z:
    styles = z.read('word/styles.xml').decode('utf-8', errors='replace')
    docxml = z.read('word/document.xml').decode('utf-8', errors='replace')

for sid in ['25', '117', '197', '139', '38', '151', '94']:
    m = re.search(r'(?s)<w:style [^>]*w:styleId="%s"[^>]*>.*?</w:style>' % sid, styles)
    if m:
        nm = re.search(r'<w:name w:val="([^"]+)"', m.group(0))
        num = re.search(r'<w:numId w:val="(\d+)"', m.group(0))
        ilvl = re.search(r'<w:ilvl w:val="(\d+)"', m.group(0))
        print('样式%s: name=%s numId=%s ilvl=%s' % (sid, nm.group(1) if nm else '?',
                                                    num.group(1) if num else '-', ilvl.group(1) if ilvl else '-'))

# 正文标题段（非 TOC）：列出样式+文本，按文档顺序
print()
print('=== 正文标题（样式25非TOC + 其他候选）===')
count = 0
for m in re.finditer(r'(?s)<w:p(?:>| [^>]*>).*?</w:p>', docxml):
    seg = m.group(0)
    st = re.search(r'<w:pStyle w:val="(25|117|197|139)"/>', seg)
    if not st or 'PAGEREF' in seg or 'HYPERLINK' in seg:
        continue
    t = ''.join(re.findall(r'<w:t[^>]*>([^<]*)</w:t>', seg)).strip()
    if t:
        count += 1
        print(f'{st.group(1):>3} {t[:32]}')
print('合计:', count)
