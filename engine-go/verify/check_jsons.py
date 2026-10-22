# -*- coding: utf-8 -*-
import io
import json
import sys

sys.stdout = io.TextIOWrapper(sys.stdout.buffer, encoding='utf-8', errors='replace')
for f in [r'F:\ai\开源软件\DBReportTool\engine-go\projects.json',
          r'F:\ai\开源软件\DBReportTool\engine-go\dist\DBReportTool\projects.json']:
    try:
        d = json.load(open(f, encoding='utf-8'))
        for p in d['_projectList']:
            print(f, '->', ascii(p.get('client')), '| auditor:', ascii(p.get('auditor', '无')),
                  '| isCurrent:', d.get('_lastProjectId') == p.get('id'))
    except Exception as e:
        print(f, 'ERR', e)
