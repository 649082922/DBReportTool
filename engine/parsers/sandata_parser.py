# -*- coding: utf-8 -*-
"""sandata_report_v11_*_Basic.html 解析器。

结构约定（由 2026-09 济南 6 套库实测固化）：
- 报告体为 25 个 <a name="xxx"> 锚点段，目录区可能重复出现锚名，取最后一个；
- 一个锚点段可含多张表：
    redo_logs            = Redo Logs 组清单 + Redo Log Switches 矩阵
    undo_segment_contention = V$ROLLSTAT 争用表 + Wait statistics 表
- 单元格内 <font color='red'> 视为采集端告警标记，解析为 ('文本', True)；
  其余为 ('文本', False)。
"""
from __future__ import annotations

import re
from dataclasses import dataclass, field
from typing import Optional

from bs4 import BeautifulSoup, Tag

# 锚点在文档中的顺序（也是报告章节顺序）
ANCHOR_ORDER = [
    'version', 'initialization_parameters', 'nls_parameters', 'control_files',
    'database_instance_overview', 'redo_logs', 'scn_report',
    'tablespaces', 'data_files', 'tablespace_to_owner',
    'undo_retention_parameters', 'undo_segment_contention', 'undo_segments',
    'rman_backup_control_files', 'rman_backup_pieces', 'rman_backup_sets',
    'rman_backup_spfile', 'rman_configuration',
    'invalid_objects', 'objects_in_the_system_tablespace',
    'tables_suffering_from_row_chaining_migration', 'top_10_segments_by_size',
]


def _cell(cell: Tag):
    """单元格 -> ('文本', 是否红字告警)。sandata 告警色为 red / #990000。"""
    for f in cell.find_all('font'):
        color = (f.get('color') or '').strip().lower().lstrip('#')
        if color in ('red', '990000', 'darkred'):
            return (cell.get_text(strip=True), True)
    return (cell.get_text(strip=True), False)


def _table_rows(table: Tag):
    rows = []
    for tr in table.find_all('tr'):
        cells = tr.find_all(['td', 'th'])
        if not cells:
            continue
        rows.append([_cell(c) for c in cells])
    return rows


@dataclass
class SandataReport:
    sections: dict = field(default_factory=dict)     # anchor -> [table_rows...]
    scn: dict = field(default_factory=dict)          # {time, value, headroom}
    redo_switches: dict = field(default_factory=dict)  # {rows, average, total}
    db_name: str = ''
    db_version: str = ''
    instances: list = field(default_factory=list)

    def rows(self, anchor: str, table_idx: int = 0):
        tables = self.sections.get(anchor) or []
        if table_idx >= len(tables):
            return []
        return tables[table_idx]

    def texts(self, anchor: str, table_idx: int = 0):
        """纯文本行（丢告警标记），便于渲染与规则判定。"""
        return [[c[0] for c in row] for row in self.rows(anchor, table_idx)]


def parse_sandata(html_path: str) -> SandataReport:
    with open(html_path, encoding='utf-8', errors='ignore') as f:
        soup = BeautifulSoup(f.read(), 'html.parser')

    rep = SandataReport()
    anchors = soup.find_all('a', attrs={'name': True})

    # 按锚点切段：段 = 锚点元素之后、下一锚点之前的所有表
    for i, a in enumerate(anchors):
        name = a.get('name')
        if name not in ANCHOR_ORDER:
            continue
        # 跳过目录区：同名锚点取最后一次出现
        if i + 1 < len(anchors) and any(
                b.get('name') == name for b in anchors[i + 1:]):
            continue
        nxt = anchors[i + 1] if i + 1 < len(anchors) else None
        tables = []
        for t in a.find_all_next('table'):
            if nxt is None or (nxt in t.descendants) or t.previous_siblings is None:
                pass
            # 表必须在本段内：文档顺序位于 a 与 nxt 之间
            if nxt is not None and _is_before(nxt, t):
                break
            tables.append(_table_rows(t))
            if nxt is None and len(tables) > 30:
                break
        rep.sections[name] = tables

    _parse_scn(rep)
    _parse_redo_switches(rep)
    _parse_db_info(rep)
    return rep


def _is_before(a: Tag, b: Tag) -> bool:
    """文档顺序上 a 是否在 b 之前（含同一元素）。"""
    # BeautifulSoup 无 compareDocumentPosition；用源码位置比较
    return (a.sourceline, a.sourcepos) <= (b.sourceline, b.sourcepos)


def _parse_scn(rep: SandataReport):
    rows = rep.texts('scn_report')
    for r in rows:
        if len(r) == 3 and re.match(r'\d{4}-\d{2}-\d{2}', r[0]):
            rep.scn = {'time': r[0], 'value': r[1], 'headroom': r[2]}
            break


def _parse_redo_switches(rep: SandataReport):
    """redo_logs 段第二张表：Day/Time × 00-23 × Total 矩阵 + Average/Total 行。"""
    tables = rep.sections.get('redo_logs') or []
    for rows in tables:
        if not rows:
            continue
        head = [c[0] for c in rows[0]]
        if 'Day/Time' in ' '.join(head) or 'Total' in head:
            rep.redo_switches = {'rows': rows[1:]}
            for r in rows[1:]:
                t = [c[0] for c in r]
                if t and t[0].startswith('Average'):
                    rep.redo_switches['average'] = t[-1]
                elif t and t[0].startswith('Total'):
                    rep.redo_switches['total'] = t[-1]
            break


def _parse_db_info(rep: SandataReport):
    for r in rep.texts('version'):
        for c in r:
            m = re.search(r'Release\s+([\d.]+)', c)
            if m:
                rep.db_version = m.group(1)
    # 实例名：redo_logs 清单表第一列（Instance Name），去重保序
    for r in rep.texts('redo_logs', 0):
        if r and r[0] and r[0] not in rep.instances and not r[0].startswith('Instance'):
            rep.instances.append(r[0])
    # 库名：Instance Overview 第一格（Database Name 值）
    ov = rep.texts('database_instance_overview')
    for r in ov:
        for c in r:
            if re.match(r'^[A-Z][A-Z0-9_]{2,}$', c or ''):
                rep.db_name = c
                break
        if rep.db_name:
            break
