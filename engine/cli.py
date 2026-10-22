# -*- coding: utf-8 -*-
"""巡检报告生成 CLI。

用法：
  py cli.py oracle-datacollector --input <采集根目录或dataCollector目录> \
      --template <上期docx底版> --output <输出.docx> \
      [--client 客户] [--vendor 服务商] [--inspector 巡检人] \
      [--report-date 2026-09-29] [--node2-dir <节点2采集目录>]

  stdout: JSON {success, output_path, summary{...}}
  stderr: NDJSON 进度 {"stage": "...", "pct": 0-100}
"""
from __future__ import annotations

import argparse
import json
import os
import sys
from datetime import datetime

sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))

from parsers.sandata_parser import parse_sandata
from parsers.os_report_parser import parse_os_report
from parsers.index_parser import parse_alert_errors, parse_awr_pick
from parsers.alert_log_parser import switch_matrix, ora_stats
from parsers.charts_parser import parse_trend
from parsers.awr_parser import parse_awr_head
from rules.desc_rules import ALL_ORACLE_RULES
from rules.summary_builder import build as build_summary
from render.build_oracle import build_oracle_report


def _emit(stage, pct):
    print(json.dumps({'stage': stage, 'pct': pct}, ensure_ascii=False), file=sys.stderr, flush=True)


def cmd_oracle(args):
    _emit('scan', 5)
    root = args.input
    # 定位节点1/节点2 采集目录
    node_dirs = []
    if os.path.isfile(os.path.join(root, 'index.html')):
        node_dirs = [root]
    else:
        for base, dirs, files in os.walk(root):
            for d in dirs:
                if d.startswith('dataCollector_'):
                    p = os.path.join(base, d)
                    if os.path.isfile(os.path.join(p, 'index.html')):
                        node_dirs.append(p)
            if len(node_dirs) > 4:
                break
    if not node_dirs:
        return {'success': False, 'error': '未找到 dataCollector 采集目录'}
    if args.node2_dir:
        node_dirs.append(args.node2_dir)
    d1 = node_dirs[0]
    d2 = node_dirs[1] if len(node_dirs) > 1 else None

    _emit('sandata', 15)
    sandata_path = os.path.join(d1, 'AWR_Reports', 'sandata_report_v11_%s_Basic.html'
                               % datetime.now().strftime('%Y%m%d'))
    if not os.path.isfile(sandata_path):
        cands = [f for f in os.listdir(os.path.join(d1, 'AWR_Reports'))
                 if f.startswith('sandata_report') and f.endswith('Basic.html')]
        if not cands:
            return {'success': False, 'error': '未找到 sandata 报告'}
        sandata_path = os.path.join(d1, 'AWR_Reports', sorted(cands)[-1])
    rep = parse_sandata(sandata_path)

    _emit('os', 25)
    def _os_report(d):
        p = os.path.join(d, 'OS_Info')
        for f in os.listdir(p):
            if f.startswith('os_report') and f.endswith('.html'):
                return parse_os_report(os.path.join(p, f))
        return {}
    os1 = _os_report(d1)
    os2 = _os_report(d2) if d2 else None

    _emit('alert', 35)
    alert = parse_alert_errors(os.path.join(d1, 'index.html'))
    log_html = None
    logs_dir = os.path.join(d1, 'Logs')
    if os.path.isdir(logs_dir):
        for f in sorted(os.listdir(logs_dir)):
            if f.startswith('alert_') and f.endswith('.log.html'):
                log_html = os.path.join(logs_dir, f)
                break
    alert_log = ora_stats(log_html) if log_html else {}
    _ = switch_matrix(log_html) if log_html else {}

    _emit('trends', 45)
    charts_dir = os.path.join(d1, 'Charts')
    trends = {}
    if os.path.isdir(charts_dir):
        for m in ('dbtime', 'logical', 'physical'):
            trends[m] = parse_trend(charts_dir, m)

    _emit('awr', 55)
    awr = {}
    try:
        picks = parse_awr_pick(os.path.join(d1, 'index.html'),
                               os.path.join(d1, 'AWR_Reports'))
        if picks and picks[0].get('file'):
            awr = parse_awr_head(picks[0]['file'])
    except Exception:
        pass

    _emit('rules', 65)
    report_date = (datetime.strptime(args.report_date, '%Y-%m-%d')
                   if args.report_date else datetime.now())
    ctx_rules = {'sandata': rep, 'node_os_map': {'节点一': os1}, 'alert': alert,
                 'alert_log': alert_log, 'report_date': report_date}
    if os2:
        ctx_rules['node_os_map']['节点二'] = os2
    results = {name: fn(ctx_rules) for name, fn in ALL_ORACLE_RULES.items()}
    summary = build_summary(results)

    _emit('render', 75)
    ctx = {'base_docx': args.template, 'sandata': rep, 'os1': os1, 'os2': os2,
           'alert': alert, 'trends': trends, 'awr': awr, 'rules': results,
           'summary': summary, 'report_date_str': args.report_date or
           datetime.now().strftime('%Y/%m/%d'),
           'old_dates': ['2026/1/19', '2026年1月19日', '2026-01-19']}
    info = build_oracle_report(ctx, args.output)

    _emit('done', 100)
    return {'success': True, 'output_path': args.output,
            'summary': {'health_score': summary['health_score'],
                        'critical_count': summary['critical_count'],
                        'warning_count': summary['warning_count'],
                        'db_info': {'dbname': rep.db_name,
                                    'version': rep.db_version,
                                    'instances': rep.instances},
                        'issues': summary['issues']},
            'slots': info}


def main():
    ap = argparse.ArgumentParser(prog='dbrt')
    sub = ap.add_subparsers(dest='cmd', required=True)
    o = sub.add_parser('oracle-datacollector')
    o.add_argument('--input', required=True)
    o.add_argument('--template', required=True)
    o.add_argument('--output', required=True)
    o.add_argument('--node2-dir')
    o.add_argument('--client', default='')
    o.add_argument('--vendor', default='')
    o.add_argument('--inspector', default='')
    o.add_argument('--report-date', default='')
    args = ap.parse_args()

    try:
        if args.cmd == 'oracle-datacollector':
            result = cmd_oracle(args)
        else:
            result = {'success': False, 'error': 'unknown cmd'}
    except Exception as e:
        result = {'success': False, 'error': f'{type(e).__name__}: {e}'}
    print(json.dumps(result, ensure_ascii=False, indent=None))
    sys.exit(0 if result.get('success') else 2)


if __name__ == '__main__':
    main()
