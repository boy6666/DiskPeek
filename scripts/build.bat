@echo off
rem 一键构建 DiskPeek:前端 -> 嵌入后端 -> 单 exe
setlocal
cd /d "%~dp0\.."

echo [1/3] Building frontend...
cd frontend
call npm install --no-audit --no-fund >nul 2>&1
call npm run build
if errorlevel 1 ( echo FRONTEND BUILD FAILED & exit /b 1 )
cd ..

echo [2/3] Embedding dist into backend...
if exist backend\web\build rmdir /s /q backend\web\build
xcopy /e /i /q frontend\dist backend\web\build >nul
if errorlevel 1 ( echo COPY FAILED & exit /b 1 )

echo [3/3] Compiling DiskPeek.exe (backend + embedded frontend)...
if not exist release mkdir release
cd backend
go build -ldflags "-s -w" -o ..\release\DiskPeek.exe .
if errorlevel 1 ( echo GO BUILD FAILED & exit /b 1 )
cd ..

echo.
echo ==============================================
echo   DONE  ^-^>  release\DiskPeek.exe
echo   双击即可运行,自动打开浏览器
echo ==============================================
endlocal
