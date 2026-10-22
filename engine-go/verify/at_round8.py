# -*- coding: utf-8 -*-
"""R8 极端数据：无告警/巨量无效对象/长期无备份/极端表空间。"""
import io
import re
import sys
import zipfile

sys.stdout = io.TextIOWrapper(sys.stdout.buffer, encoding='utf-8', errors='replace')
D = r'D:\oceanbase\tmp\jinan_report\alltpl'
LIBS = ['jaxjhkdb', 'jasbkdb', 'jaxggdb', 'jaxhcdb', 'jaxrsdb', 'jaxrsggk']

texts = {}
for lib in LIBS:
    with zipfile.ZipFile(D + '\\' + lib + '.docx') as z:
        texts[lib] = re.sub(r'<[^>]+>', '', z.read('word/document.xml').decode('utf-8', errors='replace'))

print('== 8a 无告警/少告警 ==')
for lib in LIBS:
    has_placeholder = '本期无 ORA 错误记录' in texts[lib]
    m = re.search(r'存在ORA错误(\d+)种共(\d+)次', texts[lib])
    print(f'  {lib}: {"占位行" if has_placeholder else (m.group(0) if m else "无告警判定")}')

print()
print('== 8b 无效对象规模 ==')
for lib in LIBS:
    m = re.search(r'存在(\d+)个无效对象', texts[lib])
    if m:
        lvl = re.search(r'\n(\d+)\s+存在\d+个无效对象[^\d]*(\d+)', texts[lib])
        print(f'  {lib}: {m.group(1)} 个')

print()
print('== 8c 备份时效 ==')
for lib in LIBS:
    m = re.search(r'距今(\d+)天', texts[lib])
    fresh = re.search(r'最近备份集 (\d{4}-\d{2}-\d{2})', texts[lib])
    if m:
        print(f'  {lib}: 无备份 {m.group(1)} 天（异常）')
    elif fresh:
        print(f'  {lib}: 最近备份 {fresh.group(1)}（正常）')

print()
print('== 8d 极端表空间（0% 或 <5%）==')
for lib in LIBS:
    lows = re.findall(r'([A-Z_0-9]+)\.PERMANENT\((\d+)%\)', texts[lib])
    crit = [x for x in lows if int(x[1]) < 5]
    if crit:
        print(f'  {lib}: 危急(<5%) {[x[0] + ":" + x[1] + "%" for x in crit[:3]]}')

print()
print('== 8e 性能判定分布 ==')
for lib in LIBS:
    busy = re.search(r'最高非空闲等待 (\S+) 占 DB time ([\d.]+)%（等待类别：(\S+)）', texts[lib])
    idle = '等待以空闲事件为主' in texts[lib]
    nodata = '未采集到 AWR' in texts[lib]
    tag = ('异常:' + busy.group(1) + ' ' + busy.group(2) + '% ' + busy.group(3)) if busy else ('正常-空闲主导' if idle else ('无数据' if nodata else '?'))
    print(f'  {lib}: {tag}')
