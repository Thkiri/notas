# Guía rápida: Configurar el Bot privado de Telegram

El **Puente Móvil** de Velt permite enviar texto, enlaces y archivos desde tu teléfono a tu PC (y recibir mensajes de vuelta) incluso cuando estás fuera de casa en 4G/5G, usando tu propio bot privado de Telegram.

---

## Paso 1: Crear tu bot en Telegram

1. Abre Telegram y busca al bot oficial **`@BotFather`**.
2. Envía el comando `/newbot`.
3. Elige un **nombre** visible (ejemplo: `Mi Velt Personal`).
4. Elige un **usuario** terminado en `bot` (ejemplo: `mi_velt_personal_bot`).
5. `@BotFather` responderá con un **HTTP API Token** con un formato similar a:
   `1234567890:AAHxxxxxxxxxxxxxxxxxxxxxxxxxxxxx`
6. Copia ese token y **no lo compartas con nadie**.

---

## Paso 2: Obtener tu User ID numérico

Para que **nadie más** pueda escribirle a tu bot aunque descubra su nombre, Velt exige tu `User ID` numérico y rechaza cualquier mensaje de otros usuarios.

1. Busca en Telegram el bot **`@userinfobot`** (o **`@RawDataBot`**).
2. Presiona **Iniciar** (`/start`).
3. Copia el número que aparece en **`Id:`** (ejemplo: `987654321`).

---

## Paso 3: Conectar el bot en Velt

1. Abre Velt y ve a **Ajustes (⚙️) → Puente Móvil**.
2. En la sección **Bot privado de Telegram**:
   - Pega el **Bot Token** de `@BotFather`.
   - Ingresa tu **User ID** numérico.
3. Haz clic en **Guardar configuración del Puente**.

> **Seguridad:** Velt cifra el token en disco usando **Windows DPAPI** (`CryptProtectData`), por lo que nunca se guarda en texto plano.

---

## Paso 4: Probar la conexión

1. En Telegram, abre una conversación con **tu bot nuevo** y presiona **Iniciar** (`/start`).
2. Envía un mensaje de prueba:
   - Un mensaje normal (ej. `Revisar factura mañana`) llegará a la pestaña **Puente móvil** en Velt (y podrás convertirlo en nota en 1 clic con `→ Nota`).
   - Un mensaje que comience con `/nota` (ej. `/nota Comprar cable USB-C #compras`) crea una nota directamente en Velt.
   - Si envías una foto o archivo (hasta 50 MB), se descarga automáticamente en la carpeta **Inbox** de Velt.
3. Desde la barra inferior de la pestaña **Puente móvil** en Velt, escribe un texto y presiona **Enviar al celular** para verificar que lo recibes en Telegram.
