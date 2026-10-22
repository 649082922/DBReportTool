# -*- coding: utf-8 -*-
"""对比两套模板 3.6 区段的编号段落序列，找出 Word 渲染差异源。"""
import io
import re
import sys
import zipfile

sys.stdout = io.TextIOWrapper(sys.stdout.buffer, encoding='utf-8', errors='replace')
ROOT = r'E:\xwechat_files\v649082922_74eb\msg\file\2026-10\济南260929巡检\260929巡检'

for lib in ['jasbkdb', 'jaxrsdb', 'jaxjhkdb']:
    path = ROOT + '\\济南人社局数据库健康巡检报告%s.docx' % lib
    with zipfile.ZipFile(path) as z:
        xml = z.read('word/document.xml').decode('utf-8', errors='replace')
    # 找到 "数据库备份"（ilvl=1 标题）之后到下一个 ilvl=1 之前的所有编号段
    seq = []
    for m in re.finditer(r'(?s)<w:p(?:>| [^>]*>).*?</w:p>', xml):
        seg = m.group(0)
        if 'PAGEREF' in seg:
            continue
        num = re.search(r'<w:numId w:val="(\d+)"', seg)
        if not num:
            # 检查有无编号重启标记 lvlOverride 或手动编号
            if re.search(r'<w:numPr>', seg) and ('备份' in ''.join(re.findall(r'<w:t[^>]*>([^<]*)</w:t>', seg))):
                t = ''.join(re.findall(r'<w:t[^>]*>([^<]*)</w:t>', seg)).strip()
                seq.append(('无numId', t[:20]))
            continue
        ilvl = re.search(r'<w:ilvl w:val="(\d+)"', seg)
        t = ''.join(re.findall(r'<w:t[^>]*>([^<]*)</w:t>', seg)).strip()
        if not t:
            continue
        seq.append((('ilvl=' + ilvl.group(1)) if ilvl else 'noIlvl', t[:24]))
    # 打印 数据库备份 前后的段
    out = []
    started = False
    for i, (lvl, t) in enumerate(seq):
        if '数据库备份' in t and 'ilvl=1' in lvl:
            started = True
        if started:
            out.append('%s %s' % (lvl, t))
            if len(out) > 8:
                break
        if 'ilvl=1' in lvl and started is False and '数据库性能' in t:
            break
    print('==', lib)
    for line in out[:8]:
        print('  ', line)
