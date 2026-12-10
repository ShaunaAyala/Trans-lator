@echo off
rem Runs Trans-lator's translation benchmark (offline vs DeepL). Results go to the benchmark folder.
cd /d "%~dp0"
rem Put this next to Trans-lator.exe (or run it from tools\ after build.bat).
if exist Trans-lator.exe (start "Trans-lator benchmark" Trans-lator.exe --benchmark) else (start "Trans-lator benchmark" ..\Trans-lator.exe --benchmark)
