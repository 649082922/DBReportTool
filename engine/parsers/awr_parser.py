# -*- coding: utf-8 -*-
"""awrrpt_*.html 简版解析：头部信息 + Load Profile + Top Foreground Events + SQL 段。

定位法：AWR 的表格标题多为表外裸文本节点，按文档顺序（sourceline/pos）
取 marker 文本之后的第一张表。
"""
from __future__ import annotations

import re

from bs4 import BeautifulSoup, NavigableString

from .sandata_parser import _table_rows


def _pos(el):
    return (el.sourceline or 0, el.sourcepos or 0)


def _table_after_text(soup, marker):
    """文档顺序上 marker 文本之后的第一张表。"""
    best = None
    best_pos = None
    for s in soup.descendants:
        if isinstance(s, NavigableString) and marker in s:
            p = _pos(s)
            if best_pos is None or p < best_pos:
                best_pos = p
    if best_pos is None:
        return None
    for t in soup.find_all('table'):
        if _pos(t) > best_pos:
            return t
    return None


def parse_awr_head(html_path: str) -> dict:
    """-> {'info', 'load_profile', 'top_events', 'top_sql', 'snap'}"""
    with open(html_path, encoding='utf-8', errors='ignore') as f:
        soup = BeautifulSoup(f.read(), 'html.parser')
    out = {'info': [], 'load_profile': [], 'top_events': [], 'top_sql': [], 'snap': ''}

    tables = soup.find_all('table')
    if tables:
        for r in _table_rows(tables[0])[:14]:
            cells = [c[0] for c in r if c[0]]
            for i in range(0, len(cells) - 1, 2):
                out['info'].append([cells[i], cells[i + 1]])
        txt = tables[0].get_text()
        m = re.search(r'Snaps:\s*(\S+)\s*-\s*(\S+)', txt)
        if m:
            out['snap'] = f"{m.group(1)}-{m.group(2)}"

    for key, marker in [('load_profile', 'Load Profile'),
                        ('top_events', 'Foreground Events by Total Wait Time'),
                        ('top_sql', 'SQL ordered by Elapsed')]:
        t = _table_after_text(soup, marker)
        if t is not None:
            out[key] = [[c[0] for c in r] for r in _table_rows(t)][:14]
    return out
