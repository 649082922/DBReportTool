# -*- coding: utf-8 -*-
"""Oracle 报告组装：slots 按节标题路由（调度表），顺序固定为 清旧图 -> 渲染。

未命中路由的节（如 ILOM 一体机人工截图）保留原图不动。
"""
from __future__ import annotations

from .report_builder import ReportBuilder, fill_table, insert_image, ROW_LIMITS
from .charts import trend_chart
from parsers.sandata_parser import SandataReport


def _texts(rep: SandataReport, anchor, idx=0):
    secs = rep.sections.get(anchor) or []
    return secs[idx] if idx < len(secs) else []


# ---------- 各节渲染器（cell, ctx） ----------

def _os_sections(ctx, key):
    return {**{('n1', k): v for k, v in (ctx.get('os1') or {}).items()},
            **{('n2', k): v for k, v in (ctx.get('os2') or {}).items()}}


def _os_render(title_kw):
    def render(cell, ctx):
        secs1 = ctx.get('os1') or {}
        secs2 = ctx.get('os2') or {}
        for title, tables in secs1.items():
            if title_kw in title:
                for rows in tables:
                    fill_table(cell, rows)
        if secs2:
            for title, tables in secs2.items():
                if title_kw in title:
                    for rows in tables:
                        fill_table(cell, rows)
    return render


def _sandata(anchor, idx=0, row_limit=None, tail_mode=False, red=False):
    def render(cell, ctx):
        fill_table(cell, _texts(ctx['sandata'], anchor, idx),
                   row_limit=row_limit, tail_mode=tail_mode)
    return render


def _render_alert(cell, ctx):
    alert = ctx.get('alert') or {}
    rows = [[('Time', False), ('Error Code', False), ('Error Message', False), ('Trace File', False)]]
    for g in alert.get('groups', [])[:8]:
        for i, (c, m) in enumerate(zip(g['codes'], g['messages'])):
            rows.append([(g['time'] if i == 0 else '', False), (c, True), (m, False), ('', False)])
    fill_table(cell, rows)


def _render_switches(cell, ctx):
    sw = ctx['sandata'].redo_switches
    fill_table(cell, sw.get('rows', []))


def _render_scn(cell, ctx):
    scn = ctx['sandata'].scn
    fill_table(cell, [[('Time', False), ('SCN Value', False), ('Headroom', False)],
                      [(scn.get('time', ''), False), (scn.get('value', ''), False),
                       (scn.get('headroom', ''), str(scn.get('headroom', '0')).startswith('-'))]])


def _render_awr(cell, ctx):
    awr = ctx.get('awr') or {}
    rows = [[('Item', False), ('Value', False)]] + [[(k, False), (v, False)] for k, v in awr.get('info', [])[:10]]
    if awr.get('top_events'):
        rows += [[('', False), ('', False)],
                 [('Top Foreground Events', False), ('', False)]]
        rows += [[(c, False) for c in r] for r in awr['top_events'][:8]]
    fill_table(cell, rows)


def _render_sql(cell, ctx):
    awr = ctx.get('awr') or {}
    if awr.get('top_sql'):
        fill_table(cell, [[(c, False) for c in r] for r in awr['top_sql']][:12])
    else:
        fill_table(cell, [[('SQL', False), ('本次采集未包含SQL报告数据', False)]])


def _render_top_waits(cell, ctx):
    png = ctx.get('top_waits_png')
    if png:
        insert_image(cell, png)
    else:
        fill_table(cell, [[('Top Waits', False), ('', False)]])


def _render_trend(metric):
    def render(cell, ctx):
        insert_image(cell, trend_chart(ctx['trends'].get(metric, {}), metric))
    return render


# ---------- 调度表（顺序敏感：具体关键词在前） ----------

ROUTES = [
    (lambda s: '系统配置信息' in s, _os_render('Operation System Configuration')),
    (lambda s: '文件系统使用情况' in s, _os_render('File System Usage')),
    (lambda s: '主机名解析' in s, _os_render('Naming Resolution')),
    (lambda s: '用户信息' in s, _os_render('OS Users')),
    (lambda s: '组信息' in s, _os_render('OS Groups')),
    (lambda s: '数据库版本' in s, _sandata('version')),
    (lambda s: '初始化参数' in s, _sandata('initialization_parameters', row_limit=ROW_LIMITS['param'])),
    (lambda s: '字符集' in s, _sandata('nls_parameters')),
    (lambda s: '实例情况' in s or '数据库和实例' in s, _sandata('database_instance_overview')),
    (lambda s: '控制文件备份' in s, _sandata('rman_backup_control_files', row_limit=ROW_LIMITS['rman'], tail_mode=True)),
    (lambda s: '控制文件' in s, _sandata('control_files')),
    (lambda s: '日志文件切换频率' in s or '切换频率' in s, _render_switches),
    (lambda s: '日志文件' in s, _sandata('redo_logs', 0)),
    (lambda s: 'SCN' in s, _render_scn),
    (lambda s: '告警日志' in s, _render_alert),
    (lambda s: '系统表空间对象' in s, _sandata('objects_in_the_system_tablespace', row_limit=ROW_LIMITS['objects_in_system'])),
    (lambda s: '表空间' in s, _sandata('tablespaces')),
    (lambda s: '数据文件' in s, _sandata('data_files', row_limit=ROW_LIMITS['data_files'])),
    (lambda s: '保留参数' in s, _sandata('undo_retention_parameters')),
    (lambda s: '争用' in s, _sandata('undo_segment_contention', 0)),
    (lambda s: '回滚段统计' in s, _sandata('undo_segment_contention', 1)),
    (lambda s: '回滚段空间' in s, _sandata('undo_segments', row_limit=ROW_LIMITS['undo_segments'])),
    (lambda s: '无效对象' in s, _sandata('invalid_objects', row_limit=ROW_LIMITS['invalid_objects'])),
    (lambda s: '占用空间' in s, _sandata('top_10_segments_by_size', row_limit=ROW_LIMITS['top_10'])),
    (lambda s: '参数文件备份' in s, _sandata('rman_backup_spfile', row_limit=ROW_LIMITS['rman'], tail_mode=True)),
    (lambda s: '备份片' in s, _sandata('rman_backup_pieces', row_limit=ROW_LIMITS['rman'], tail_mode=True)),
    (lambda s: '备份集' in s, _sandata('rman_backup_sets', row_limit=ROW_LIMITS['rman'], tail_mode=True)),
    (lambda s: '备份配置' in s, _sandata('rman_configuration')),
    (lambda s: 'TOP AWR' in s or 'AWR报告' in s, _render_awr),
    (lambda s: s.rstrip('报告').endswith('SQL') or s == 'SQL', _render_sql),
    (lambda s: 'TOP等待' in s or '等待事件' in s, _render_top_waits),
    (lambda s: 'DB Time' in s, _render_trend('dbtime')),
    (lambda s: '逻辑读' in s, _render_trend('logical')),
    (lambda s: '物理读' in s, _render_trend('physical')),
]

JUDGE_TEXT = {
    '3.2.8 SCN Headroom': '大于零为正常',
    '3.2.9 告警日志': '报错为正常',
    '3.5.1 无效对象': 'INAVLID',
    '3.6 数据库备份': '备份存在为正常',
}


def build_oracle_report(ctx, out_path):
    b = ReportBuilder(ctx['base_docx'])
    slots = b.collect_slots()
    routed = 0
    for cell, section in slots:
        s = (section or '')
        for match, render in ROUTES:
            if not match(s):
                continue
            b.clear_slot(cell)   # 恒定顺序：先清旧图，再渲染新内容
            render(cell, ctx)
            routed += 1
            break

    for name, r in (ctx.get('rules') or {}).items():
        judge = JUDGE_TEXT.get(name)
        if judge:
            b.set_status_fields(judge, r.get('status'), r.get('advice') or '无')

    summary = ctx.get('summary') or {}
    b.clear_summary_data_rows()
    b.append_summary_rows(summary.get('summary_rows', []))

    rd = ctx.get('report_date_str')
    if rd:
        for old in ctx.get('old_dates', []):
            b.replace_across_runs(old, rd)

    b.save(out_path)
    return {'routed_slots': routed, 'total_slots': len(slots)}
