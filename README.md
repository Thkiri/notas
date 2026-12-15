# Second Brain

[![CI](https://github.com/Thkiri/notas/actions/workflows/ci.yml/badge.svg)](https://github.com/Thkiri/notas/actions/workflows/ci.yml)
[![License: MIT](https://img.shields.io/badge/License-MIT-7c6af7.svg)](LICENSE)
[![Platform](https://img.shields.io/badge/Platform-Windows%2010%2F11-0078D6.svg)](#descarga-rápida)
[![Built with Wails](https://img.shields.io/badge/Built%20with-Go%201.26%2B%20%2B%20Wails%20v2-00ADD8.svg)](https://wails.io)

Herramienta personal para Windows con múltiples estilos intercambiables (**Windows 98 Clásico**, **Windows 7 Aero**, **Windows 11 Fluent** y **Terminal CRT**, cada uno con modo **Nocturno**): bloc de notas rápido, lanzador de rutas/comandos y puente PC ↔ celular compilado en un único `.exe` nativo con **Go 1.26+**, **Wails v2 (WebView2)** y **SQLite (`FTS5`)**.

> **Nota**: Herramienta personal creada con asistencia de IA para uso diario (ideas rápidas, notas de pruebas, snippets, accesos frecuentes y envío de archivos/texto desde el celular). Se comparte *as-is* bajo licencia MIT, sin garantía ni compromiso de soporte.

---

## Características

- **Instantáneo y siempre en segundo plano**:
  - Ventana liviana sin bordes (~50 MB de RAM), sin consola negra y con ícono nativo en la **bandeja del sistema de Windows (iconos ocultos)** con menú contextual (`Mostrar`, `Ocultar`, `Salir`).
  - **Enfoque inteligente**: sube al primer plano al abrirla o llamarla con el atajo global y luego actúa como una ventana normal (otras apps pueden superponerse sin estorbar; incluye opción *"Mantener siempre encima"* en Ajustes).
- **Templates visuales intercambiables (`frontend/dist/templates/`)**:
  - **Windows 98 Clásico** (`win98`), **Windows 7 Aero** (`win7`), **Windows 11 Fluent** (`win11`) y **Terminal Retro CRT** (`terminal`), con vista previa en tiempo real y soporte para modo **Nocturno**.
- **Ajustes personalizables (`settings.json`)**:
  - Oculta pestañas (`Rutas`, `Puente`), barra de estado o botones que no uses.
  - Personaliza o desactiva el atajo global de Windows y cualquier atajo interno.
- **Notas rápidas (`Ctrl + 1`) con SQLite + FTS5**:
  - Guardado automático con cola serializada por nota (sin pérdida de borradores al buscar o cambiar de etiqueta).
  - Búsqueda de texto completo instantánea (`FTS5`) y extracción automática de `#tags`.
  - Vista previa Markdown con checkboxes interactivos, fijado de notas, botón **Deshacer** por nota y confirmación antes de borrar.
  - Exportación en un clic a archivos `.md` con frontmatter YAML en `%APPDATA%\SecondBrain\exports_md\`.
- **Rutas y Comandos (`Ctrl + 2`)**:
  - Guarda carpetas, archivos, comandos de PowerShell o URLs por categoría en la tabla `shortcuts` de `notes.db`.
  - Ejecución nativa en Windows con controles de seguridad integrados.
- **Puente PC ↔ Celular (`Ctrl + 3`)**:
  - **Modo Casa (HTTP local Wi-Fi)**: servidor HTTP en Go siempre activo en segundo plano (`POST /send` con header `X-Bridge-Token`, límite 50 MB) pensado para compartir directo desde el menú nativo de Android usando **HTTP Shortcuts**, sin abrir navegador ni Modo Desarrollador. La IP local y el token permanecen ocultos por defecto en pantalla.
  - **Modo Fuera de Casa (Bot privado de Telegram)**: escucha por *long polling* (sin abrir puertos en el router) restringido estrictamente a tu `user_id`. Soporta mensajes de texto, fotos, documentos y `/nota ...` para crear notas directo en Second Brain, además de enviar texto desde la PC a tu Telegram.
  - **Integración directa**: copia automática de texto al portapapeles de Windows, archivos guardados en `inbox/` y botón `+ Nota` para convertir cualquier elemento recibido en nota.

---

## Atajos de teclado (predeterminados y personalizables en Ajustes)

| Atajo | Acción |
| --- | --- |
| `Ctrl Derecho + Shift Derecho` | Traer al frente / ocultar la ventana desde cualquier aplicación |
| `Esc` | Ocultar ventana rápidamente (guardado automático) |
| `Ctrl + 1` / `Ctrl + 2` / `Ctrl + 3` | Cambiar entre **Notas**, **Rutas y Comandos** y **Puente** |
| `Ctrl + \` | Mostrar / ocultar la barra lateral de notas |
| `Ctrl + N` | Crear nueva nota |
| `Ctrl + K` | Enfocar buscador |
| `Ctrl + M` | Alternar vista previa Markdown |

---

## Estructura del proyecto

```text
├── main.go                       # Entry point de Wails + embed de frontend/dist
├── internal/
│   ├── app/                      # API expuesta al frontend (Notas, Rutas, Puente y Ajustes)
│   ├── bridge/                   # Servidor HTTP local, Bot de Telegram y config DPAPI
│   ├── db/                       # SQLite + FTS5 (notes, shortcuts, bridge_items)
│   └── platform/                 # Win32 nativo (hotkey, ShellExecuteW, tray, DPAPI, clipboard)
├── tests/                        # Pruebas unitarias (DB, seguridad de App, Ajustes, DPAPI y Puente)
├── frontend/dist/
│   ├── index.html / app.js / styles.css
│   └── templates/
│       ├── win98/theme.css       # Windows 98 Clásico
│       ├── win7/theme.css        # Windows 7 Aero
│       ├── win11/theme.css       # Windows 11 Fluent
│       └── terminal/theme.css    # Terminal Retro CRT
└── .github/workflows/            # CI y publicación automática de Releases
```

---

## Seguridad y privacidad

- **100% local por defecto**: los datos persistentes viven en `%APPDATA%\SecondBrain` (`notes.db`, `settings.json`, `bridge.json`, `inbox/` y `exports_md/`), a salvo al actualizar o recompilar el ejecutable.
- **Secretos cifrados con Windows DPAPI**: el token del puente Wi-Fi y el token del bot de Telegram se guardan cifrados con `CryptProtectData` atados a tu usuario de Windows (nunca en texto plano).
- **Puente endurecido y privado**: IP local y token ocultos por defecto en la UI, validación de `X-Bridge-Token` en tiempo constante (`subtle.ConstantTimeCompare`), sanitización de nombres de archivo contra *path traversal* en `inbox/`, y lista blanca estricta por `user_id` en Telegram. Al aceptar el aviso de Windows Firewall la primera vez, permite únicamente **Redes privadas**.
- **Sin `cmd /C` para abrir rutas/URLs**: utiliza `ShellExecuteW` nativo de Windows (`shell32.dll`), evitando inyección de metacaracteres (`&`, `|`, `^`).
- **Límite de confianza WebView ↔ Go**: `RunShortcut(id)` resuelve accesos estrictamente por ID desde SQLite, valida URLs con `net/url` (`http`/`https` + host obligatorio), abre directorios directo y exige un **diálogo nativo de confirmación de Windows** (`No` por defecto) antes de abrir archivos o ejecutar comandos en PowerShell.
- **Compilación limpia**: los binarios de Release se compilan con `-trimpath` y se publican junto con su suma `SHA256SUMS.txt`.

---

## Descarga rápida

- **Descarga directa (última versión)**: [SecondBrain.exe](https://github.com/Thkiri/notas/releases/latest/download/SecondBrain.exe)
- **Todos los Releases y checksums**: [Releases](https://github.com/Thkiri/notas/releases)

Coloca `SecondBrain.exe` en cualquier carpeta (guardará tus datos y ajustes en `%APPDATA%\SecondBrain`).

> **Aviso sobre Windows SmartScreen**: al ser un ejecutable personal sin certificado comercial de firma digital, Windows Defender puede mostrar la pantalla *"Windows protegió su PC"*. Puedes hacer clic en **Más información → Ejecutar de todas formas**, o compilar el `.exe` tú mismo desde el código fuente.

---

## Compilar desde el código fuente

Requisitos en Windows:
- **Go 1.26+** (definido en `go.mod`)
- **Wails CLI v2** (`go install github.com/wailsapp/wails/v2/cmd/wails@v2.17.2`)
- **Edge WebView2 Runtime** (incluido por defecto en Windows 10/11)

```powershell
# Ejecutar análisis estático y pruebas unitarias
go vet ./...
go test -v -cover ./...

# Compilar el ejecutable de producción
wails build -s -trimpath
```

El binario queda en `build\bin\SecondBrain.exe`.

### Publicar una nueva versión (GitHub Releases automático)

```powershell
git tag -a v0.3.0 -m "Release v0.3.0"
git push origin v0.3.0
```

El workflow `.github/workflows/release.yml` corre las pruebas, compila `SecondBrain.exe` en `windows-latest`, genera `SHA256SUMS.txt` y publica el Release automáticamente.

---

## Licencia

Distribuido bajo la licencia **MIT**. Consulta el archivo [LICENSE](LICENSE) para más detalles.
