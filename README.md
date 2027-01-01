# Trans-lator

**Traduce el chat de World of Warcraft en tiempo real, sin conexión.**
*Read and answer World of Warcraft chat in your own language, offline. English summary below.*

Trans-lator es un addon pequeño para WoW más una ventana para Windows que se pone encima del chat del juego. Los mensajes en inglés, portugués y otros idiomas aparecen traducidos al instante, con el formato del chat de WoW, y puedes responder en tu idioma.

## Funciones

- **Traducción en vivo** de grupo, banda, hermandad, susurros, Battle.net, decir y canales.
- **Sin conexión:** el motor de traducción (Bergamot, el de Firefox Translations) corre en tu PC. Nada sale de tu computadora.
- **Responde en su idioma.** La caja de respuesta entiende `/g`, `/p`, `/ra`, `/s`, `/1`…`/9`, `/w Nombre`, `/r`, Ctrl+R y Ctrl+A. Con "Enter envía a WoW" el mensaje va directo al juego.
- **Se ve como WoW:** colores de canal y de clase, ítems con el color de su calidad, misiones y hechizos linkeados, y marcas de banda (`{rt1}`…`{rt8}`, `{skull}`…).
- **Entiende la jerga** (LFG, WTS, pst, omw, lock, VC, BoE…) y el inglés informal ("ill be back", "its ok", "u", mensajes en mayúsculas). Agrega tus propias palabras con `/keep palabra`.
- **Filtros por canal** dentro del juego (`/tl`), con la configuración compartida por toda tu cuenta.
- **Estilos:** estilo WoW o tarjetas; texto original debajo, al pasar el mouse o oculto; etiqueta de idioma opcional; ícono flotante al minimizar.
- **Motores opcionales:** MyMemory (gratis, en línea), Google Cloud, DeepL y Azure con tu propia clave. Si fallan, vuelve solo al motor offline.

## Instalar

1. Descarga `Trans-lator-Setup.exe` desde [Releases](../../releases/latest).
2. Ejecútalo. Windows puede avisar que el archivo no está firmado: "Más información" → "Ejecutar de todas formas".
3. El instalador pone la app en `%LOCALAPPDATA%\Programs\Trans-lator` y copia el addon a tu carpeta de WoW.
4. Entra al juego y escribe `/tl` para elegir qué canales traducir.
5. Pon la ventana de Trans-lator encima del chat de WoW.

Requisitos: Windows 10 u 11 (64 bits) y World of Warcraft (Classic Era, Anniversary, Forever, Mists of Pandaria Classic o Retail).

## Cómo funciona

El addon escucha el chat dentro de WoW y dibuja cada mensaje como una franja diminuta de píxeles de colores. Trans-lator lee esa franja de la pantalla unas 30 veces por segundo, arma el mensaje, lo traduce en tu PC y lo muestra. No se inyecta nada en el juego.

En mazmorras y peleas de jefe de Retail, Blizzard oculta el chat a los addons. Esos mensajes no se pueden leer ni traducir.

Si WoW usa HDR y Trans-lator indica que los colores están alterados, escribe `/tl hdr` dentro del juego para activar la captura compatible con HDR. Actualiza tanto el addon como la app de Windows antes de usar este modo. Escribe `/tl test pt` para comprobar que llega una traducción al español. Para traducir canales públicos, activa **Canales** en `/tl`.

## Compilar

Necesitas Go 1.24 o más nuevo. Ejecuta `build.bat`: genera `Trans-lator.exe`, `Trans-lator-Setup.exe` y el zip del addon. Más detalles en [docs/BUILDING.md](docs/BUILDING.md).

## Créditos y licencia

Trans-lator es un fork de [Parley](https://github.com/Duhlude/parley), de Magichouse Media, y se publica con la misma licencia MIT (ver [LICENSE](LICENSE)). Usa Bergamot, los modelos de Firefox Translations, CLD2 y datos de jerga de BabelChat y WoW Translator; el detalle está en [THIRD_PARTY_NOTICES.md](THIRD_PARTY_NOTICES.md).

Proyecto de fans, no afiliado a Blizzard Entertainment. World of Warcraft es una marca registrada de Blizzard Entertainment, Inc.

---

## English

Trans-lator is a small WoW addon plus a Windows overlay that sits on top of the game's chat. Messages in other languages appear translated instantly, in WoW's own chat format, and you can reply in your language. Translation runs **offline on your PC** (Bergamot / Firefox Translations models); MyMemory, Google Cloud, DeepL and Azure are optional.

Install: download `Trans-lator-Setup.exe` from [Releases](../../releases/latest), run it, then type `/tl` in game. A fork of [Parley](https://github.com/Duhlude/parley) by Magichouse Media, MIT licence. Fan project, not affiliated with Blizzard Entertainment.
