# -*- coding: utf-8 -*-
"""os_report_<host>.html 解析：7 个 h2 段 -> 表格。"""
from __future__ import annotations

import re

from bs4 import BeautifulSoup

from .sandata_parser import _table_rows


def parse_os_report(html_path: str) -> dict:
    """返回 {h2标题关键词: {meta_rows, tables:[rows...]}}。

    关键词规范化：File System Usage / OS Configuration / OS Naming Resolution /
    OS Users / OS Groups / OS Kernel Settings / OS Required Packages
    """
    with open(html_path, encoding='utf-8', errors='ignore') as f:
        soup = BeautifulSoup(f.read(), 'html.parser')
    out = {}
    h2s = soup.find_all('h2')
    for i, h2 in enumerate(h2s):
        title = re.sub(r'\s+', ' ', h2.get_text(strip=True)).rstrip(' :')
        nxt = h2s[i + 1] if i + 1 < len(h2s) else None
        tables = []
        # h2 与下一 h2 之间的表（os_report 是简单平铺结构）
        for t in h2.find_all_next('table'):
            if nxt is not None and _before(nxt, t):
                break
            tables.append(_table_rows(t))
        # OS Configuration 段是 Name/Value 双列表
        out[title] = tables
    return out


def _before(a, b) -> bool:
    return (a.sourceline, a.sourcepos) <= (b.sourceline, b.sourcepos)


def fs_usage_rows(os_sections: dict):
    """File System Usage 表 -> 纯文本行。"""
    for title, tables in os_sections.items():
        if 'File System Usage' in title:
            return [[c[0] for c in r] for t in tables for r in t]
    return []


def os_config_rows(os_sections: dict):
    kv = {}
    for title, tables in os_sections.items():
        if 'Operation System Configuration' in title or 'OS Configuration' in title:
            for rows in tables:
                for r in rows:
                    cells = [c[0] for c in r]
                    for i in range(0, len(cells) - 1, 2):
                        kv[cells[i]] = cells[i + 1]
    return kv


def check_df(os_sections: dict, threshold_pct=85):
    """文件系统判定 -> [异常挂载点行]。"""
    bad = []
    for r in fs_usage_rows(os_sections):
        if len(r) < 6 or not r[0]:
            continue
        m = re.search(r'(\d+)%', r[5] if '%' in r[5] else r[5])
        use = None
        for cell in r:
            mm = re.fullmatch(r'(\d+)%', cell.strip())
            if mm:
                use = int(mm.group(1))
                break
        if use is not None and use >= threshold_pct:
            bad.append({'filesystem': r[0], 'mount': r[-1], 'use_pct': use})
    return bad
