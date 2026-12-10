# translator-mt (offline translation engine)

`translator-mt.exe` is the small helper that Trans-lator starts for offline translation. It wraps
[bergamot-translator](https://github.com/browsermt/bergamot-translator) (the engine behind
Firefox Translations, MPL-2.0) and [CLD2](https://github.com/CLD2Owners/cld2) language
detection (Apache-2.0) behind a line-based protocol on stdin/stdout. See the comment at the
top of `translator-mt.cpp` for the protocol.

Trans-lator downloads Mozilla's translation models (MPL-2.0) from Firefox's model server the first
time a language is needed and keeps them in `%APPDATA%\Trans-lator\models\translate`.

## Building

`build-engine.sh` cross-compiles it on Linux with MinGW-w64 (posix threads). It fetches the
pinned sources, applies `bergamot-mingw.patch` (MinGW fixes: aligned allocation, header case,
no `-Werror`, no git revision step) and writes `bin/translator-mt.exe`.

```
sudo apt install cmake ninja-build g++-mingw-w64-x86-64-posix curl
engine/build-engine.sh
```
