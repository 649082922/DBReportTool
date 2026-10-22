@echo off

chcp 65001 >nul



echo ========================================

echo   DBReportTool - Build Script

echo ========================================

echo.



rem ============================================

rem Step 0: Select build mode (plain / garble / all)

rem   Usage: build-all.bat [plain^|garble^|all]

rem     plain  = 明文编译（秒级，调试用）

rem     garble = 防反编译编译（约 5 分钟：符号混淆 + SQL 密文）

rem     all    = 两种都出

rem   No argument = interactive prompt（双击运行时询问）

rem ============================================

set BUILD_PLAIN=1

set BUILD_GARBLE=0

set BUILD_DESC=plain



if /i "%~1"=="plain"  goto mode_plain

if /i "%~1"=="p"       goto mode_plain

if /i "%~1"=="garble"  goto mode_garble

if /i "%~1"=="g"       goto mode_garble

if /i "%~1"=="obf"     goto mode_garble

if /i "%~1"=="all"     goto mode_all

if /i "%~1"=="a"       goto mode_all



echo Select build mode:

echo   [P]lain  - fast build, for debugging

echo   [G]arble - anti-decompile, ~5 min

echo   [A]ll    - build both

choice /c PGA /n /m "Choice (default P): "

if errorlevel 3 goto mode_all

if errorlevel 2 goto mode_garble

goto mode_plain



:mode_plain

set BUILD_PLAIN=1

set BUILD_GARBLE=0

set BUILD_DESC=plain

goto mode_done



:mode_garble

set BUILD_PLAIN=0

set BUILD_GARBLE=1

set BUILD_DESC=garble

goto mode_done



:mode_all

set BUILD_PLAIN=1

set BUILD_GARBLE=1

set BUILD_DESC=all



:mode_done

echo [INFO] Build mode: %BUILD_DESC%

echo.



set ENGINE_DIR=%~dp0

set TOOLCHAIN_DIR=F:\ai\开源软件\go-toolchain\go

set GARBLE_BIN=%USERPROFILE%\go\bin\garble.exe



rem Build version: yyyyMMdd-HHmm（用于产物命名）

for /f %%i in ('powershell -NoProfile -Command "Get-Date -Format yyyyMMdd-HHmm"') do set VER=%%i

echo [INFO] Version tag: %VER%

echo.



echo Step 1: Check Go

where go >nul 2>nul

if errorlevel 1 goto error_no_go

go version

echo Step 1 done

echo.



echo Step 2: Check garble (if needed)

if "%BUILD_GARBLE%"=="1" (

    if not exist "%GARBLE_BIN%" goto error_no_garble

    echo Found: %GARBLE_BIN%

)

echo Step 2 done

echo.



echo Step 3: Run tests

cd /d "%ENGINE_DIR%"

go test ./... >nul 2>&1

if errorlevel 1 goto error_test_failed

echo [OK] All tests passed

echo Step 3 done

echo.



echo Step 4: Build plain exe

if "%BUILD_PLAIN%"=="1" (

    echo Building plain...

    go build -trimpath -ldflags "-s -w" -o "%ENGINE_DIR%dbrt.exe" .

    if errorlevel 1 goto error_build_failed

    echo [OK] Plain exe: dbrt.exe

) else (

    echo [SKIP] Plain not selected

)

echo Step 4 done

echo.



echo Step 5: Build garble exe (anti-decompile)

rem env 提前设置（括号块内展开 PATH 含括号会截断 if 块）

set GOROOT=%TOOLCHAIN_DIR%

set PATH=%TOOLCHAIN_DIR%\bin;%PATH%

set GOTOOLCHAIN=local

if "%BUILD_GARBLE%"=="1" (

    echo Building garble... this takes ~5 minutes, do not close.

    "%GARBLE_BIN%" -seed=random build -trimpath -ldflags "-s -w" -o "%ENGINE_DIR%dbrt-garbled.exe" .

    if errorlevel 1 goto error_build_failed

    echo [OK] Garble exe: dbrt-garbled.exe

) else (

    echo [SKIP] Garble not selected

)

echo Step 5 done

echo.



echo Step 6: Assemble dist packages

if "%BUILD_PLAIN%"=="1" (

    if exist "%ENGINE_DIR%dist\DBReportTool" rd /s /q "%ENGINE_DIR%dist\DBReportTool"

    mkdir "%ENGINE_DIR%dist\DBReportTool\verify" 2>nul

    copy /Y "%ENGINE_DIR%dbrt.exe" "%ENGINE_DIR%dist\DBReportTool\dbrt.exe" >nul
    if not exist "%ENGINE_DIR%dist\DBReportTool\dbrt.exe" goto error_exe_locked

    copy /Y "%ENGINE_DIR%projects.json" "%ENGINE_DIR%dist\DBReportTool\projects.json" >nul

    copy /Y "%ENGINE_DIR%verify\verify_report.py" "%ENGINE_DIR%dist\DBReportTool\verify\verify_report.py" >nul

    echo [OK] dist\DBReportTool assembled (plain)

)

if "%BUILD_GARBLE%"=="1" (

    if exist "%ENGINE_DIR%dist\DBReportTool-防反编译" rd /s /q "%ENGINE_DIR%dist\DBReportTool-防反编译"

    mkdir "%ENGINE_DIR%dist\DBReportTool-防反编译\DBReportTool\verify" 2>nul

    copy /Y "%ENGINE_DIR%dbrt-garbled.exe" "%ENGINE_DIR%dist\DBReportTool-防反编译\DBReportTool\dbrt.exe" >nul

    copy /Y "%ENGINE_DIR%projects.json" "%ENGINE_DIR%dist\DBReportTool-防反编译\DBReportTool\projects.json" >nul

    copy /Y "%ENGINE_DIR%verify\verify_report.py" "%ENGINE_DIR%dist\DBReportTool-防反编译\DBReportTool\verify\verify_report.py" >nul

    echo [OK] dist\DBReportTool-防反编译 assembled (garble)

)

echo Step 6 done

echo.



echo Step 7: Create zip archives

if "%BUILD_PLAIN%"=="1" (

    del /f /q "%ENGINE_DIR%dist\DBReportTool_%VER%.zip" >nul 2>&1

    %SystemRoot%\System32\tar.exe -a -cf "%ENGINE_DIR%dist\DBReportTool_%VER%.zip" -C "%ENGINE_DIR%dist" DBReportTool

    if errorlevel 1 goto error_package_failed

    echo [OK] Zip: dist\DBReportTool_%VER%.zip

)

if "%BUILD_GARBLE%"=="1" (

    del /f /q "%ENGINE_DIR%dist\DBReportTool_%VER%_防反编译.zip" >nul 2>&1


    %SystemRoot%\System32\tar.exe -a -cf "%ENGINE_DIR%dist\DBReportTool_%VER%_防反编译.zip" -C "%ENGINE_DIR%dist\DBReportTool-防反编译" DBReportTool

    if errorlevel 1 goto error_package_failed

    echo [OK] Zip: dist\DBReportTool_%VER%_防反编译.zip

)

echo Step 7 done

echo.



echo Step 8: Cleanup

if exist "%ENGINE_DIR%dbrt-garbled.exe" del /f /q "%ENGINE_DIR%dbrt-garbled.exe"

echo Step 8 done

echo.



echo ========================================

echo   Build Complete!  (mode: %BUILD_DESC%, version: %VER%)

echo ========================================

echo.

echo [INFO] Outputs in: %ENGINE_DIR%dist\

if "%BUILD_PLAIN%"=="1"  echo   - DBReportTool_%VER%.zip (plain)

if "%BUILD_GARBLE%"=="1"  echo   - DBReportTool_%VER%_防反编译.zip (garble)

echo.

goto end



:error_no_go

echo [ERROR] Go not found in PATH

pause

exit /b 1



:error_no_garble

echo [ERROR] garble not found: %GARBLE_BIN%

echo [ERROR] Install with: go install mvdan.cc/garble@v0.17.0

pause

exit /b 1



:error_test_failed

echo [ERROR] Tests failed - fix before packaging

cd /d "%ENGINE_DIR%"

go test ./... 2>&1 | findstr FAIL

pause

exit /b 1



:error_build_failed

echo [ERROR] Build failed

cd /d "%ENGINE_DIR%"

pause

exit /b 1



:error_package_failed

echo [ERROR] Zip packaging failed

cd /d "%ENGINE_DIR%"

pause

exit /b 1



:end

pause

