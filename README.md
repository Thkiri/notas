# Second Brain

[![CI](https://github.com/Thkiri/notas/actions/workflows/ci.yml/badge.svg)](https://github.com/Thkiri/notas/actions/workflows/ci.yml)
[![License: MIT](https://img.shields.io/badge/License-MIT-7c6af7.svg)](LICENSE)
[![Platform](https://img.shields.io/badge/Platform-Windows%2010%2F11-0078D6.svg)](#descarga-rápida)
[![Built with Wails](https://img.shields.io/badge/Built%20with-Go%20%2B%20Wails%20v2-00ADD8.svg)](https://wails.io)

Bloc de notas flotante personal + lanzador rápido de rutas y comandos para Windows, compilado en un único `.exe` nativo con **Go**, **Wails v2 (WebView2)** y **SQLite (`FTS5`)**.

> **Nota**: Herramienta personal creada con asistencia de IA (*vibecoding*) para uso diario (ideas rápidas, notas de pruebas, snippets y accesos frecuentes). Se comparte *as-is* bajo licencia MIT, sin garantía ni compromiso de soporte.

---

## Características

- **Instantáneo y liviano**: ventana flotante sin bordes siempre disponible en segundo plano con consumo mínimo de RAM y sin consola negra.
- **Notas rápidas con SQLite + FTS5**:
  - Guardado automático con cola serializada por nota (sin pérdida de borradores al buscar o cambiar de etiqueta).
  - Búsqueda de texto completo instantánea (`FTS5`) y extracción automática de `#tags`.
  - Vista previa Markdown con checkboxes interactivos, fijado de notas (`★`), botón **Deshacer** por nota y confirmación antes de borrar.
  - Exportación en un clic a archivos `.md` con frontmatter YAML en `exports_md/`.
- **Rutas y Comandos (`Ctrl + 2`)**:
  - Guarda carpetas, archivos, comandos de PowerShell o URLs por categoría en la tabla `shortcuts` de `notes.db`.
  - Ejecución nativa en Windows con controles de seguridad integrados.

---

## Atajos de teclado

| Atajo | Acción |
| --- | --- |
| `Ctrl Derecho + Shift Derecho` | Mostrar / ocultar la ventana desde cualquier aplicación |
| `Esc` | Ocultar ventana rápidamente (guardado automático) |
| `Ctrl + 1` / `Ctrl + 2` | Cambiar entre **Notas** y **Rutas y Comandos** |
| `Ctrl + N` | Crear nueva nota |
| `Ctrl + K` | Enfocar buscador |
| `Ctrl + M` | Alternar vista previa Markdown |

---

## Seguridad y privacidad

- **100% local**: todos los datos viven en `notes.db` junto al ejecutable; sin telemetría ni nube obligatoria.
- **Sin `cmd /C` para abrir rutas/URLs**: utiliza `ShellExecuteW` nativo de Windows (`shell32.dll`), evitando inyección de metacaracteres (`&`, `|`, `^`).
- **Límite de confianza WebView ↔ Go**: `RunShortcut(id)` resuelve accesos estrictamente por ID desde SQLite, valida URLs con `net/url` (`http`/`https` + host obligatorio), abre directorios directo y exige un **diálogo nativo de confirmación de Windows** (`No` por defecto) antes de abrir archivos o ejecutar comandos en PowerShell.
- **Compilación limpia**: los binarios de Release se compilan con `-trimpath` y se publican junto con su suma `SHA256SUMS.txt`.

---

## Descarga rápida

1. Ve a la sección [**Releases**](https://github.com/Thkiri/notas/releases) y descarga `SecondBrain.exe` (puedes verificar su integridad con `SHA256SUMS.txt`).
2. Colócalo en cualquier carpeta (creará `notes.db` al lado del ejecutable).

> **Aviso sobre Windows SmartScreen**: al ser un ejecutable personal sin certificado comercial de firma digital, Windows Defender puede mostrar la pantalla *"Windows protegió su PC"*. Puedes hacer clic en **Más información → Ejecutar de todas formas**, o compilar el `.exe` tú mismo desde el código fuente siguiendo los pasos de abajo.

---

## Compilar desde el código fuente

Requisitos en Windows:
- **Go 1.24+**
- **Wails CLI v2** (`go install github.com/wailsapp/wails/v2/cmd/wails@v2.17.2`)
- **Edge WebView2 Runtime** (incluido por defecto en Windows 10/11)

```powershell
# Ejecutar análisis estático y pruebas unitarias
go vet ./...
go test -v -cover ./...

# Compilar el ejecutable de producción
wails build -clean -s -trimpath
```

El binario queda en `build\bin\SecondBrain.exe`.

### Publicar una nueva versión (GitHub Releases automático)

```powershell
git tag v0.1.0
git push origin v0.1.0
```

El workflow `.github/workflows/release.yml` corre las pruebas, compila `SecondBrain.exe` en `windows-latest`, genera `SHA256SUMS.txt` y publica el Release automáticamente.

---

## Licencia

Distribuido bajo la licencia **MIT**. Consulta el archivo [LICENSE](LICENSE) para más detalles.
