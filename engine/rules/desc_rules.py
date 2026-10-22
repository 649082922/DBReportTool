# -*- coding: utf-8 -*-
"""声明式判定规则引擎。

借鉴 unified_cli 的三类规则结构（FLAT_TABLE / PRESENCE / NODE），
判定信号双通道：sandata 采集端红字（cells 里 (text, True)）+ 报告端数值比较。
产出：每节 {status, desc, advice, level} + issues[]。
"""
from __future__ import annotations

import re
from datetime import datetime, timedelta

from .constants import (DF_USE_PCT, TABLESPACE_MAX_FREE_PCT, SCN_HEADROOM_MIN,
                        REDO_SWITCH_PER_HOUR_MIN, REDO_SWITCH_PER_HOUR_MAX,
                        RMAN_FRESH_DAYS)
from parsers.os_report_parser import check_df

OK = '正常'
BAD = '异常'


def _num(s):
    try:
        return float(str(s).replace(',', ''))
    except (ValueError, TypeError):
        return None


# ---------- 表空间 ----------

def rule_tablespaces(rep):
    rows = rep.rows('tablespaces')
    flagged = []
    for r in rows[1:]:
        if len(r) < 9:
            continue
        name, cells = r[0][0], r
        mf_pct = _num(cells[-1][0])
        red = cells[-1][1] or (cells[-2][1] if len(cells) > 9 else False)
        if (mf_pct is not None and mf_pct < TABLESPACE_MAX_FREE_PCT) or red:
            flagged.append(f"{name}({cells[-1][0]}%)")
    if flagged:
        names = '、'.join(flagged[:8]) + ('等' if len(flagged) > 8 else '')
        return dict(status=BAD, level='中',
                    desc=f'表空间 {names} Max Free% 低于{TABLESPACE_MAX_FREE_PCT}%，建议扩容',
                    advice=f'建议扩展 {names} 表空间')
    return dict(status=OK, desc='表空间可扩展使用率正常', advice='')


# ---------- SCN ----------

def rule_scn(rep):
    hr = _num(rep.scn.get('headroom')) if rep.scn else None
    if hr is None:
        return dict(status='无', desc='未采集到SCN数据', advice='')
    if hr <= SCN_HEADROOM_MIN:
        return dict(status=BAD, level='中',
                    desc=f"SCN Headroom={rep.scn['headroom']}（{rep.scn['time']}），SCN增长率超过推荐速率",
                    advice='关注SCN增长率，检查DBLink传播及大事务SCN消耗')
    return dict(status=OK, desc=f"SCN Headroom={rep.scn['headroom']}，正常", advice='')


# ---------- 无效对象（presence） ----------

def rule_invalid_objects(rep):
    rows = rep.rows('invalid_objects')
    owners = {}
    n = 0
    for r in rows[1:]:
        if not r or not r[0][0] or r[0][0].lower().startswith(('owner', 'total', 'grand')):
            continue
        name = re.sub(r'</?\w+>', '', r[0][0]).strip()
        if not name or not re.search(r'[A-Za-z0-9一-鿿]', name):
            continue  # 过滤纯符号分隔行（****、----）
        n += 1
        owners[name] = owners.get(name, 0) + 1
    if n == 0:
        return dict(status=OK, desc='数据库中不存在无效对象', advice='')
    top = '、'.join(f'{k}({v})' for k, v in sorted(owners.items(), key=lambda x: -x[1])[:3])
    level = '中' if n < 500 else '低'
    return dict(status=BAD, level=level,
                desc=f'存在{n}个无效对象，集中在{top}等',
                advice='建议重新编译失效的视图及存储过程')


# ---------- RMAN 备份新鲜度 ----------

def rule_rman(rep, report_date=None):
    rows = rep.rows('rman_backup_sets')
    latest = ''
    for r in rows[1:]:
        for c in r:
            m = re.match(r'(\d{4}-\d{2}-\d{2}) \d{2}:\d{2}:\d{2}', c[0] or '')
            if m and c[0] > latest:
                latest = c[0]
    if not latest:
        return dict(status=BAD, level='高', desc='控制文件中无备份集记录',
                    advice='需人工核实备份体系')
    d = datetime.strptime(latest[:10], '%Y-%m-%d')
    ref = report_date or datetime.now()
    age = (ref - d).days
    if age > RMAN_FRESH_DAYS:
        return dict(status=BAD, level='高',
                    desc=f'最近一次备份集 {latest}（距今{age}天），超过{RMAN_FRESH_DAYS}天无新备份',
                    advice='核实备份链是否正常（是否存在其他备份通道）')
    return dict(status=OK, desc=f'备份正常，最近备份集 {latest}', advice='')


# ---------- 文件系统 ----------

def rule_df(node_os_map, threshold=DF_USE_PCT):
    """node_os_map = {node_label: os_sections}"""
    bad = []
    for node, secs in node_os_map.items():
        for b in check_df(secs, threshold):
            bad.append(f"{node} {b['mount']}({b['use_pct']}%)")
    if bad:
        return dict(status=BAD, level='中',
                    desc='文件系统使用率超阈值：' + '、'.join(bad[:6]),
                    advice='尽快清理空间或扩容')
    return dict(status=OK, desc='文件系统使用率正常', advice='')


# ---------- Redo 切换 ----------

def rule_redo_switch(rep):
    sw = rep.redo_switches
    if not sw or 'total' not in sw:
        return dict(status='无', desc='未采集到切换数据', advice='')
    total = _num(sw.get('total')) or 0
    days = len(sw.get('rows', [])) or 30
    per_hour = (total / days) / 24
    if per_hour < REDO_SWITCH_PER_HOUR_MIN:
        return dict(status=OK, desc=f"日志切换日均{sw.get('average')}次（负载轻），正常", advice='')
    if per_hour > REDO_SWITCH_PER_HOUR_MAX:
        return dict(status=BAD, level='中',
                    desc=f"日志切换日均{sw.get('average')}次（约{per_hour:.0f}次/小时），偏高",
                    advice='建议增大redo log尺寸')
    return dict(status=OK, desc=f"日志切换日均{sw.get('average')}次，正常", advice='')


# ---------- 告警日志 ----------

# 伴随码：不是独立错误，归并到主码后不计入统计
ALERT_COMPANION_CODES = {'ORA-06512'}


def rule_alert(alert_info, alert_log_stats=None):
    """alert_info 来自 index_parser；alert_log_stats 来自 alert_log_parser（可选更全口径）。"""
    stats = alert_log_stats or {}
    codes = dict(stats.get('codes') or alert_info.get('codes') or {})
    for c in ALERT_COMPANION_CODES:
        codes.pop(c, None)
    if not codes:
        return dict(status=OK, desc='本期无ORA错误', advice='')
    top = '、'.join(f'{k}({v}次)' for k, v in sorted(codes.items(), key=lambda x: -x[1])[:4])
    last = stats.get('last') or alert_info.get('latest') or ''
    level = '高' if any(c in ('ORA-16038', 'ORA-01653', 'ORA-01652', 'ORA-00245') for c in codes) else '中'
    return dict(status=BAD, level=level,
                desc=f'存在ORA错误{top}' + (f'，最近 {last}' if last else ''),
                advice='排查错误产生原因并处理')


ALL_ORACLE_RULES = {
    '3.1.2 文件系统': lambda ctx: rule_df(ctx['node_os_map']),
    '3.2.7 日志切换': lambda ctx: rule_redo_switch(ctx['sandata']),
    '3.2.8 SCN Headroom': lambda ctx: rule_scn(ctx['sandata']),
    '3.2.9 告警日志': lambda ctx: rule_alert(ctx['alert'], ctx.get('alert_log')),
    '3.3.1 表空间': lambda ctx: rule_tablespaces(ctx['sandata']),
    '3.5.1 无效对象': lambda ctx: rule_invalid_objects(ctx['sandata']),
    '3.6 数据库备份': lambda ctx: rule_rman(ctx['sandata'], ctx.get('report_date')),
}
