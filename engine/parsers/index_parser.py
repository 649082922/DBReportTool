# -*- coding: utf-8 -*-
"""index.html 解析：Alert Errors 表 + AWR 选片表。"""
from __future__ import annotations

import os
import re

from bs4 import BeautifulSoup

from .sandata_parser import _table_rows


def parse_alert_errors(index_path: str, max_groups=8):
    """Alert Errors 表 -> {'groups': [...], 'codes': {...}, 'latest': str}

    group = {'time': str, 'codes': [ORA-xxxx...], 'messages': [...], 'trace': str}
    """
    with open(index_path, encoding='utf-8', errors='ignore') as f:
        soup = BeautifulSoup(f.read(), 'html.parser')
    h3 = None
    for h in soup.find_all('h3'):
        if 'Alert Errors' in h.get_text():
            h3 = h
            break
    if h3 is None:
        return {'groups': [], 'codes': {}, 'latest': ''}
    # h3 之后的第一个含 ORA- 或列头齐全的表
    tbl = None
    for t in soup.find_all('table'):
        if _after(h3, t):
            txt = t.get_text()
            if 'Error Code' in txt or 'ORA-' in txt:
                tbl = t
                break
    if tbl is None:
        return {'groups': [], 'codes': {}, 'latest': ''}
    rows = _table_rows(tbl)
    text_rows = [[c[0] for c in r] for r in rows]
    groups = []
    cur = None
    for r in text_rows[1:]:
        if not r or not r[0]:
            continue
        if re.match(r'\d{4}-\d{2}-\d{2} \d{2}:\d{2}:\d{2}', r[0]):   # 组头（rowspan 起始）
            cur = {'time': r[0], 'codes': [], 'messages': []}
            groups.append(cur)
        if cur is None:
            continue
        code = next((c for c in r if re.match(r'ORA-\d+', c)), None)
        msg = next((c for c in r[1:] if c and not c.startswith('ORA-') and '.trc' not in c), '')
        if code:
            cur['codes'].append(code)
            cur['messages'].append(msg)
    codes = {}
    for g in groups:
        for c in g['codes']:
            codes[c] = codes.get(c, 0) + 1
    latest = groups[-1]['time'] if groups else ''
    return {'groups': groups[-max_groups:], 'codes': codes, 'latest': latest,
            'total_groups': len(groups)}


def _after(a, b) -> bool:
    return (b.sourceline, b.sourcepos) >= (a.sourceline, a.sourcepos)


def parse_awr_pick(index_path: str, awr_dir: str):
    """AWR 选片表 -> [{'inst': '1', 'time': '2026-09-24 11:00', 'file': path}]

    规则（沿用手工流程）：每实例取 DB Time 列 Day 第 1 行的时间，
    在 AWR_Reports 里匹配 awrrpt_<inst>_dD1*_begin_end.html。
    """
    with open(index_path, encoding='utf-8', errors='ignore') as f:
        soup = BeautifulSoup(f.read(), 'html.parser')
    picks = []
    for t in soup.find_all('table'):
        txt = t.get_text()
        if 'DB Time' not in txt or 'Day' not in txt:
            continue
        rows = [[c[0] for c in r] for r in _table_rows(t)]
        # 行结构: [inst_no, inst_name, level, dbtime_d1, dbtime_n1, logical_d1, ...]
        per_inst = {}
        for r in rows:
            if not r or not r[0].isdigit():
                continue
            inst, name = r[0], r[1]
            dbtime_day1 = r[3] if len(r) > 3 else ''
            per_inst.setdefault(inst, {'name': name, 'day1': dbtime_day1})
        for inst, info in per_inst.items():
            tstr = _norm_time(info['day1'])
            picks.append({'inst': inst, 'name': info['name'], 'time': tstr})
        break
    # 匹配文件
    for p in picks:
        p['file'] = _match_awr_file(awr_dir, p['inst'], p['time'])
    return picks


def _norm_time(t: str) -> str:
    t = (t or '').strip()
    m = re.match(r'(\d{4}-\d{2}-\d{2})\s+(\d{2}:\d{2})', t)
    return f"{m.group(1)} {m.group(2)}" if m else t


def _match_awr_file(awr_dir: str, inst: str, time_str: str):
    if not os.path.isdir(awr_dir):
        return ''
    hhmm = time_str.split(' ')[-1].replace(':', '') if time_str else ''
    cands = []
    for f in sorted(os.listdir(awr_dir)):
        if re.match(rf'awrrpt_{inst}_dD1.*\.html$', f):
            cands.append(f)
    if not cands:
        return ''
    # dD1 文件的结束时间 == 选片时间（结束于该小时）
    for f in cands:
        m = re.search(r'_(\d{12})_(\d{12})\.html$', f)
        if m and (not hhmm or m.group(2).startswith(hhmm[:4])):
            return os.path.join(awr_dir, f)
    return os.path.join(awr_dir, cands[0])
