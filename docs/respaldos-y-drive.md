# Guía de Respaldos Automáticos (Local y Google Drive)

Velt guarda tus notas de forma local en `%APPDATA%\Velt\notes.db`, pero puedes configurar un **respaldo automático programable** para exportar tus notas en formato Markdown (`.md`) y una copia opcional de la base de datos hacia una carpeta local o sincronizada con **Google Drive**.

---

## 1. Preparar la carpeta de destino

### Opción A: Respaldo en Google Drive (recomendado)
Para enviar respaldos a Google Drive sin depender de claves OAuth ni servidores externos, usa **Google Drive para escritorio**:

1. Descarga e instala [Google Drive para escritorio](https://www.google.com/drive/download/) en Windows e inicia sesión.
2. En el Explorador de Windows aparecerá tu unidad de Drive (habitualmente `G:\Mi unidad\`).
3. Crea una carpeta dedicada dentro de tu unidad, por ejemplo:
   `G:\Mi unidad\Velt-Respaldo`
4. *(Opcional)* Si prefieres una carpeta local sincronizada (como OneDrive, Dropbox o Syncthing), el procedimiento es idéntico: crea la carpeta dentro de esa ruta sincronizada.

### Opción B: Respaldo en disco local o USB
Crea cualquier carpeta en tu PC o disco externo, por ejemplo:
`D:\Respaldos\Velt`

---

## 2. Configurar la programación en Velt

1. Abre Velt y haz clic en **Ajustes (⚙️)** en la esquina inferior izquierda.
2. Ve a la pestaña **Datos y Respaldo**.
3. En la tarjeta **Respaldo automático programable (Local o Google Drive)**:
   - Activa el interruptor **Activo**.
   - Haz clic en **Elegir carpeta...** y selecciona tu carpeta (`G:\Mi unidad\Velt-Respaldo` o tu ruta local).
   - Selecciona la **Frecuencia** deseada:
     - **Cada N horas**: puedes indicar cualquier intervalo entre `1` y `720` horas (ej. cada `4` o `6` horas).
     - **1 vez al día**: cada 24 horas.
     - **Cada 2 días** / **Cada 5 días**.
     - **1 vez a la semana** (7 días).
     - **1 vez al mes** (30 días).
   - *(Recomendado)* Deja marcada la casilla **Incluir copia de `notes.db`** para guardar también una copia exacta de tu base SQLite en `_db_backup\notes.db`.
4. Haz clic en **Guardar programación**.
5. Haz clic en **Respaldar ahora** para verificar de inmediato que los archivos `.md` aparecen en la carpeta elegida.

> **Nota:** También puedes lanzar un respaldo manual en cualquier momento haciendo clic derecho en el **icono de Velt en la bandeja de Windows** → **Respaldar notas ahora**.

---

## 3. Ver y editar tus notas offline en Android (con Markor)

Como Velt exporta archivos `.md` estándar, puedes leerlos en tu teléfono incluso sin internet:

1. Instala **Markor** (open source, disponible en Google Play y F-Droid).
2. Sincroniza tu carpeta `Velt-Respaldo` de Google Drive hacia una carpeta local de tu teléfono (por ejemplo con *Autosync for Google Drive* o *Syncthing*).
3. En Markor, selecciona esa carpeta local como tu directorio de notas.
4. Tendrás todas tus notas disponibles offline en formato texto plano Markdown.
