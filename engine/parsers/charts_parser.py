# -*- coding: utf-8 -*-
"""Charts/*.txt 趋势数据解析：dbtime_N.txt / logical_N.txt / physical_N.txt。"""
from __future__ import annotations

import os
import re


def parse_trend(charts_dir: str, metric: str) -> dict:
    """metric ∈ {dbtime, logical, physical} -> {inst_id: [(time, value)]}

    文件形如 dbtime_1.txt：两列 END_TIME / DBTIME，小时粒度，双实例各一份。
    """
    series = {}
    for f in sorted(os.listdir(charts_dir)):
        m = re.match(rf'{metric}_(\d+)\.txt$', f)
        if not m:
            continue
        inst = m.group(1)
        pts = []
        for ln in open(os.path.join(charts_dir, f), encoding='utf-8', errors='ignore'):
            mm = re.match(r'(\d{4}-\d{2}-\d{2} \d{2}:\d{2})\s+(\S+)', ln.strip())
            if mm:
                try:
                    pts.append((mm.group(1), float(mm.group(2))))
                except ValueError:
                    pass
        if pts:
            series[inst] = pts
    return series


def parse_awr_profile(charts_dir: str):
    """awr_profile.txt（| 分隔快照行）-> [snap dict]。"""
    p = os.path.join(charts_dir, 'awr_profile.txt')
    if not os.path.isfile(p):
        return []
    snaps = []
    for ln in open(p, encoding='utf-8', errors='ignore'):
        parts = ln.strip().split('|')
        if len(parts) > 12 and parts[0].isdigit():
            snaps.append({
                'snap_id': parts[0], 'dbid': parts[1], 'db_name': parts[2],
                'inst': parts[3], 'inst_name': parts[4], 'version': parts[5],
                'start': parts[8], 'end': parts[9],
            })
    return snaps
