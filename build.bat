@echo off
rem Builds Trans-lator.exe and Trans-lator-Setup.exe (needs Go 1.24+ from https://go.dev/dl/).
rem bin\translator-mt.exe (offline translator) and bin\whisper-cli.exe are prebuilt; see engine\README.md to rebuild it.
cd /d "%~dp0"
go build -trimpath -ldflags "-s -w -H windowsgui" -o Trans-lator.exe ./app
if errorlevel 1 (echo Build failed & pause & exit /b 1)
if exist installer\payload rmdir /s /q installer\payload
mkdir installer\payload
copy /y Trans-lator.exe installer\payload\ >nul
copy /y bin\whisper-cli.exe installer\payload\ >nul
copy /y bin\translator-mt.exe installer\payload\ >nul
copy /y bin\whisper-cli-LICENSE.txt installer\payload\ >nul
for %%f in (README.md INSTALL.txt LICENSE THIRD_PARTY_NOTICES.md PRIVACY.md CHANGELOG.md) do copy /y %%f installer\payload\ >nul
mkdir installer\payload\third_party
copy /y third_party\* installer\payload\third_party\ >nul
mkdir installer\payload\addon\Trans-lator
xcopy /e /i /y /q addon\Trans-lator installer\payload\addon\Trans-lator >nul
rem Pack the English and Portuguese offline languages so nothing is downloaded on first use.
rem They come from the app's models folder (fill it by using those languages once, or with the local check test).
for %%p in (en-es es-en pt-en en-pt) do (
  if not exist "%APPDATA%\Trans-lator\models\translate\%%p\ready.json" (echo Missing offline model %%p in %APPDATA%\Trans-lator\models\translate & pause & exit /b 1)
  xcopy /e /i /y /q "%APPDATA%\Trans-lator\models\translate\%%p" installer\payload\models\translate\%%p >nul
)
cd installer
go build -trimpath -ldflags "-s -w -H windowsgui" -o ..\Trans-lator-Setup.exe .
if errorlevel 1 (echo Installer build failed & pause & exit /b 1)
cd ..
for /f "tokens=3" %%v in ('findstr /b /c:"## Version:" addon\Trans-lator\Trans-lator.toc') do set ADDONVER=%%v
powershell -NoProfile -Command "Compress-Archive -Path addon\Trans-lator -DestinationPath Trans-lator-addon-%ADDONVER%.zip -Force"
echo Built Trans-lator.exe, Trans-lator-Setup.exe and Trans-lator-addon-%ADDONVER%.zip
