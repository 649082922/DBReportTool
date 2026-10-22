# -*- coding: utf-8 -*-
"""章节编号一致性：docx 摘要表注入编号 vs PDF 正文真实标题编号。"""
import io
import re
import subprocess
import sys
import zipfile

sys.stdout = io.TextIOWrapper(sys.stdout.buffer, encoding='utf-8', errors='replace')
OUTDIR = r'D:\oceanbase\tmp\jinan_report\alltpl'
LIBS = ['jaxjhkdb', 'jasbkdb', 'jaxggdb', 'jaxhcdb', 'jaxrsdb', 'jaxrsggk']

# 我们注入的 7 个章节名（sectionFullName 值的名称部分）
SECTIONS = ['文件系统使用情况', '日志文件切换频率', 'SCN Headroom情况',
            '数据库告警日志情况', '表空间', '无效对象', '备份集']

for lib in LIBS:
    docx_path = OUTDIR + '\\' + lib + '.docx'
    pdf_path = OUTDIR + '\\' + lib + '.pdf'
    # 转 PDF
    subprocess.run(['powershell', '-NoProfile', '-Command',
                    '$w = New-Object -ComObject Word.Application; $w.Visible = $false; '
                    '$d = $w.Documents.Open(\'%s\', $false, $true); '
                    '$d.SaveAs(\'%s\', 17); $d.Close(0); $w.Quit()' % (docx_path, pdf_path)],
                   capture_output=True, timeout=300)
    # 1) docx 摘要表注入编号
    with zipfile.ZipFile(docx_path) as z:
        xml = z.read('word/document.xml').decode('utf-8', errors='replace')
    injected = {}
    for name in SECTIONS:
        m = re.search(r'(\d+(?:\.\d+)+)\.' + re.escape(name), xml)
        if m:
            injected[name] = m.group(1)
    # 2) PDF 真实标题编号
    import fitz
    doc = fitz.open(pdf_path)
    full = '\n'.join(doc[i].get_text() for i in range(len(doc)))
    real = {}
    for name in SECTIONS:
        # 标题形如 "3.2.7. 日志文件切换频率" 或 "3.2.7 日志文件切换频率"
        m = re.search(r'(\d+(?:\.\d+)+)[.、\s]*\s*' + re.escape(name), full)
        if m:
            real[name] = m.group(1)
    # 对照
    bad = []
    for name in SECTIONS:
        iv = injected.get(name)
        rv = real.get(name)
        if iv and rv and iv != rv:
            bad.append('%s: 注入%s≠真实%s' % (name, iv, rv))
        elif not rv and iv:
            bad.append('%s: PDF未见标题(注入%s)' % (name, iv))
    status = '一致 ✓' if not bad else '不一致: ' + '; '.join(bad)
    print('[%s] %s' % (lib, status))
    print('    注入: %s' % {k: injected[k] for k in SECTIONS if k in injected})
    print('    真实: %s' % {k: real[k] for k in SECTIONS if k in real})
