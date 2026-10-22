# -*- coding: utf-8 -*-
import io
import sys

sys.stdout = io.TextIOWrapper(sys.stdout.buffer, encoding='utf-8', errors='replace')
P = r'F:\ai\开源软件\DBReportTool\engine-go\build-all.bat'
s = open(P, encoding='utf-8').read()

o1 = "    powershell -NoProfile -Command \"Compress-Archive -Path '%ENGINE_DIR%dist\\DBReportTool' -DestinationPath '%ENGINE_DIR%dist\\DBReportTool_%VER%.zip' -Force\""
n1 = "    %SystemRoot%\\System32\\tar.exe -a -cf \"%ENGINE_DIR%dist\\DBReportTool_%VER%.zip\" -C \"%ENGINE_DIR%dist\" DBReportTool"
assert o1 in s, 'o1'
s = s.replace(o1, n1, 1)

o2 = "    powershell -NoProfile -Command \"Compress-Archive -Path '%ENGINE_DIR%dist\\DBReportTool-防反编译\\DBReportTool' -DestinationPath '%ENGINE_DIR%dist\\DBReportTool_%VER%_防反编译.zip' -Force\""
n2 = "    %SystemRoot%\\System32\\tar.exe -a -cf \"%ENGINE_DIR%dist\\DBReportTool_%VER%_防反编译.zip\" -C \"%ENGINE_DIR%dist\\DBReportTool-防反编译\" DBReportTool"
assert o2 in s, 'o2'
s = s.replace(o2, n2, 1)

# CRLF 归一：全转 \n 再写 \r\n
clean = s.replace('\r\n', '\n').replace('\r', '')
open(P, 'w', encoding='utf-8', newline='\r\n').write(clean)
print('tar zip + CRLF ok, lines:', clean.count('\n') + 1)
