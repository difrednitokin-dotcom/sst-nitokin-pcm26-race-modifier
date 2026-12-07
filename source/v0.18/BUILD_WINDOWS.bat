@echo off
setlocal
cd /d "%~dp0"
title SST NITOKIN - Race Modifier v0.17 Native
powershell.exe -NoLogo -NoProfile -ExecutionPolicy Bypass -File "%~dp0BUILD_WINDOWS.ps1"
if errorlevel 1 (
 echo Packaging failed. Send the error above.
 pause
 exit /b 1
)
echo Ready: Release\PCM26_Race_Modifier.exe
pause
