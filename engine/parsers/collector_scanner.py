# -*- coding: utf-8 -*-
"""dataCollector 采集目录识别。

目录形态（2026-09 实测）：
  巡检根目录/
    jasbkdb1_20260929/dataCollector_jaxrsdbadm01_20260929/   # 业务库命名包裹
    jaxjhk1_20260929.tar.gz                                  # 或压缩包
    dataCollector_jaxjhkdb1_20260929/                        # 或直接裸目录
    104.101report_20260929.html                              # MongoDB 巡检 HTML

多套库可共用一对主机（dataCollector 目录名相同），需按 db_info.tmp 实例名区分，
目录名只是业务命名（可能与 DB_NAME 不一致，如 jasbkdb 目录内是 JASBKDB）。
"""
from __future__ import annotations

import os
import re
import tarfile
import tempfile
from dataclasses import dataclass, field


@dataclass
class OracleSource:
    """一套 Oracle 库（RAC 双节点）的采集源。"""
    node_dirs: list = field(default_factory=list)   # [(host, dir_path)] 节点1在前
    db_name: str = ''
    instances: list = field(default_factory=list)

    @property
    def primary(self):
        return self.node_dirs[0][1] if self.node_dirs else ''


def _is_collector_dir(path: str) -> bool:
    return (os.path.isdir(path)
            and re.match(r'dataCollector_', os.path.basename(path)) is not None
            and os.path.isfile(os.path.join(path, 'index.html')))


def _db_names_of(collector_dir: str):
    """从 Others/db_info.tmp / instance.info 提取 DB_NAME（尽力而为，失败返回空）。"""
    for cand in ('Others/db_info.tmp', 'Others/instance.info'):
        p = os.path.join(collector_dir, cand)
        if os.path.isfile(p):
            try:
                txt = open(p, encoding='utf-8', errors='ignore').read()
                m = re.findall(r'\b([A-Z][A-Z0-9_]{2,})\b', txt)
                names = [x for x in m if x not in ('YES', 'NO', 'SYS')]
                if names:
                    return list(dict.fromkeys(names))[:1]
            except OSError:
                pass
    return []


def scan_oracle_sources(root: str):
    """扫描巡检根目录 -> [OracleSource]。

    嵌套规则：root 下每层最多再向下找 2 层 dataCollector_* 目录；
    解包后的 tar.gz 放系统临时目录（调用方负责生命周期）。
    """
    sources = []
    seen = set()

    def add(collector_dir: str):
        if collector_dir in seen:
            return
        seen.add(collector_dir)
        src = OracleSource(node_dirs=[(os.path.basename(collector_dir), collector_dir)])
        names = _db_names_of(collector_dir)
        src.db_name = names[0] if names else ''
        sources.append(src)

    def walk(base, depth):
        try:
            entries = sorted(os.listdir(base))
        except OSError:
            return
        for e in entries:
            p = os.path.join(base, e)
            if _is_collector_dir(p):
                add(p)
            elif depth > 0 and os.path.isdir(p):
                walk(p, depth - 1)

    walk(root, 2)

    # tar.gz / tgz 解包后递归扫描
    for e in sorted(os.listdir(root)) if os.path.isdir(root) else []:
        p = os.path.join(root, e)
        if re.search(r'\.(tar\.gz|tgz)$', e):
            tmp = tempfile.mkdtemp(prefix='dbrt-extract-')
            try:
                with tarfile.open(p) as tf:
                    tf.extractall(tmp)   # noqa: S202 - 内网采集包
                before = set(seen)
                walk(tmp, 3)
            except (tarfile.TarError, OSError):
                pass

    # 同 DB 合并双节点：目录内 sandata 的 DB 一致则合并（主机名不同的两个采集目录）
    merged = _merge_rac_nodes(sources)
    return merged


def _merge_rac_nodes(sources):
    """把同一套库的两个节点目录合并到一个 OracleSource。

    依据：primary 目录的 sandata AWR_Reports/sandata_*_Basic.html 里
    instance 列表含 x1/x2（RAC），且另一目录主机名不同、日期相同。
    简化策略：按 (db_name or 目录业务名前缀) 分组——
    实测目录业务命名 = <libkey><node#>，libkey 去掉结尾数字后相同即同库。
    """
    def key(src: OracleSource):
        d = os.path.basename(os.path.dirname(src.primary)) or src.primary
        k = re.sub(r'\d+$', '', os.path.basename(d) if os.path.basename(d) else d)
        return k or src.db_name

    groups = {}
    for s in sources:
        groups.setdefault(key(s), []).append(s)
    out = []
    for k, ss in groups.items():
        main = ss[0]
        if len(ss) > 1:
            main.node_dirs.extend(x.node_dirs[0] for x in ss[1:])
        out.append(main)
    return out
