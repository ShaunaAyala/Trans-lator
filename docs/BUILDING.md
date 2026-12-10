# Building Trans-lator

## Repository layout

```
app/          Trans-lator.exe source (Go, package main), icons/version resource, tests
addon/        the WoW addon (addon/Trans-lator) and embed.go, which bundles it into Trans-lator.exe
installer/    Trans-lator-Setup.exe source
bin/          prebuilt helpers shipped with Trans-lator: translator-mt.exe, whisper-cli.exe
engine/       source and build script for translator-mt.exe
internal/     small vendored libraries (zstd decoder)
tools/        code generators, translation catalogs, the benchmark launcher
test/         addon tests (Lua) that also produce the frames the Go decoder tests read
third_party/  licenses of bundled components
docs/         guides, release notes
assets/       logo
```

Build outputs (`Trans-lator.exe`, `Trans-lator-Setup.exe`, `Trans-lator-addon-*.zip`, `installer/payload/`) land in the root and are git-ignored.

## Requirements

- **Go 1.24+**: https://go.dev/dl/ . The app and installer use only Go's standard library and need no cgo.
- **whisper-cli.exe**: prebuilt copy included in `bin/`; to build it yourself, see below.
- **translator-mt.exe** (offline translator): prebuilt copy included in `bin/`; to rebuild it, run `engine/build-engine.sh` on Linux with MinGW-w64 (see `engine/README.md`).
- Optional: **Lua 5.1** to run the addon-encoder test.

## One command (Windows)

```
build.bat
```

This produces:

| File | What |
|---|---|
| `Trans-lator.exe` | The app (embeds the addon, which it installs into WoW) |
| `Trans-lator-Setup.exe` | Per-user installer (embeds `Trans-lator.exe`, `whisper-cli.exe`, `translator-mt.exe`, the addon and the docs) |
| `Trans-lator-addon-<version>.zip` | The addon alone, ready for CurseForge |

## By hand

```
go build -trimpath -ldflags "-s -w -H windowsgui" -o Trans-lator.exe ./app
```

Cross-compiling from Linux or macOS works the same with `GOOS=windows GOARCH=amd64`.

The installer embeds everything in `installer/payload/` (which is git-ignored), so fill it first:

```
installer/payload/Trans-lator.exe
installer/payload/whisper-cli.exe          (from bin/)
installer/payload/translator-mt.exe            (from bin/)
installer/payload/whisper-cli-LICENSE.txt  (from bin/)
installer/payload/README.md, INSTALL.txt, LICENSE, THIRD_PARTY_NOTICES.md, PRIVACY.md
installer/payload/addon/Trans-lator/Trans-lator.toc, Translator.lua
```

Then run `cd installer && go build -trimpath -ldflags "-s -w -H windowsgui" -o ../Trans-lator-Setup.exe .`

Update `const version` in `installer/main_windows.go` for each release.

## Logo, icons and Windows resources

`go run ./tools/mkres` draws the icon and writes everything from it: `assets/logo/trans-lator.ico`, `trans-lator-small.ico` and `trans-lator-256.png`, the addon's `Media/icon.tga` and `Media/minimap.tga`, and both `rsrc_windows_amd64.syso` files (icons plus version info, taken from `appVersion` in `app/version.go`). No windres or other tools are needed. Run it again after changing the version.

The `.syso` files are committed, so a normal `go build` picks them up.

## Translations of the interface

App strings are keyed by their English text. Translations live in `tools/i18n/<lang>.json` (app) and `tools/i18n-addon/<wowLocale>.json` (addon); the installer's few strings are in `installer/i18n_windows.go`. After editing:

```
python3 tools/i18n_keys.py      # checks every catalog has every key
python3 tools/gen_i18n.py       # writes app/i18n_data.go
python3 tools/gen_addon_i18n.py # writes addon/Trans-lator/Locale.lua
```

## Tests

```
mkdir -p test/out && cd test && lua5.1 gen.lua out && lua5.1 ui_test.lua && cd ..
go test ./...
```

`gen.lua` runs the real addon code against a stubbed WoW API and writes pixel frames (including gamma distortion). `go test` decodes them, checks that corrupted frames are rejected, and tests language detection, shorthand expansion, the DeepL client (against a local mock server) and the offline model catalog, download, zstd/SHA-256 checks and pivoting (against a mock model server and a fake engine).

## Building whisper-cli.exe

whisper.cpp, static, CPU-only, AVX2, cross-compiled with MinGW-w64:

```
cmake -S whisper.cpp -B build-win -DCMAKE_TOOLCHAIN_FILE=mingw.cmake -DCMAKE_BUILD_TYPE=Release \
  -DBUILD_SHARED_LIBS=OFF -DGGML_NATIVE=OFF -DGGML_AVX=ON -DGGML_AVX2=ON -DGGML_FMA=ON -DGGML_F16C=ON \
  -DGGML_OPENMP=OFF -DWHISPER_BUILD_TESTS=OFF -DWHISPER_BUILD_SERVER=OFF -DWHISPER_SDL2=OFF \
  -DCMAKE_EXE_LINKER_FLAGS="-static -static-libgcc -static-libstdc++"
cmake --build build-win --target whisper-cli -j
```

(With older MinGW headers, the `THREAD_POWER_THROTTLING_STATE` block in `ggml/src/ggml-cpu/ggml-cpu.c` must be disabled.) On Windows with Visual Studio, the standard whisper.cpp CMake build works too.

## Versioning

- Addon: `## Version:` in `addon/Trans-lator/Trans-lator.toc`. The app compares this with the installed copy and updates WoW's AddOns folder automatically when it changes.
- App/installer: `const version` in `installer/main_windows.go`.
- Record every release in `CHANGELOG.md`.
