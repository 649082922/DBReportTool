# -*- coding: utf-8 -*-
"""巡检判定阈值（客户报告标准，2026-09 实战口径）。全部可被配置文件覆盖。"""

# 文件系统
DF_USE_PCT = 85              # 挂载点使用率 ≥ 此值异常
DF_IGNORE = ('/dev/shm',)    # 忽略的挂载

# 表空间 / ASM
TABLESPACE_MAX_FREE_PCT = 20  # Max Free% < 此值异常（客户模板判定标准）
ASM_FREE_PCT = 20

# SCN
SCN_HEADROOM_MIN = 0          # Headroom > 0 正常

# Redo
REDO_SWITCH_PER_HOUR_MIN = 1
REDO_SWITCH_PER_HOUR_MAX = 60
REDO_INACTIVE_GROUPS_MIN = 2

# 备份
RMAN_FRESH_DAYS = 30          # 备份集最新时间距今超过则异常

# 告警
ALERT_IGNORE_CODES = ()       # 忽略的 ORA 码（可配置）

# 汇总
HEALTH_CRITICAL_WEIGHT = 8
HEALTH_WARNING_WEIGHT = 3

# MongoDB
MONGO_JOURNAL_REQUIRED = True
MONGO_BIND_ALL_WARN = True    # 绑定 0.0.0.0 提示

SEVERITY_LEVEL = {'严重': 'critical', '中': 'warning', '低': 'warning', '高': 'critical'}
