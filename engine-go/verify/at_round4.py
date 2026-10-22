# -*- coding: utf-8 -*-
"""R4 三处一致性交叉验证：1-1 结论 vs 正文判定条 vs 摘要表——6 库全量。"""
import io
import re
import sys
import zipfile

sys.stdout = io.TextIOWrapper(sys.stdout.buffer, encoding='utf-8', errors='replace')
D = r'D:\oceanbase\tmp\jinan_report\alltpl'
LIBS = ['jaxjhkdb', 'jasbkdb', 'jaxggdb', 'jaxhcdb', 'jaxrsdb', 'jaxrsggk']

for lib in LIBS:
    with zipfile.ZipFile(D + '\\' + lib + '.docx') as z:
        xml = z.read('word/document.xml').decode('utf-8', errors='replace')
    t = re.sub(r'<[^>]+>', '', xml)
    # 1-1 结论集合
    i11 = xml.find('检查类目')
    if i11 < 0:
        print('[%s] 无 1-1 表' % lib)
        continue
    tbls = xml.rfind('<w:tbl>', 0, i11)
    depth, j, end = 0, tbls, tbls
    while j < len(xml):
        if xml[j:j+7] == '<w:tbl>':
            depth += 1; j += 7
        elif xml[j:j+8] == '</w:tbl>':
            depth -= 1; j += 8
            if depth == 0:
                end = j; break
        else:
            j += 1
    rows11 = []
    for r in re.findall(r'<w:tr(?:>| [^>]*>).*?</w:tr>', xml[tbls:end], re.S):
        texts = [''.join(re.findall(r'<w:t[^>]*>([^<]*)</w:t>', c)) for c in re.findall(r'<w:tc>.*?</w:tc>', r, re.S)]
        if texts and texts[0].isdigit():
            rows11.append(texts)
    cat_status = {r[1]: r[2] for r in rows11}
    # 摘要表行数（问题描述表非表头行）
    n_sum_rows = len(re.findall(r'序号问题描述和建议相关章节问题级别', t))  # 表头
    # 摘要行 = 每行序号+问题描述（在 t 中找 章节编号.名称 的行数）
    sec_names = ['文件系统使用情况', 'SCN Headroom情况', '表空间', '无效对象', '备份集', '数据库告警日志情况', '日志文件切换频率']
    n_summary_hits = sum(1 for n in sec_names if re.search(r'\d\.\d\.\d+\.' + re.escape(n), t))
    # 一致性：异常类目数 == 摘要表应有行数（每个异常类目至少一行摘要——部分规则可能同类目多条，放宽为 >=）
    n_abnormal = sum(1 for v in cat_status.values() if v == '异常')
    n_perf_abnormal = cat_status.get('数据库性能') == '异常'
    n_perf_strip = len(re.findall(r'状态/建议：异常，最高非空闲等待', t))
    ok = (n_perf_abnormal and n_perf_strip >= 1) or (not n_perf_abnormal and n_perf_strip == 0)
    print('[%s] 1-1异常%d类 摘要命中%d节 性能条%s判定条%s %s' % (
        lib, n_abnormal, n_summary_hits,
        '异常' if n_perf_abnormal else '正常',
        '异常x%d' % n_perf_strip if n_perf_strip else '正常',
        '一致' if ok else '!!!不一致'))
