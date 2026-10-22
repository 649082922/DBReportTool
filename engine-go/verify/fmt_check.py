# -*- coding: utf-8 -*-
"""验证用户三诉求：标题跟随项目 / 字号一致（审阅者空格继承）/ 主题=项目名称 / 1-2 表克隆样式。"""
import io
import re
import sys
import zipfile

sys.stdout = io.TextIOWrapper(sys.stdout.buffer, encoding='utf-8', errors='replace')
QA = r'D:\oceanbase\tmp\jinan_report\qa'

with zipfile.ZipFile(QA + r'\fmt2.docx') as z:
    xml = z.read('word/document.xml').decode('utf-8', errors='replace')

t = re.sub(r'<[^>]+>', '', xml)
print('1. 标题跟随项目（中冶置业）:', '中冶置业数据库巡检报告' in t)
print('   旧标题残留:', '济南人社局数据库健康巡检报告jasbkdb' in t)

# 2. 审阅者格字号（auditor=丁鹏飞，值格原本空 → 插入 run 应继承 sz=18）
i = xml.find('丁鹏飞')
seg = xml[max(0, i - 600):i + 100]
szs = set(re.findall(r'<w:sz w:val="(\d+)"', seg))
print('2. 审阅者值格字号:', szs, '(应含18)')

# 3. 主题=项目名称
print('3. 主题=项目名称:', t.count('中冶置业 数据库巡检报告') >= 2)

# 4. 摘要表（1-2）样式：克隆行应带微软雅黑/sz=20/浅蓝底
j = xml.find('问题描述和建议')
tbls = xml.rfind('<w:tbl>', 0, j)
k = xml.find('</w:tbl>', j)
tbl = xml[tbls:k]
rows = re.findall(r'<w:tr(?:>| [^>]*>).*?</w:tr>', tbl, re.S)
print('4. 摘要表行数:', len(rows))
for ri, r in enumerate(rows):
    szs = set(re.findall(r'<w:sz w:val="(\d+)"', r))
    fills = set(re.findall(r'w:fill="([0-9A-Fa-f]{6})"', r))
    fonts = set(re.findall(r'w:eastAsia="([^"]+)"', r))
    txt = ''.join(re.findall(r'<w:t[^>]*>([^<]*)</w:t>', r))[:24]
    print(f'   r{ri} [{txt}] sz={szs} fill={fills} font={fonts}')
