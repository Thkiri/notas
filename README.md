<p align="center">
  <img src="build/appicon.png" alt="Velt" width="96" height="96" />
</p>

<h1 align="center">Velt</h1>

<p align="center">
  Notas rápidas, grafos de conexiones, lanzador de rutas/comandos y puente móvil en un solo ejecutable liviano para Windows (~50 MB de RAM).
</p>

<p align="center">
  <a href="https://github.com/Thkiri/notas/releases/latest"><strong>Descargar Velt.exe (Último Release)</strong></a>
  ·
  <a href="#características">Características</a>
  ·
  <a href="#compilar-desde-código">Compilar</a>
  ·
  <a href="#guías-de-configuración">Guías</a>
  ·
  <a href="#seguridad-y-privacidad">Seguridad</a>
</p>

---

## Qué es Velt

**Velt** es una utilidad de escritorio local-first escrita en **Go + Wails v2 (WebView2) + SQLite (`FTS5`)**, pensada para aparecer en un instante desde cualquier aplicación con un atajo global, anotar o buscar información sin fricción, conectar ideas en mapas visuales y volver a tu trabajo con `Esc`.

Sin Electron, sin cuentas obligatorias, sin suscripciones y sin depender de la nube.

---

## Descarga rápida (Windows 10 / 11)

1. Descarga `Velt.exe` desde [**Releases**](https://github.com/Thkiri/notas/releases/latest).
2. *(Opcional)* Verifica el hash SHA-256 con el archivo `SHA256SUMS.txt` del mismo release.
3. Ejecútalo directamente: no requiere instalador. Al abrirse queda disponible en los **iconos ocultos (bandeja de Windows)** y responde al atajo global `Ctrl Der + Shift Der` (configurable en Ajustes).

> Todos tus datos (`notes.db`, `settings.json`, `bridge.json`, `inbox/` y `exports_md/`) se guardan de forma persistente en `%APPDATA%\Velt`. Si actualizas desde una versión anterior (*Second Brain*), Velt migra automáticamente tus datos existentes sin borrar nada.

---

## Características

### Notas (3 modos intercambiables)
- **Hub:** captura rápida con **título y cuerpo** (`Ctrl+Enter` para guardar, botón `+ Tarea`), **plantillas rápidas** desde `+ Nueva nota ▾` (*Idea*, *Checklist*, *Bitácora*, *Proyecto*), filtros (`Todas`, `Fijadas`, `Con enlaces`, `Sin etiqueta`, **Papelera de 30 días**), menús `# Etiquetas` y `Orden`, vista Grilla/Lista compacta y **paginación (12 notas por página)** con `content-visibility: auto` para escalar a cientos de notas manteniendo la RAM plana.
- **Foco (Editor directo):** siempre editable al abrir cualquier nota, barra de formato en 1 clic (`H2`, `B`, `I`, `☑ Tarea`, `• Lista`, `</> Código`), **autocompletado en vivo de `[[enlaces]]` y `#etiquetas`**, etiquetas editables, botón `Deshacer` y borrado seguro a la Papelera temporal (30 días).
- **Flujo diario:** vista cronológica con filtros por rango de fecha (`Hoy`, `7 días`, `30 días`), estado, orden y etiquetas.
- **Paleta rápida (`Ctrl+K`):** búsqueda instantánea `FTS5` con navegación por teclado y vista previa en vivo.

### Mapas / Grafos multi-pestaña
- Conecta automáticamente notas que comparten `#tags` o enlaces `[[...]]` en un `<canvas>` nativo sin librerías pesadas.
- **Pestañas por proyecto:** además del grafo `General`, puedes crear pestañas propias (por ejemplo `Aiko`, `SGAM`, `Estudio`) filtradas por `#etiquetas` y guardadas en `settings.json`.
- Hitbox adaptativo para seleccionar nodos con facilidad, arrastre suave, zoom y panel de vista previa con salto directo al editor.

### Rutas y Comandos
- Guarda carpetas locales, archivos, comandos PowerShell y URLs frecuentes con **pre-selección y autodetección de tipo** al escribir/pegar.
- **Doble clic** para abrir o ejecutar, con filtros por tipo y confirmación nativa de Windows antes de lanzar comandos o archivos ejecutables.

### Puente PC ↔ Celular
- **En casa (Wi-Fi local):** servidor HTTP embebido (`POST /send`, token `X-Bridge-Token`, límite 50 MB) compatible con *HTTP Shortcuts* en Android sin necesidad de Modo Desarrollador.
- **Fuera de casa (4G/5G):** integración opcional con un Bot privado de Telegram (*long polling* restringido a tu `user_id`); los mensajes `/nota ...` crean notas automáticamente y puedes enviar mensajes de vuelta al teléfono.
- IP y token ocultos por defecto en la interfaz; credenciales cifradas en disco con **Windows DPAPI**.

### Lector `.md` / Docs (solo lectura)
- Abre cualquier archivo `.md` o `.txt` desde el explorador de Windows (como tus guías en `docs/` o cualquier `README.md`) y visualízalo formateado dentro de Velt en modo **solo lectura**, sin riesgo de alterar el archivo original.
- Guarda tus archivos abiertos en una lista de acceso rápido, permite recargar desde disco, abrir la carpeta contenedora o copiar el contenido como nota editable en 1 clic.

### Automatización, Bandeja y Respaldos
- **Inicio automático con Windows:** activable desde *Ajustes → General* (arranca oculto en la bandeja del sistema con `--minimized` sin interrumpir tu escritorio) e **instancia única** (`SingleInstanceLock`) para evitar ventanas duplicadas.
- **Menú útil en la bandeja de Windows:** clic derecho en el icono para abrir Velt, crear una **Nueva nota rápida**, abrir la **Carpeta Inbox**, lanzar **Respaldar notas ahora** o ejecutar tus **rutas/comandos guardados**.
- **Respaldo automático programable (Local o Google Drive):** exporta tus notas a `.md` (y copia opcional de `notes.db`) hacia cualquier carpeta local o de Google Drive cada *N horas*, *1 vez al día*, *cada 2 o 5 días*, *semanal* o *mensual*.

### Personalización y Temas
- **8 paletas listas en `frontend/dist/themes/`:** *Grafito Minimal*, *Papel Editorial*, *Bosque Nocturno*, *Arquitectónico*, *Windows 11*, *Windows 7*, *Clásico Win98* y *Terminal*.
- Configurable desde **Ajustes (⚙️)**: vista inicial, pestaña inicial, atajo global, inicio con Windows, `AlwaysOnTop`, secciones visibles en el rail y programación de respaldos.

---

## Guías de configuración

- [Respaldos automáticos a carpeta local o Google Drive (y lectura offline con Markor)](docs/respaldos-y-drive.md)
- [Cómo crear y conectar tu Bot privado de Telegram](docs/bot-telegram.md)

---

## Atajos predeterminados

| Atajo | Acción |
| --- | --- |
| `Ctrl Der + Shift Der` | Mostrar / ocultar Velt desde cualquier ventana (configurable) |
| `Ctrl + K` | Abrir paleta de búsqueda rápida |
| `Ctrl + N` | Crear nueva nota |
| `Ctrl + 1 / 2 / 3 / 4 / 5` | Cambiar entre Notas, Mapas, Rutas, Puente y Lector `.md` |
| `Esc` | Volver desde el editor al Hub, o ocultar la ventana a la bandeja |

---

## Arquitectura del proyecto

```text
.
├── main.go                       # Entrada Wails v2 + embed de frontend/dist
├── internal/
│   ├── app/                      # Backend expuesto a Wails y persistencia de settings.json
│   ├── db/                       # SQLite (modernc.org/sqlite) + FTS5 + exportación .md
│   ├── bridge/                   # Servidor HTTP local Wi-Fi, Telegram polling y cifrado DPAPI
│   └── platform/                 # Win32: atajo global, enfoque inteligente, bandeja y portapapeles
├── frontend/dist/
│   ├── index.html
│   ├── static/                   # styles.css y app.js (sin frameworks ni dependencias externas)
│   └── themes/                   # 8 hojas CSS planas intercambiables en vivo
├── build/                        # Icono oficial (appicon.png / windows/icon.ico) y manifiesto
├── docs/                         # Guías de configuración (respaldos/Drive y bot de Telegram)
└── tests/                        # Pruebas unitarias de BD, respaldos, seguridad, DPAPI y Puente HTTP
```

---

## Compilar desde código

### Requisitos
- **Windows 10 / 11** (con WebView2 Runtime, incluido por defecto en Windows moderno)
- **Go 1.26+**
- **Wails CLI v2** (`go install github.com/wailsapp/wails/v2/cmd/wails@v2.17.2`)

### Tests y compilación
```powershell
node --check frontend/dist/static/app.js
go vet ./...
go test -v ./...
wails build -s -trimpath
```

El ejecutable queda en `build\bin\Velt.exe`.

---

## Seguridad y privacidad

- **100% local por defecto:** tus notas nunca salen de tu equipo salvo que configures explícitamente tu propio bot privado de Telegram.
- **Secretos cifrados en reposo:** el token del Puente y el token de Telegram se cifran con Windows DPAPI (`CryptProtectData`).
- **Protección contra ejecución accidental:** toda eliminación en la interfaz pide confirmación explícita, y las rutas/comandos que ejecutan scripts o PowerShell requieren aprobación en un diálogo nativo del sistema operativo.

---

## Licencia

Distribuido bajo licencia **MIT**. Consulta [LICENSE](LICENSE) para más detalles.
