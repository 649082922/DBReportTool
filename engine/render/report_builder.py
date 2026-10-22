# -*- coding: utf-8 -*-
"""报告构建器：上期 docx 为底版，python-docx 原生替换（无截图）。

固化自 2026-09 手工批量流程（7 份报告实战）：
- 图位 = 巡检节表格"检查内容"单元格里的 drawing，按文档顺序对应固定节序列；
- 每图位删旧图后插入：原生数据表格（红字告警保真）或 matplotlib 趋势图；
- 状态/建议字段、摘要表、日期以 cell 级 API 更新（不再做 XML 锚替换）。
"""
from __future__ import annotations

import copy
import io
import re

from docx import Document
from docx.enum.text import WD_ALIGN_PARAGRAPH
from docx.oxml.ns import qn
from docx.shared import Mm, Pt, RGBColor

from .charts import trend_chart

RED = RGBColor(0x99, 0x00, 0x00)
GRAY = 'D9D9D9'

# 长表行数上限（对齐手工截图口径：顶部截 / 表头+尾部）
ROW_LIMITS = {'data_files': 60, 'invalid_objects': 60, 'undo_segments': 55,
              'rman': 45, 'top_10': 12, 'objects_in_system': 15, 'param': 64}


def _set_cell_text(cell, text, red=False, bold=False, size=6.5):
    cell.text = ''
    p = cell.paragraphs[0]
    run = p.add_run(str(text))
    run.font.size = Pt(size)
    run.font.name = 'Arial'
    run._element.rPr.rFonts.set(qn('w:eastAsia'), '微软雅黑')
    if red:
        run.font.color.rgb = RED
    if bold:
        run.bold = True


def _style_table(tbl):
    """细黑框 + 表头灰底（贴近 sandata 观感）。"""
    tblPr = tbl._tbl.tblPr
    borders = tblPr.makeelement(qn('w:tblBorders'), {})
    for edge in ('top', 'left', 'bottom', 'right', 'insideH', 'insideV'):
        e = borders.makeelement(qn(f'w:{edge}'), {})
        e.set(qn('w:val'), 'single')
        e.set(qn('w:sz'), '2')
        e.set(qn('w:color'), '666666')
        borders.append(e)
    tblPr.append(borders)


def fill_table(cell, rows, red_flag=None, row_limit=None, tail_mode=False):
    """把 [[(text, red)...]] 写入 cell 的嵌套表。red_flag(col_idx) 可附加判定。"""
    if row_limit and len(rows) > row_limit:
        if tail_mode:
            rows = [rows[0]] + rows[-(row_limit - 1):]
        else:
            rows = rows[:row_limit]
    n_rows, n_cols = len(rows), max(len(r) for r in rows) if rows else 0
    if n_rows == 0:
        return
    tbl = cell.add_table(rows=n_rows, cols=n_cols)
    _style_table(tbl)
    for i, r in enumerate(rows):
        for j, c in enumerate(r):
            text, red = (c if isinstance(c, tuple) else (c, False))
            if red_flag and not red:
                red = red_flag(j, text)
            tc = tbl.cell(i, j)
            _set_cell_text(tc, text, red=red, bold=(i == 0))
            if i == 0:
                tc._tc.get_or_add_tcPr().append(
                    tc._tc.makeelement(qn('w:shd'), {qn('w:fill'): GRAY}))


def insert_image(cell, png_bytes, width_mm=160):
    p = cell.paragraphs[0] if cell.paragraphs else cell.add_paragraph()
    p.alignment = WD_ALIGN_PARAGRAPH.CENTER
    p.add_run().add_picture(io.BytesIO(png_bytes), width=Mm(width_mm))


class ReportBuilder:
    def __init__(self, base_docx: str):
        self.doc = Document(base_docx)
        self.body = self.doc.element.body

    # ---------- 图位收集 ----------

    def collect_slots(self):
        """按文档顺序返回 [(cell, section_title)]——巡检表格里含 drawing 的单元格。"""
        slots = []
        cur = ''
        for child in self.body.iterchildren():
            tag = child.tag.split('}')[1]
            if tag == 'p':
                pPr = child.find(qn('w:pPr'))
                if pPr is not None and pPr.find(qn('w:pStyle')) is not None:
                    style = pPr.find(qn('w:pStyle')).get(qn('w:val') or '')
                    texts = ''.join(t.text or '' for t in child.findall('.//' + qn('w:t')))
                    if style.startswith(('Heading', '1', '2', '3')) and texts.strip():
                        cur = texts.strip()[:40]
            elif tag == 'tbl':
                if child.findall('.//' + qn('w:drawing')) or child.findall('.//' + qn('w:pict')):
                    for tc in child.findall('.//' + qn('w:tc')):
                        if tc.findall('.//' + qn('w:drawing')) or tc.findall('.//' + qn('w:pict')):
                            from docx.table import _Cell
                            slots.append((_Cell(tc, self.doc), cur))
        return slots

    def clear_slot(self, cell):
        """删除单元格内旧图及其所在空段落（保留首段）。"""
        for drawing in cell._tc.findall('.//' + qn('w:drawing')):
            drawing.getparent().remove(drawing)
        for pict in cell._tc.findall('.//' + qn('w:pict')):
            pict.getparent().remove(pict)

    # ---------- 文本更新 ----------

    def replace_across_runs(self, old, new):
        """跨 run 文本替换（日期等被拆分的串）。"""
        W_T = qn('w:t')
        for p in self.doc.paragraphs:
            full = ''.join(t.text or '' for t in p._p.findall('.//' + W_T))
            if old not in full:
                continue
            self._replace_in_paragraph(p, old, new)
        for tbl in self.doc.tables:
            for row in tbl.rows:
                for cell in row.cells:
                    for p in cell.paragraphs:
                        full = ''.join(t.text or '' for t in p._p.findall('.//' + W_T))
                        if old in full:
                            self._replace_in_paragraph(p, old, new)

    def _replace_in_paragraph(self, p, old, new):
        W_T = qn('w:t')
        ts = p._p.findall('.//' + W_T)
        texts = [t.text or '' for t in ts]
        full = ''.join(texts)
        i = full.find(old)
        while i >= 0:
            j = i + len(old)
            acc = 0
            affected = []
            for k, t in enumerate(texts):
                a, b = acc, acc + len(t)
                if b > i and a < j:
                    affected.append(k)
                acc = b
            if affected:
                k0, kL = affected[0], affected[-1]
                pre = texts[k0][:i - sum(len(x) for x in texts[:k0])]
                suf_off = j - sum(len(x) for x in texts[:kL])
                suf = texts[kL][suf_off:]
                ts[k0].text = pre + new + (suf if k0 == kL else '')
                if k0 != kL:
                    ts[kL].text = suf
                for k in affected[1:-1]:
                    if k not in (k0, kL):
                        ts[k].text = ''
                texts = [t.text or '' for t in ts]
                full = ''.join(texts)
            i = full.find(old, i + len(new))

    def set_status_fields(self, judge_text, status=None, advice=None):
        """定位含判定标准文本的表，更新其后行内的 状态/建议 值。"""
        for tbl in self.doc.tables:
            txt = '\n'.join(c.text for r in tbl.rows for c in r.cells)
            if judge_text not in txt:
                continue
            vals = {}
            for r in tbl.rows:
                cells = [c.text.strip() for c in r.cells]
                for i, c in enumerate(cells[:-1]):
                    if c == '状态' and status is not None and 'status' not in vals:
                        vals['status'] = r.cells[i + 1] if i + 1 < len(r.cells) else r.cells[-1]
                    elif c == '建议' and advice is not None and 'advice' not in vals:
                        vals['advice'] = r.cells[i + 1] if i + 1 < len(r.cells) else r.cells[-1]
            if 'status' in vals and status is not None:
                _set_cell_text(vals['status'], status, red=(status == '异常'), size=9)
            if 'advice' in vals and advice is not None:
                _set_cell_text(vals['advice'], advice, size=9)
            return True
        return False

    def append_summary_rows(self, rows):
        """摘要表（表头含"问题描述"）追加行。"""
        for tbl in self.doc.tables:
            head = ''.join(c.text for c in tbl.rows[0].cells) if tbl.rows else ''
            if '问题描述' in head:
                for seq, desc, sec, level in rows:
                    r = tbl.add_row()
                    _set_cell_text(r.cells[0], seq, size=9)
                    _set_cell_text(r.cells[1], desc, red=(level == '高'), size=9)
                    for i, c in enumerate(r.cells[2:], start=2):
                        _set_cell_text(c, sec if i == 2 else level, size=9)
                return True
        return False

    def clear_summary_data_rows(self):
        """清空摘要表现有数据行（保留表头）。"""
        for tbl in self.doc.tables:
            head = ''.join(c.text for c in tbl.rows[0].cells) if tbl.rows else ''
            if '问题描述' in head and len(tbl.rows) > 1:
                while len(tbl.rows) > 1:
                    tr = tbl.rows[-1]._tr
                    tr.getparent().remove(tr)
                return True
        return False

    def save(self, out_path, clean_media=True):
        self.doc.save(out_path)
        if clean_media:
            _strip_orphan_media(out_path)


def _strip_orphan_media(docx_path):
    """重打包：清理 document.xml 已不引用的旧图。

    python-docx 按 rels 条目加载 part，因此必须三步走：
    1. 找出 document.xml 实际引用的 rId；
    2. 从 word/_rels/document.xml.rels 删除"无引用且 Target 为 media"的条目；
    3. 跳过不再被任何 rels 指向的 media 文件。
    其他部件（页眉/页脚等）的 rels 一律不动。
    """
    import zipfile, shutil, tempfile
    z = zipfile.ZipFile(docx_path)
    doc = z.read('word/document.xml').decode('utf-8')
    used_rids = set(re.findall(r'r:(?:embed|id|link)="(rId\d+)"', doc))
    rels_name = 'word/_rels/document.xml.rels'
    rels = z.read(rels_name).decode('utf-8')
    dropped_media = set()

    def _keep(m):
        tag = m.group(0)
        rid_m = re.search(r'Id="(rId\d+)"', tag)
        tgt_m = re.search(r'Target="([^"]+)"', tag)
        if rid_m and tgt_m and 'media/' in tgt_m.group(1) and rid_m.group(1) not in used_rids:
            dropped_media.add('word/' + tgt_m.group(1).lstrip('/'))
            return ''
        return tag

    rels2 = re.sub(r'<Relationship\b[^>]*/>', _keep, rels)
    # 其他部件 rels 指向的 media 需保留
    other_media = set()
    for n in z.namelist():
        if n.endswith('.rels') and n != rels_name:
            for t in re.findall(r'Target="([^"]*media/[^"]+)"', z.read(n).decode('utf-8', errors='ignore')):
                other_media.add('word/' + t.lstrip('/'))
    dropped_media -= other_media

    tmp = tempfile.mktemp(suffix='.docx')
    with zipfile.ZipFile(tmp, 'w', zipfile.ZIP_DEFLATED) as zo:
        for n in z.namelist():
            if n == rels_name:
                zo.writestr(n, rels2)
            elif n in dropped_media:
                continue
            else:
                zo.writestr(n, z.read(n))
    z.close()
    shutil.move(tmp, docx_path)
