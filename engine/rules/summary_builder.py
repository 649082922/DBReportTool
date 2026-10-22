# -*- coding: utf-8 -*-
"""摘要表行 + 健康分构建。"""
from __future__ import annotations

from .constants import HEALTH_CRITICAL_WEIGHT, HEALTH_WARNING_WEIGHT


def build(results: dict, section_no: dict = None):
    """results = {规则名: {status, level, desc, advice}} -> (summary_rows, health)

    summary_rows: [ (序号, 问题描述和建议, 相关章节, 问题级别) ] 仅异常项
    section_no:   规则名 -> 章节号（如 '3.2.8'），用于摘要表
    """
    section_no = section_no or {}
    rows = []
    critical = warning = 0
    issues = []
    for i, (name, r) in enumerate(results.items()):
        if r.get('status') != '异常':
            continue
        sec = section_no.get(name, name.split()[-1] if name else '')
        level = r.get('level', '中')
        rows.append((str(len(rows) + 1), r.get('desc', ''), sec, level))
        sev = 'critical' if level in ('高',) else 'warning'
        issues.append({'section': sec, 'severity': sev, 'level': level,
                       'desc': r.get('desc', ''), 'advice': r.get('advice', '')})
        if sev == 'critical':
            critical += 1
        else:
            warning += 1
    health = max(0, min(100, 100 - HEALTH_CRITICAL_WEIGHT * critical
                        - HEALTH_WARNING_WEIGHT * warning))
    return {
        'summary_rows': rows,
        'issues': issues,
        'health_score': health,
        'critical_count': critical,
        'warning_count': warning,
    }
