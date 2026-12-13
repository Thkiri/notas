# Second Brain (Go + Wails + SQLite)

Herramienta personal liviana (desarrollada con asistencia de IA / *vibecoding* para uso propio): bloc de notas rápido flotante + lanzador de rutas y comandos en un único `.exe` nativo de Windows.

## Funciones
- **Atajo global**: `Ctrl Derecho + Shift Derecho` para mostrar / ocultar desde cualquier ventana (`Esc` oculta rápido).
- **Notas rápidas**: guardado automático en SQLite local (`notes.db`), búsqueda instantánea con `FTS5`, extracción automática de `#tags`, vista previa Markdown, historial **Deshacer** por nota y confirmación antes de borrar.
- **Rutas y Comandos** (`Ctrl + 2`): guarda carpetas, comandos de PowerShell o URLs para abrirlos en un clic (usando `ShellExecuteW` nativo de Windows, sin pasar por `cmd /C`).
- **Exportación**: exporta todas las notas a archivos `.md` con frontmatter en `exports_md/`.

## Compilar y probar
Requiere **Go** y **Wails CLI v2**:

```powershell
go test -v -cover ./...
wails build -clean -s
```

El binario compilado queda en `build\bin\SecondBrain.exe` (ignorado por Git junto con `notes.db` y `exports_md/`).
