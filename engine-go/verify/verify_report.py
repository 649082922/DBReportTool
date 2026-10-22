# -*- coding: utf-8 -*-
"""DBReportTool 报告产物回归验证。

用法:
  py verify_report.py <生成的docx> [<pdf>]   # 有 PDF 时追加视觉层检查

检查项 = 2026-10 换期治理全量回归点(结构层必跑, 视觉层可选)。
退出码 0=全过, 1=有失败。
"""
import re
import sys
import io
import os
import zipfile
import tempfile

sys.stdout = io.TextIOWrapper(sys.stdout.buffer, encoding='utf-8', errors='replace')

CHECKS = []


def check(name, ok, detail=''):
    CHECKS.append((name, bool(ok), detail))
    print(('  ✓ ' if ok else '  ✗ ') + name + (f'  [{detail}]' if detail and not ok else ''))


def main():
    docx_path = sys.argv[1]
    pdf_path = sys.argv[2] if len(sys.argv) > 2 else None

    with zipfile.ZipFile(docx_path) as z:
        xml = z.read('word/document.xml').decode('utf-8', errors='replace')
        names = z.namelist()
        core = z.read('docProps/core.xml').decode('utf-8', errors='replace') if 'docProps/core.xml' in names else ''

    t = re.sub(r'<[^>]+>', '', xml)

    print('== 结构层 ==')
    # XML 合法性
    import xml.dom.minidom as md
    try:
        md.parseString(xml)
        check('document.xml 合法', True)
    except Exception as e:
        check('document.xml 合法', False, str(e)[:60])

    n_strips = t.count('状态/建议：')
    check('判定条 30+ 条(状态/建议：)', n_strips >= 30, str(n_strips))
    check('上期残留清零(2026-01-19)', '2026-01-19' not in t)
    check('SCN 无科学计数(E+13)', 'E+13' not in t)
    check('切换矩阵边界天注解', '采集窗口边界' in t)
    check('跨页表头标记 tblHeader', xml.count('<w:tblHeader/>') >= 30, str(xml.count('<w:tblHeader/>')))
    check('拼写修复(ERROR/INVALID/asmadmin/Tablespace)', all(s not in t for s in ['EORRE', 'INAVLID', 'asmadin']) and 'Tablspace' not in t)
    check('HTML 残片清零', '</div>' not in t and '< /div>' not in t)
    check('告警空表有占位(或有数据)', '本期无 ORA 错误记录' in t or 'ORA-' in t)
    check('无"建议：建议"重字', '建议：建议' not in t)
    check('摘要表章节带编号', bool(re.search(r'\d\.\d\.\d+\.[\w一-鿿]+', t)))
    check('元数据干净(无第三方残留)', 'Migration Manual' not in core and 'custom.xml' not in names and 'app.xml' not in names)
    check('异常判定带具体对象', bool(re.search(r'异常，[一-鿿][^：]{4,}[：:]', t)))

    n_fail = sum(1 for _, ok, _ in CHECKS if not ok)
    if pdf_path and os.path.exists(pdf_path) and n_fail == 0:
        print('== 视觉层 ==')
        try:
            import fitz
            doc = fitz.open(pdf_path)
            # 矩阵行距
            for i in range(len(doc)):
                pt = doc[i].get_text()
                if '切换频率' in pt and '08/29' in pt:
                    words = doc[i].get_text('words')
                    dates = sorted(round(w[1], 1) for w in words if w[4].count('/') == 1 and len(w[4]) == 5 and w[4][0].isdigit())
                    bad = sum(1 for k in range(len(dates) - 1) if not 5.8 <= dates[k + 1] - dates[k] <= 7.2)
                    check('矩阵行距均匀', bad == 0, f'{bad} 异常')
                    break
            # 参数表续页表头
            hdr_pages = sum(1 for i in range(8, min(24, len(doc))) if 'Parameter Name' in doc[i].get_text())
            check('参数表续页列表头', hdr_pages >= 12, str(hdr_pages))
            title = doc.metadata.get('title') or ''
            check('PDF 元数据 title 干净(项目联动)', title.endswith('数据库巡检报告') and 'Migration' not in title, title)
        except ImportError:
            print('  (PyMuPDF 不可用, 跳过视觉层)')

    n_fail = sum(1 for _, ok, _ in CHECKS if not ok)
    print(f'\n{"全部通过" if n_fail == 0 else f"{n_fail} 项失败"}: 共 {len(CHECKS)} 项')
    return 0 if n_fail == 0 else 1


if __name__ == '__main__':
    sys.exit(main())
