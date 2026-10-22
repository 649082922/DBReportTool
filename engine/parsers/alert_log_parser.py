# -*- coding: utf-8 -*-
"""alert_<inst>.log.html 解析：日志切换矩阵 + ORA 错误统计。"""
from __future__ import annotations

import re
from collections import defaultdict
from datetime import datetime

from bs4 import BeautifulSoup

DATE_RE = re.compile(r'^\w{3} \w{3} \d{2} \d{2}:\d{2}:\d{2} \d{4}')
SWITCH_RE = re.compile(r'Thread \d+ advanced to log sequence')


def _lines(html_path: str):
    with open(html_path, encoding='utf-8', errors='ignore') as f:
        soup = BeautifulSoup(f.read(), 'html.parser')
    for ln in soup.get_text().splitlines():
        yield ln.strip()


def switch_matrix(html_path: str):
    """-> {'days': [{day, hours[24], total}], 'average', 'total', 'span'}（按真实日期排序，支持跨年）"""
    m = {}          # datetime.date -> [24]
    cur = None
    for ln in _lines(html_path):
        if DATE_RE.match(ln):
            cur = ln
        elif cur and SWITCH_RE.search(ln):
            try:
                dt = datetime.strptime(cur.strip(), '%a %b %d %H:%M:%S %Y')
            except ValueError:
                continue
            m.setdefault(dt.date(), [0] * 24)[dt.hour] += 1
    days = []
    total = 0
    for d in sorted(m):
        counts = m[d]
        t = sum(counts)
        total += t
        days.append({'day': d.strftime('%m/%d'), 'date': d, 'hours': counts, 'total': t})
    span = (days[0]['day'], days[-1]['day']) if days else ('', '')
    average = round(total / len(days), 1) if days else 0
    return {'days': days, 'average': average, 'total': total, 'span': span}


def ora_stats(html_path: str):
    """-> {'count': n, 'codes': {ORA-xxxxx: n}, 'first': str, 'last': str}

    注意：alert log 里错误码常不补零（ORA-1653/ORA-600 是 4 位），
    匹配 4-5 位并归一化为标准 5 位（ORA-1653 -> ORA-01653）。
    """
    codes = defaultdict(int)
    first = last = None
    cur = None
    n = 0
    for ln in _lines(html_path):
        if DATE_RE.match(ln):
            cur = ln
        for m in re.findall(r'ORA-\d{4,5}', ln):
            code = 'ORA-' + m[4:].zfill(5)
            codes[code] += 1
            n += 1
            if cur:
                if first is None:
                    first = cur
                last = cur
    return {'count': n, 'codes': dict(codes), 'first': first, 'last': last}
