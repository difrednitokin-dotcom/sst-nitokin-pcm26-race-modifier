@echo off
setlocal
cd /d "%~dp0"
where go >nul 2>&1 || (echo Install Go 1.22+ to rebuild source. & pause & exit /b 1)
set GOOS=windows
set GOARCH=amd64
set CGO_ENABLED=0
go build -trimpath -ldflags="-s -w -H=windowsgui" -o "prebuilt\PCM26_Race_Modifier.host.exe" .
if errorlevel 1 (pause & exit /b 1)
powershell.exe -NoProfile -Command "(Get-FileHash -LiteralPath 'prebuilt\PCM26_Race_Modifier.host.exe' -Algorithm SHA256).Hash | Set-Content -Encoding ascii 'prebuilt\SHA256.txt'"
if errorlevel 1 (pause & exit /b 1)
call BUILD_WINDOWS.bat
