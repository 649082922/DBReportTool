# -*- coding: utf-8 -*-
"""趋势图渲染：Charts/*.txt 时序 -> matplotlib PNG（内存 bytes）。

样式基准（沿用手工版 awrStats.html 观感）：双色实例线、日刻度、150dpi。
"""
from __future__ import annotations

import io

import matplotlib
matplotlib.use('Agg')
import matplotlib.pyplot as plt
import matplotlib.dates as mdates
from matplotlib.ticker import FuncFormatter
from datetime import datetime

# Windows 中文字体回退链
for f in ('Microsoft YaHei', 'SimHei'):
    try:
        matplotlib.font_manager.findfont(f, fallback_to_default=False)
        plt.rcParams['font.family'] = f
        break
    except Exception:
        continue
plt.rcParams['axes.unicode_minus'] = False

COLORS = ['#4dc9f6', '#f67019', '#f53794', '#537bc4']
INST_COLORS = {'1': '#00a950', '2': '#4dc9f6'}   # 手工版绿/蓝双实例

TITLES = {'dbtime': 'DB Time Trendline (Unit: DB Time/s)',
          'logical': 'logical Read Trendline (Unit: KB/s)',
          'physical': 'Physical Read Trendline (Unit: KB/s)'}


def trend_chart(series: dict, metric: str) -> bytes:
    """series = {'1': [(time_str, value)...], '2': [...]} -> PNG bytes"""
    fig, ax = plt.subplots(figsize=(10, 4), dpi=150)
    for inst, pts in sorted(series.items()):
        if not pts:
            continue
        xs = [datetime.strptime(t, '%Y-%m-%d %H:%M') for t, _ in pts]
        ys = [v for _, v in pts]
        ax.plot(xs, ys, linewidth=1.0, color=INST_COLORS.get(inst, COLORS[0]),
                label=f'inst{inst}')
        ax.fill_between(xs, ys, color=INST_COLORS.get(inst, COLORS[0]), alpha=0.06)
    ax.set_title(TITLES.get(metric, metric), fontsize=12)
    ax.xaxis.set_major_formatter(mdates.DateFormatter('%m-%d'))
    ax.xaxis.set_major_locator(mdates.DayLocator(interval=1))
    plt.setp(ax.get_xticklabels(), rotation=45, ha='right', fontsize=7)
    ax.yaxis.set_major_formatter(FuncFormatter(lambda v, _: f'{v:,.1f}'))
    ax.legend(loc='upper left', fontsize=8)
    ax.grid(alpha=0.25)
    fig.tight_layout()
    buf = io.BytesIO()
    fig.savefig(buf, format='png')
    plt.close(fig)
    return buf.getvalue()


def top_waits_chart(rows) -> bytes:
    """每日等待堆叠柱（数据来自 Charts/awr_top_waits.txt 若可用，M2 实现）。
    rows: [(day, {event: seconds})]"""
    fig, ax = plt.subplots(figsize=(10, 4), dpi=150)
    if rows:
        days = [r[0] for r in rows]
        events = sorted({e for _, ev in rows for e in ev}, key=lambda e: -sum(ev.get(e, 0) for _, ev in rows))
        import numpy as np
        bottom = np.zeros(len(rows))
        x = range(len(rows))
        for i, ev in enumerate(events[:8]):
            vals = [r[1].get(ev, 0) for r in rows]
            ax.bar(x, vals, bottom=bottom, color=COLORS[i % len(COLORS)], label=ev[:24], width=0.7)
            bottom += np.array(vals)
        ax.set_xticks(list(x))
        ax.set_xticklabels(days, rotation=45, ha='right', fontsize=7)
        ax.set_ylabel('Wait Time (s)')
        ax.legend(loc='upper left', fontsize=7)
    ax.set_title('Top Waits Trendline (Summary by Day)', fontsize=12)
    ax.grid(alpha=0.25, axis='y')
    fig.tight_layout()
    buf = io.BytesIO()
    fig.savefig(buf, format='png')
    plt.close(fig)
    return buf.getvalue()
