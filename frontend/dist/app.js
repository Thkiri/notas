/**
 * Second Brain Frontend — Wails (Go) Bridge.
 * Notes + Rutas y Comandos in one fast floating app.
 */

const Bridge = {
  _api() {
    return (
      (window.go && window.go.app && window.go.app.App) ||
      (window.go && window.go.main && window.go.main.App)
    );
  },
  isReady() {
    return Boolean(Bridge._api());
  },
  getState: (query = "", tag = "") => Bridge._api().GetState(query, tag),
  createNote: (content = "") => Bridge._api().CreateNote(content),
  updateNote: (id, content) => Bridge._api().UpdateNote(id, content),
  togglePin: (id) => Bridge._api().TogglePin(id),
  deleteNote: (id) => Bridge._api().DeleteNote(id),
  listShortcuts: (query = "") => Bridge._api().ListShortcuts(query),
  createShortcut: (name, kind, target, category) =>
    Bridge._api().CreateShortcut(name, kind, target, category),
  deleteShortcut: (id) => Bridge._api().DeleteShortcut(id),
  runShortcut: (id) => Bridge._api().RunShortcut(id),
  exportMarkdown: () => Bridge._api().ExportMarkdown(),
  hideWindow: () => Bridge._api().HideWindow(),
  quitApp: () => Bridge._api().QuitApp(),
  getMeta: () => Bridge._api().GetMeta(),
  getBridgeState: () => Bridge._api().GetBridgeState(),
  saveBridgeConfig: (httpEnabled, port, autoCopy, telegramToken, telegramUserID) =>
    Bridge._api().SaveBridgeConfig(httpEnabled, port, autoCopy, telegramToken, telegramUserID),
  regenerateBridgeToken: () => Bridge._api().RegenerateBridgeToken(),
  sendToPhone: (text) => Bridge._api().SendToPhone(text),
  promoteBridgeItemToNote: (id) => Bridge._api().PromoteBridgeItemToNote(id),
  openBridgeItemFile: (id) => Bridge._api().OpenBridgeItemFile(id),
  openBridgeInbox: () => Bridge._api().OpenBridgeInbox(),
  deleteBridgeItem: (id) => Bridge._api().DeleteBridgeItem(id),
  getSettings: () => Bridge._api().GetSettings(),
  saveSettings: (settings) => Bridge._api().SaveSettings(settings),
  resetSettings: () => Bridge._api().ResetSettings(),
};

const DEFAULT_SETTINGS = {
  global_hotkey: "rctrl+rshift",
  theme_template: "win98",
  default_tab: "notes",
  always_on_top: false,
  start_sidebar_hidden: false,
  show_status_bar: true,
  tabs: { shortcuts: true, bridge: true },
  buttons: {
    sidebar: true,
    theme: true,
    export: true,
    undo: true,
    pin: true,
    preview: true,
    copy: true,
    delete: true,
  },
  keybindings: {
    hide: "Escape",
    new_note: "Ctrl+N",
    search: "Ctrl+K",
    preview: "Ctrl+M",
    toggle_sidebar: "Ctrl+\\",
    tab_notes: "Ctrl+1",
    tab_shortcuts: "Ctrl+2",
    tab_bridge: "Ctrl+3",
  },
};

const KEYBINDING_LABELS = [
  ["hide", "Ocultar ventana"],
  ["new_note", "Nueva nota"],
  ["search", "Enfocar buscador"],
  ["preview", "Alternar vista previa"],
  ["toggle_sidebar", "Mostrar/ocultar lista lateral"],
  ["tab_notes", "Ir a pestaña Notas"],
  ["tab_shortcuts", "Ir a pestaña Rutas"],
  ["tab_bridge", "Ir a pestaña Puente"],
];

const HOTKEY_LABELS = {
  "rctrl+rshift": "Ctrl Der + Shift Der",
  "alt+space": "Alt + Espacio",
  "ctrl+alt+n": "Ctrl + Alt + N",
  "ctrl+shift+space": "Ctrl + Shift + Espacio",
  disabled: "Solo bandeja",
};

const state = {
  tab: "notes", // "notes" | "shortcuts" | "bridge"
  notes: [],
  tags: [],
  shortcuts: [],
  bridgeState: null,
  settings: JSON.parse(JSON.stringify(DEFAULT_SETTINGS)),
  draftKeybindings: {},
  activeNoteId: null,
  searchQuery: "",
  shortcutQuery: "",
  activeTag: "",
  previewMode: false,
  saveTimer: null,
  pendingSaves: new Map(), // noteId -> { noteId, content }
  drainPromise: null,
  drafts: {}, // noteId -> unsaved draft text
  refreshSeq: 0,
  undoStacks: {}, // noteId -> string[]
  lastSnapshot: "",
  confirmResolve: null,
  eventsBound: false,
  initialized: false,
};

const el = {
  tabNotes: document.getElementById("tabNotes"),
  tabShortcuts: document.getElementById("tabShortcuts"),
  tabBridge: document.getElementById("tabBridge"),
  notesView: document.getElementById("notesView"),
  shortcutsView: document.getElementById("shortcutsView"),
  bridgeView: document.getElementById("bridgeView"),
  searchInput: document.getElementById("searchInput"),
  tagsBar: document.getElementById("tagsBar"),
  notesList: document.getElementById("notesList"),
  editor: document.getElementById("editor"),
  preview: document.getElementById("preview"),
  activeTags: document.getElementById("activeTags"),
  noteStats: document.getElementById("noteStats"),
  saveStatus: document.getElementById("saveStatus"),
  hotkeyPill: document.getElementById("hotkeyPill"),
  btnNew: document.getElementById("btnNew"),
  btnToggleSidebar: document.getElementById("btnToggleSidebar"),
  btnTheme: document.getElementById("btnTheme"),
  btnUndo: document.getElementById("btnUndo"),
  btnPin: document.getElementById("btnPin"),
  btnPreview: document.getElementById("btnPreview"),
  btnCopy: document.getElementById("btnCopy"),
  btnDelete: document.getElementById("btnDelete"),
  btnExport: document.getElementById("btnExport"),
  btnSettings: document.getElementById("btnSettings"),
  btnHide: document.getElementById("btnHide"),
  btnQuit: document.getElementById("btnQuit"),
  shortcutSearch: document.getElementById("shortcutSearch"),
  shortcutForm: document.getElementById("shortcutForm"),
  scName: document.getElementById("scName"),
  scKind: document.getElementById("scKind"),
  scTarget: document.getElementById("scTarget"),
  scCategory: document.getElementById("scCategory"),
  shortcutsList: document.getElementById("shortcutsList"),
  shortcutsStats: document.getElementById("shortcutsStats"),
  bridgeWifiStatus: document.getElementById("bridgeWifiStatus"),
  bridgeTgStatus: document.getElementById("bridgeTgStatus"),
  btnBridgeInbox: document.getElementById("btnBridgeInbox"),
  btnBridgeConfig: document.getElementById("btnBridgeConfig"),
  bridgeConfigPanel: document.getElementById("bridgeConfigPanel"),
  cfgHttpUrl: document.getElementById("cfgHttpUrl"),
  cfgHttpToken: document.getElementById("cfgHttpToken"),
  cfgHttpEnabled: document.getElementById("cfgHttpEnabled"),
  cfgHttpPort: document.getElementById("cfgHttpPort"),
  cfgAutoCopy: document.getElementById("cfgAutoCopy"),
  cfgTgToken: document.getElementById("cfgTgToken"),
  cfgTgUserId: document.getElementById("cfgTgUserId"),
  btnCopyUrl: document.getElementById("btnCopyUrl"),
  btnToggleUrl: document.getElementById("btnToggleUrl"),
  btnCopyToken: document.getElementById("btnCopyToken"),
  btnToggleToken: document.getElementById("btnToggleToken"),
  btnRegenToken: document.getElementById("btnRegenToken"),
  btnSaveBridgeCfg: document.getElementById("btnSaveBridgeCfg"),
  btnClearTg: document.getElementById("btnClearTg"),
  bridgeList: document.getElementById("bridgeList"),
  bridgeSendForm: document.getElementById("bridgeSendForm"),
  bridgeSendInput: document.getElementById("bridgeSendInput"),
  statusBar: document.getElementById("statusBar"),
  themeStylesheet: document.getElementById("themeStylesheet"),
  settingsModal: document.getElementById("settingsModal"),
  setThemeTemplate: document.getElementById("setThemeTemplate"),
  setDefaultTab: document.getElementById("setDefaultTab"),
  setTabShortcuts: document.getElementById("setTabShortcuts"),
  setTabBridge: document.getElementById("setTabBridge"),
  setStartSidebarHidden: document.getElementById("setStartSidebarHidden"),
  setShowStatusBar: document.getElementById("setShowStatusBar"),
  setAlwaysOnTop: document.getElementById("setAlwaysOnTop"),
  setBtnSidebar: document.getElementById("setBtnSidebar"),
  setBtnTheme: document.getElementById("setBtnTheme"),
  setBtnExport: document.getElementById("setBtnExport"),
  setBtnUndo: document.getElementById("setBtnUndo"),
  setBtnPin: document.getElementById("setBtnPin"),
  setBtnPreview: document.getElementById("setBtnPreview"),
  setBtnCopy: document.getElementById("setBtnCopy"),
  setBtnDelete: document.getElementById("setBtnDelete"),
  setGlobalHotkey: document.getElementById("setGlobalHotkey"),
  keybindingsGrid: document.getElementById("keybindingsGrid"),
  btnSettingsReset: document.getElementById("btnSettingsReset"),
  btnSettingsSave: document.getElementById("btnSettingsSave"),
  btnSettingsCancel: document.getElementById("btnSettingsCancel"),
  confirmModal: document.getElementById("confirmModal"),
  confirmTitle: document.getElementById("confirmTitle"),
  confirmMessage: document.getElementById("confirmMessage"),
  btnConfirmCancel: document.getElementById("btnConfirmCancel"),
  btnConfirmOk: document.getElementById("btnConfirmOk"),
  toast: document.getElementById("toast"),
};

let toastTimer = null;
function showToast(message) {
  el.toast.textContent = message;
  el.toast.classList.add("visible");
  clearTimeout(toastTimer);
  toastTimer = setTimeout(() => el.toast.classList.remove("visible"), 2400);
}

function setSaveStatus(text, kind = "") {
  el.saveStatus.textContent = text;
  el.saveStatus.className = `save-status ${kind}`.trim();
}

function reportError(prefix, err) {
  const msg = err && err.message ? err.message : String(err);
  setSaveStatus(`${prefix}: ${msg}`, "error");
  showToast(`${prefix}: ${msg}`);
}

function escapeHtml(str) {
  return String(str || "")
    .replace(/&/g, "&amp;")
    .replace(/</g, "&lt;")
    .replace(/>/g, "&gt;")
    .replace(/"/g, "&quot;");
}

function formatRelativeTime(isoString) {
  if (!isoString) return "";
  const date = new Date(isoString);
  const diffSec = Math.max(0, Math.floor((Date.now() - date.getTime()) / 1000));
  if (diffSec < 60) return "ahora";
  if (diffSec < 3600) return `hace ${Math.floor(diffSec / 60)}m`;
  if (diffSec < 86400) return `hace ${Math.floor(diffSec / 3600)}h`;
  return date.toLocaleDateString("es-CL", { day: "2-digit", month: "short" });
}

function getPreviewSnippet(content) {
  const lines = (content || "")
    .split("\n")
    .map((l) => l.trim())
    .filter(Boolean);
  return lines[1] || lines[0] || "Nota vacía";
}

function renderSimpleMarkdown(md) {
  const lines = (md || "").split("\n");
  const html = [];
  let inList = false;
  let inCodeBlock = false;
  let codeLines = [];

  const formatInline = (line) =>
    escapeHtml(line)
      .replace(/`([^`]+)`/g, "<code>$1</code>")
      .replace(/\*\*([^*]+)\*\*/g, "<strong>$1</strong>")
      .replace(/\*([^*]+)\*/g, "<em>$1</em>")
      .replace(/(^|\s)#([a-zA-Z0-9_\-áéíóúÁÉÍÓÚñÑ]+)/g, '$1<span class="tag-inline">#$2</span>');

  lines.forEach((rawLine, lineIdx) => {
    const trimmed = rawLine.trim();

    if (trimmed.startsWith("```")) {
      if (inList) {
        html.push("</ul>");
        inList = false;
      }
      if (!inCodeBlock) {
        inCodeBlock = true;
        codeLines = [];
      } else {
        html.push(`<pre><code>${escapeHtml(codeLines.join("\n"))}</code></pre>`);
        inCodeBlock = false;
        codeLines = [];
      }
      return;
    }

    if (inCodeBlock) {
      codeLines.push(rawLine);
      return;
    }

    const taskMatch = trimmed.match(/^-\s+\[([ xX])\]\s+(.*)$/);
    if (taskMatch) {
      if (!inList) {
        html.push("<ul>");
        inList = true;
      }
      const checked = taskMatch[1].toLowerCase() === "x";
      html.push(
        `<li class="task-item"><input type="checkbox" data-line="${lineIdx}" ${
          checked ? "checked" : ""
        } /><span>${formatInline(taskMatch[2])}</span></li>`
      );
      return;
    }

    const bulletMatch = trimmed.match(/^[-*]\s+(.*)$/);
    if (bulletMatch) {
      if (!inList) {
        html.push("<ul>");
        inList = true;
      }
      html.push(`<li>${formatInline(bulletMatch[1])}</li>`);
      return;
    }

    if (inList) {
      html.push("</ul>");
      inList = false;
    }

    if (!trimmed) return;
    if (trimmed.startsWith("### ")) html.push(`<h3>${formatInline(trimmed.slice(4))}</h3>`);
    else if (trimmed.startsWith("## ")) html.push(`<h2>${formatInline(trimmed.slice(3))}</h2>`);
    else if (trimmed.startsWith("# ")) html.push(`<h1>${formatInline(trimmed.slice(2))}</h1>`);
    else html.push(`<p>${formatInline(trimmed)}</p>`);
  });

  if (inCodeBlock) {
    html.push(`<pre><code>${escapeHtml(codeLines.join("\n"))}</code></pre>`);
  }
  if (inList) html.push("</ul>");

  return html.join("\n") || '<p style="color: var(--text-muted)">Nota vacía</p>';
}

function switchTab(tab) {
  state.tab = tab;
  const isNotes = tab === "notes";
  const isShortcuts = tab === "shortcuts";
  const isBridge = tab === "bridge";

  el.tabNotes.classList.toggle("active", isNotes);
  el.tabShortcuts.classList.toggle("active", isShortcuts);
  el.tabBridge.classList.toggle("active", isBridge);
  el.notesView.classList.toggle("hidden", !isNotes);
  el.shortcutsView.classList.toggle("hidden", !isShortcuts);
  el.bridgeView.classList.toggle("hidden", !isBridge);

  if (isNotes) {
    if (!state.previewMode) el.editor.focus();
  } else if (isShortcuts) {
    el.shortcutSearch.focus();
    refreshShortcuts();
  } else if (isBridge) {
    refreshBridge();
  }
}

function showConfirm(title, message) {
  el.confirmTitle.textContent = title;
  el.confirmMessage.textContent = message;
  el.confirmModal.classList.remove("hidden");
  el.btnConfirmCancel.focus();
  return new Promise((resolve) => {
    state.confirmResolve = resolve;
  });
}

function closeConfirm(result) {
  el.confirmModal.classList.add("hidden");
  if (state.confirmResolve) {
    const fn = state.confirmResolve;
    state.confirmResolve = null;
    fn(result);
  }
}

function getUndoStack(noteId) {
  if (noteId === null || noteId === undefined) return [];
  if (!state.undoStacks[noteId]) state.undoStacks[noteId] = [];
  return state.undoStacks[noteId];
}

function updateUndoButton() {
  const stack = getUndoStack(state.activeNoteId);
  el.btnUndo.disabled = stack.length === 0;
}

function pushUndoSnapshot(noteId, previousContent) {
  if (noteId === null || noteId === undefined) return;
  const stack = getUndoStack(noteId);
  if (stack.length === 0 || stack[stack.length - 1] !== previousContent) {
    stack.push(previousContent);
    if (stack.length > 50) stack.shift();
  }
  updateUndoButton();
}

async function performUndo() {
  if (state.activeNoteId === null) return;
  const stack = getUndoStack(state.activeNoteId);
  if (!stack.length) {
    showToast("No hay cambios para deshacer");
    return;
  }
  const previous = stack.pop();
  el.editor.value = previous;
  state.lastSnapshot = previous;
  updateStats(previous);
  updateUndoButton();
  if (state.previewMode) {
    el.preview.innerHTML = renderSimpleMarkdown(previous);
  }
  clearTimeout(state.saveTimer);
  state.saveTimer = null;
  await saveActiveNoteNow();
  showToast("Cambio deshecho");
}

function getActiveNote() {
  return state.notes.find((n) => n.id === state.activeNoteId) || null;
}

function updateStats(text) {
  const words = (text || "").trim() ? (text || "").trim().split(/\s+/).length : 0;
  const chars = (text || "").length;
  el.noteStats.textContent = `${words} palabras · ${chars} caracteres`;
}

function renderTagsBar() {
  if (!state.tags.length) {
    el.tagsBar.innerHTML = "";
    return;
  }
  el.tagsBar.innerHTML = state.tags
    .map(
      (t) =>
        `<button class="tag-chip ${state.activeTag === t.name ? "active" : ""}" data-tag="${escapeHtml(
          t.name
        )}">#${escapeHtml(t.name)} (${t.count})</button>`
    )
    .join("");
}

function renderNotesList() {
  if (!state.notes.length) {
    el.notesList.innerHTML = `<div class="empty-state">No hay notas que coincidan.<br/>Pulsa <b>+</b> o <b>Ctrl+N</b> para crear una.</div>`;
    return;
  }

  el.notesList.innerHTML = state.notes
    .map((n) => {
      const isActive = n.id === state.activeNoteId;
      const tags = n.tags || [];
      return `
        <div class="note-item ${isActive ? "active" : ""}" data-id="${n.id}">
          <div class="note-item-header">
            <span class="note-item-title">${escapeHtml(n.title)}</span>
            ${n.pinned ? '<span class="note-pin" title="Fijada">★</span>' : ""}
          </div>
          <div class="note-item-preview">${escapeHtml(getPreviewSnippet(n.content))}</div>
          <div class="note-item-meta">
            <span>${tags.slice(0, 3).map((t) => `#${escapeHtml(t)}`).join(" ")}</span>
            <span>${formatRelativeTime(n.updated_at)}</span>
          </div>
        </div>
      `;
    })
    .join("");
}

function renderEditor() {
  const note = getActiveNote();
  if (!note) {
    el.editor.value = "";
    el.preview.innerHTML = "";
    el.activeTags.innerHTML = "";
    el.btnPin.classList.remove("active");
    el.btnPin.textContent = "Fijar";
    updateStats("");
    return;
  }

  const displayContent =
    Object.prototype.hasOwnProperty.call(state.drafts, note.id)
      ? state.drafts[note.id]
      : note.content;

  if (el.editor.value !== displayContent) {
    el.editor.value = displayContent;
  }
  state.lastSnapshot = displayContent;
  updateUndoButton();
  const tags = note.tags || [];
  el.activeTags.innerHTML = tags
    .map((t) => `<span class="editor-tag-pill">#${escapeHtml(t)}</span>`)
    .join("");
  el.btnPin.classList.toggle("active", Boolean(note.pinned));
  el.btnPin.textContent = note.pinned ? "Fijada" : "Fijar";
  updateStats(displayContent);

  if (state.previewMode) {
    el.preview.innerHTML = renderSimpleMarkdown(displayContent);
  }
}

function renderShortcuts() {
  el.shortcutsStats.textContent = `${state.shortcuts.length} accesos guardados`;
  if (!state.shortcuts.length) {
    el.shortcutsList.innerHTML = `<div class="empty-state">No hay rutas o comandos que coincidan. Agrega uno arriba.</div>`;
    return;
  }

  const kindLabel = { path: "Ruta", command: "Comando", url: "URL" };
  el.shortcutsList.innerHTML = state.shortcuts
    .map((s) => {
      const safeKind = Object.prototype.hasOwnProperty.call(kindLabel, s.kind) ? s.kind : "unknown";
      const label = kindLabel[safeKind] || "Desconocido";
      return `
      <div class="shortcut-card" data-id="${s.id}" title="Doble clic para abrir">
        <div class="shortcut-info">
          <div class="shortcut-title-row">
            <span class="shortcut-name">${escapeHtml(s.name)}</span>
            <span class="shortcut-badge kind-${safeKind}">${escapeHtml(label)}</span>
            <span class="shortcut-cat">#${escapeHtml(s.category || "general")}</span>
          </div>
          <div class="shortcut-target" title="${escapeHtml(s.target)}">${escapeHtml(s.target)}</div>
        </div>
        <div class="shortcut-actions">
          <button class="win98-btn bold" data-action="run" data-id="${s.id}">Abrir</button>
          <button class="win98-btn" data-action="copy" data-target="${escapeHtml(s.target)}">Copiar</button>
          <button class="win98-btn" data-action="delete" data-id="${s.id}">Borrar</button>
        </div>
      </div>
    `;
    })
    .join("");
}

function setPreviewMode(enabled) {
  state.previewMode = enabled;
  el.btnPreview.classList.toggle("active", enabled);
  el.editor.classList.toggle("hidden", enabled);
  el.preview.classList.toggle("hidden", !enabled);
  if (enabled) {
    el.preview.innerHTML = renderSimpleMarkdown(el.editor.value);
  } else {
    el.editor.focus();
  }
}

async function refreshData(selectId = null) {
  if (!Bridge.isReady()) return;
  const seq = ++state.refreshSeq;
  try {
    const data = await Bridge.getState(state.searchQuery, state.activeTag);
    if (seq !== state.refreshSeq) return; // discard stale response
    state.notes = data.notes || [];
    state.tags = data.tags || [];
    state.shortcuts = data.shortcuts || [];

    if (selectId !== null) {
      state.activeNoteId = selectId;
    } else if (!state.notes.some((n) => n.id === state.activeNoteId)) {
      state.activeNoteId = state.notes.length ? state.notes[0].id : null;
    }

    renderTagsBar();
    renderNotesList();
    renderEditor();
    renderShortcuts();
  } catch (err) {
    reportError("Error cargando datos", err);
  }
}

async function refreshShortcuts() {
  if (!Bridge.isReady()) return;
  try {
    state.shortcuts = (await Bridge.listShortcuts(state.shortcutQuery)) || [];
    renderShortcuts();
  } catch (err) {
    reportError("Error cargando rutas", err);
  }
}

async function refreshBridge() {
  if (!Bridge.isReady()) return;
  try {
    state.bridgeState = await Bridge.getBridgeState();
    renderBridge();
  } catch (err) {
    reportError("Error cargando Puente", err);
  }
}

function renderBridge() {
  const bs = state.bridgeState;
  if (!bs) return;
  const st = bs.status || {};
  const cfg = bs.config || {};
  const items = bs.items || [];

  // Wi-Fi status pill (hide IP naturally from main view for privacy)
  if (st.http_running) {
    el.bridgeWifiStatus.textContent = "Wi-Fi: activo";
    el.bridgeWifiStatus.className = "bridge-pill ok";
  } else if (st.http_error) {
    el.bridgeWifiStatus.textContent = "Wi-Fi: error";
    el.bridgeWifiStatus.title = st.http_error;
    el.bridgeWifiStatus.className = "bridge-pill err";
  } else {
    el.bridgeWifiStatus.textContent = "Wi-Fi: apagado";
    el.bridgeWifiStatus.className = "bridge-pill";
  }

  // Telegram status pill
  if (st.telegram_configured && st.telegram_running && !st.telegram_error) {
    el.bridgeTgStatus.textContent = "Telegram: activo";
    el.bridgeTgStatus.className = "bridge-pill ok";
  } else if (st.telegram_error) {
    el.bridgeTgStatus.textContent = `Telegram: ${st.telegram_error}`;
    el.bridgeTgStatus.className = "bridge-pill err";
  } else {
    el.bridgeTgStatus.textContent = "Telegram: sin configurar";
    el.bridgeTgStatus.className = "bridge-pill";
  }

  // Config inputs (avoid overwriting user typing in Telegram token input)
  el.cfgHttpUrl.value = st.http_url || "";
  el.cfgHttpToken.value = cfg.http_token || "";
  el.cfgHttpEnabled.checked = Boolean(cfg.http_enabled);
  el.cfgHttpPort.value = cfg.port || 8765;
  el.cfgAutoCopy.checked = Boolean(cfg.auto_copy);
  if (document.activeElement !== el.cfgTgUserId) {
    el.cfgTgUserId.value = cfg.telegram_user_id ? String(cfg.telegram_user_id) : "";
  }
  el.cfgTgToken.placeholder = cfg.telegram_configured
    ? "Configurado (deja vacío para mantener el actual)"
    : "Pega el token de @BotFather";

  if (!items.length) {
    el.bridgeList.innerHTML = `<div class="empty-state">Aún no ha llegado nada del celular. Abre <b>Config</b> arriba para conectar Android (HTTP Shortcuts) o tu Bot de Telegram.</div>`;
    return;
  }

  const srcLabel = { wifi: "Wi-Fi", telegram: "Telegram", pc: "PC → Cel" };
  el.bridgeList.innerHTML = items
    .map((item) => {
      const badge = srcLabel[item.source] || item.source;
      const isFile = item.kind === "file";
      const actions = isFile
        ? `<button class="win98-btn bold" data-baction="open" data-id="${item.id}">Abrir</button>
           <button class="win98-btn" data-baction="inbox">Carpeta</button>
           <button class="win98-btn" data-baction="promote" data-id="${item.id}">+ Nota</button>
           <button class="win98-btn" data-baction="delete" data-id="${item.id}" title="Eliminar">×</button>`
        : `<button class="win98-btn bold" data-baction="copy" data-id="${item.id}">Copiar</button>
           <button class="win98-btn" data-baction="promote" data-id="${item.id}">+ Nota</button>
           <button class="win98-btn" data-baction="delete" data-id="${item.id}" title="Eliminar">×</button>`;
      return `
        <div class="bridge-item" data-id="${item.id}">
          <div class="bridge-item-main">
            <div class="bridge-item-meta">
              <span class="bridge-source-badge">${escapeHtml(badge)}</span>
              <span>${isFile ? "Archivo" : "Texto"}</span>
              <span>· ${formatRelativeTime(item.created_at)}</span>
            </div>
            <div class="bridge-item-body">${escapeHtml(item.content)}</div>
          </div>
          <div class="bridge-item-actions">${actions}</div>
        </div>
      `;
    })
    .join("");
}

async function createAndFocusNote() {
  if (!Bridge.isReady()) {
    showToast("Puente Go/Wails no disponible");
    return;
  }
  try {
    switchTab("notes");
    await flushPendingSave();
    const initialContent = state.activeTag ? `#${state.activeTag}\n` : "";
    const created = await Bridge.createNote(initialContent);
    state.searchQuery = "";
    el.searchInput.value = "";
    setPreviewMode(false);
    await refreshData(created.id);
    el.editor.focus();
    el.editor.setSelectionRange(el.editor.value.length, el.editor.value.length);
    setSaveStatus("Nueva nota", "saved");
  } catch (err) {
    reportError("Error creando nota", err);
  }
}

async function flushPendingSave() {
  if (state.saveTimer) {
    clearTimeout(state.saveTimer);
    state.saveTimer = null;
  }
  if (state.drainPromise) {
    return await state.drainPromise;
  }

  const run = (async () => {
    let allOk = true;
    const failedKeys = new Set();

    while (state.pendingSaves.size > 0) {
      let nextKey = null;
      let nextJob = null;
      for (const [k, job] of state.pendingSaves.entries()) {
        if (!failedKeys.has(k)) {
          nextKey = k;
          nextJob = job;
          break;
        }
      }
      if (!nextJob) break;

      state.pendingSaves.delete(nextKey);
      const ok = await saveNotePayload(nextJob.noteId, nextJob.content);
      if (!ok) {
        allOk = false;
        failedKeys.add(nextKey);
        if (!state.pendingSaves.has(nextKey)) {
          state.pendingSaves.set(nextKey, nextJob);
        }
      }
    }
    return allOk && state.pendingSaves.size === 0;
  })();

  state.drainPromise = run;
  try {
    return await run;
  } finally {
    if (state.drainPromise === run) state.drainPromise = null;
  }
}

async function saveNotePayload(noteId, content) {
  if (!Bridge.isReady()) return false;
  let persisted = false;
  let updatedNote = null;

  try {
    if (noteId === null) {
      if (!content.trim()) return true;
      const created = await Bridge.createNote(content);
      state.activeNoteId = created.id;
      delete state.drafts[created.id];
      persisted = true;
      setSaveStatus("Guardado", "saved");
      await refreshData(created.id);
      return true;
    }

    updatedNote = await Bridge.updateNote(noteId, content);
    if (!updatedNote) {
      return false;
    }
    persisted = true;
    if (state.drafts[noteId] === content) {
      delete state.drafts[noteId];
    }
    setSaveStatus("Guardado", "saved");
  } catch (err) {
    reportError("Error guardando", err);
    return false;
  }

  // Refresh lists separately so a read error never rolls back a successful SQLite write
  if (persisted && updatedNote) {
    try {
      const seq = ++state.refreshSeq;
      const data = await Bridge.getState(state.searchQuery, state.activeTag);
      if (seq === state.refreshSeq) {
        state.notes = data.notes || [];
        state.tags = data.tags || [];
        renderTagsBar();
        renderNotesList();
        if (state.activeNoteId === updatedNote.id) {
          el.activeTags.innerHTML = (updatedNote.tags || [])
            .map((t) => `<span class="editor-tag-pill">#${escapeHtml(t)}</span>`)
            .join("");
        }
      }
    } catch (err) {
      reportError("Error refrescando lista", err);
    }
  }
  return persisted;
}

async function saveActiveNoteNow() {
  const noteId = state.activeNoteId;
  const content = el.editor.value;
  if (noteId !== null) state.drafts[noteId] = content;
  const key = noteId === null ? "__new__" : noteId;
  state.pendingSaves.set(key, { noteId, content });
  return await flushPendingSave();
}

function scheduleSave() {
  const noteId = state.activeNoteId;
  const content = el.editor.value;
  if (noteId !== null) state.drafts[noteId] = content;
  const key = noteId === null ? "__new__" : noteId;
  state.pendingSaves.set(key, { noteId, content });
  setSaveStatus("Guardando...", "saving");
  clearTimeout(state.saveTimer);
  state.saveTimer = setTimeout(async () => {
    state.saveTimer = null;
    await flushPendingSave();
  }, 240);
}

function bindEvents() {
  if (state.eventsBound) return;
  state.eventsBound = true;

  el.tabNotes.addEventListener("click", () => switchTab("notes"));
  el.tabShortcuts.addEventListener("click", () => switchTab("shortcuts"));
  el.tabBridge.addEventListener("click", () => switchTab("bridge"));

  el.btnToggleSidebar.addEventListener("click", () => {
    el.notesView.classList.toggle("sidebar-collapsed");
  });

  const applyTheme = (theme) => {
    const isNight = theme === "night";
    document.body.classList.toggle("theme-night", isNight);
    updateThemeButtonLabel();
    try {
      localStorage.setItem("secondbrain-theme-98", theme);
    } catch (_) {}
  };
  try {
    applyTheme(localStorage.getItem("secondbrain-theme-98") === "night" ? "night" : "classic");
  } catch (_) {}
  el.btnTheme.addEventListener("click", () => {
    const next = document.body.classList.contains("theme-night") ? "classic" : "night";
    applyTheme(next);
  });

  el.editor.addEventListener("input", () => {
    if (state.activeNoteId !== null && state.lastSnapshot !== el.editor.value) {
      pushUndoSnapshot(state.activeNoteId, state.lastSnapshot);
      state.lastSnapshot = el.editor.value;
    }
    updateStats(el.editor.value);
    scheduleSave();
  });

  el.btnUndo.addEventListener("click", performUndo);
  el.btnConfirmCancel.addEventListener("click", () => closeConfirm(false));
  el.btnConfirmOk.addEventListener("click", () => closeConfirm(true));
  el.confirmModal.addEventListener("click", (e) => {
    if (e.target === el.confirmModal) closeConfirm(false);
  });

  el.searchInput.addEventListener("input", async () => {
    await flushPendingSave();
    state.searchQuery = el.searchInput.value;
    await refreshData();
  });

  el.tagsBar.addEventListener("click", async (e) => {
    const chip = e.target.closest(".tag-chip");
    if (!chip) return;
    await flushPendingSave();
    const tag = chip.dataset.tag;
    state.activeTag = state.activeTag === tag ? "" : tag;
    await refreshData();
  });

  el.notesList.addEventListener("click", async (e) => {
    const item = e.target.closest(".note-item");
    if (!item) return;
    await flushPendingSave();
    state.activeNoteId = Number(item.dataset.id);
    renderNotesList();
    renderEditor();
    if (!state.previewMode) el.editor.focus();
  });

  el.preview.addEventListener("change", (e) => {
    if (e.target.type !== "checkbox") return;
    const lineIdx = Number(e.target.dataset.line);
    const lines = el.editor.value.split("\n");
    if (lines[lineIdx] !== undefined) {
      lines[lineIdx] = e.target.checked
        ? lines[lineIdx].replace(/-\s+\[ \]/, "- [x]")
        : lines[lineIdx].replace(/-\s+\[[xX]\]/, "- [ ]");
      el.editor.value = lines.join("\n");
      scheduleSave();
    }
  });

  el.btnNew.addEventListener("click", createAndFocusNote);

  el.btnPin.addEventListener("click", async () => {
    if (state.activeNoteId === null || !Bridge.isReady()) return;
    try {
      await flushPendingSave();
      await Bridge.togglePin(state.activeNoteId);
      await refreshData(state.activeNoteId);
    } catch (err) {
      reportError("Error fijando", err);
    }
  });

  el.btnPreview.addEventListener("click", () => setPreviewMode(!state.previewMode));

  el.btnCopy.addEventListener("click", async () => {
    if (!el.editor.value) return;
    await navigator.clipboard.writeText(el.editor.value);
    showToast("Nota copiada al portapapeles");
  });

  el.btnDelete.addEventListener("click", async () => {
    if (state.activeNoteId === null || !Bridge.isReady()) return;
    const note = getActiveNote();
    const ok = await showConfirm(
      "Eliminar nota",
      `¿Seguro que quieres borrar "${note ? note.title : "esta nota"}"? Esta acción no se puede revertir.`
    );
    if (!ok) return;
    try {
      clearTimeout(state.saveTimer);
      state.saveTimer = null;
      const deletedId = state.activeNoteId;
      state.pendingSaves.delete(deletedId);
      if (state.drainPromise) {
        await state.drainPromise;
      }
      await Bridge.deleteNote(deletedId);
      state.pendingSaves.delete(deletedId);
      delete state.drafts[deletedId];
      delete state.undoStacks[deletedId];
      state.activeNoteId = null;
      await refreshData();
      showToast("Nota eliminada");
    } catch (err) {
      reportError("Error borrando", err);
    }
  });

  el.btnExport.addEventListener("click", async () => {
    if (!Bridge.isReady()) return;
    try {
      const saved = await flushPendingSave();
      if (!saved) {
        showToast("No se pudo guardar el borrador antes de exportar");
        return;
      }
      const res = await Bridge.exportMarkdown();
      showToast(`Exportadas ${res.count} notas a exports_md/`);
    } catch (err) {
      reportError("Error exportando", err);
    }
  });

  el.btnHide.addEventListener("click", async () => {
    await flushPendingSave();
    if (Bridge.isReady()) await Bridge.hideWindow();
  });

  el.btnQuit.addEventListener("click", async () => {
    const saved = await flushPendingSave();
    if (!saved) {
      const force = await showConfirm(
        "Cambios sin guardar",
        "No se pudo guardar el último borrador en SQLite. ¿Salir de todos modos?"
      );
      if (!force) return;
    }
    if (Bridge.isReady()) await Bridge.quitApp();
  });

  // --- Shortcuts tab events ---
  el.shortcutSearch.addEventListener("input", async () => {
    state.shortcutQuery = el.shortcutSearch.value;
    await refreshShortcuts();
  });

  el.shortcutForm.addEventListener("submit", async (e) => {
    e.preventDefault();
    if (!Bridge.isReady()) return;
    try {
      await Bridge.createShortcut(
        el.scName.value,
        el.scKind.value,
        el.scTarget.value,
        el.scCategory.value
      );
      el.scName.value = "";
      el.scTarget.value = "";
      el.scCategory.value = "";
      await refreshShortcuts();
      showToast("Ruta / comando guardado");
    } catch (err) {
      reportError("Error agregando ruta", err);
    }
  });

  el.shortcutsList.addEventListener("dblclick", async (e) => {
    if (e.target.closest("button")) return;
    const card = e.target.closest(".shortcut-card[data-id]");
    if (!card || !Bridge.isReady()) return;
    try {
      const msg = await Bridge.runShortcut(Number(card.dataset.id));
      showToast(msg || "Ejecutado");
    } catch (err) {
      reportError("Error ejecutando", err);
    }
  });

  el.shortcutsList.addEventListener("click", async (e) => {
    const btn = e.target.closest("button[data-action]");
    if (!btn) return;
    const action = btn.dataset.action;
    try {
      if (action === "run") {
        const msg = await Bridge.runShortcut(Number(btn.dataset.id));
        showToast(msg || "Ejecutado");
      } else if (action === "copy") {
        await navigator.clipboard.writeText(btn.dataset.target);
        showToast("Ruta/comando copiado");
      } else if (action === "delete") {
        const ok = await showConfirm(
          "Eliminar acceso",
          "¿Seguro que quieres borrar esta ruta o comando?"
        );
        if (!ok) return;
        await Bridge.deleteShortcut(Number(btn.dataset.id));
        await refreshShortcuts();
        showToast("Acceso eliminado");
      }
    } catch (err) {
      reportError("Error ejecutando", err);
    }
  });

  // --- Bridge tab events ---
  el.btnBridgeConfig.addEventListener("click", () => {
    const hidden = el.bridgeConfigPanel.classList.toggle("hidden");
    el.btnBridgeConfig.classList.toggle("active", !hidden);
    if (hidden) {
      el.cfgHttpUrl.type = "password";
      el.btnToggleUrl.textContent = "Ver";
      el.cfgHttpToken.type = "password";
      el.btnToggleToken.textContent = "Ver";
    }
  });

  el.btnToggleUrl.addEventListener("click", () => {
    const show = el.cfgHttpUrl.type === "password";
    el.cfgHttpUrl.type = show ? "text" : "password";
    el.btnToggleUrl.textContent = show ? "Ocultar" : "Ver";
  });

  el.btnToggleToken.addEventListener("click", () => {
    const show = el.cfgHttpToken.type === "password";
    el.cfgHttpToken.type = show ? "text" : "password";
    el.btnToggleToken.textContent = show ? "Ocultar" : "Ver";
  });

  el.btnBridgeInbox.addEventListener("click", async () => {
    if (!Bridge.isReady()) return;
    try {
      const msg = await Bridge.openBridgeInbox();
      showToast(msg || "Carpeta inbox abierta");
    } catch (err) {
      reportError("Error abriendo inbox", err);
    }
  });

  el.btnCopyUrl.addEventListener("click", async () => {
    try {
      await navigator.clipboard.writeText(el.cfgHttpUrl.value);
      showToast("URL copiada");
    } catch (_) {
      showToast("No se pudo copiar");
    }
  });

  el.btnCopyToken.addEventListener("click", async () => {
    try {
      await navigator.clipboard.writeText(el.cfgHttpToken.value);
      showToast("Token copiado");
    } catch (_) {
      showToast("No se pudo copiar");
    }
  });

  el.btnRegenToken.addEventListener("click", async () => {
    if (!Bridge.isReady()) return;
    const ok = await showConfirm(
      "Regenerar token",
      "Esto invalidará el token anterior en tu celular. ¿Continuar?"
    );
    if (!ok) return;
    try {
      const tok = await Bridge.regenerateBridgeToken();
      el.cfgHttpToken.value = tok;
      showToast("Nuevo token generado");
    } catch (err) {
      reportError("Error regenerando token", err);
    }
  });

  el.btnSaveBridgeCfg.addEventListener("click", async () => {
    if (!Bridge.isReady()) return;
    const port = parseInt(el.cfgHttpPort.value, 10) || 8765;
    const userIdRaw = el.cfgTgUserId.value.trim();
    const userId = userIdRaw ? parseInt(userIdRaw, 10) : 0;
    if (userIdRaw && Number.isNaN(userId)) {
      showToast("User ID de Telegram debe ser numérico");
      return;
    }
    try {
      state.bridgeState = await Bridge.saveBridgeConfig(
        el.cfgHttpEnabled.checked,
        port,
        el.cfgAutoCopy.checked,
        el.cfgTgToken.value.trim(),
        userId
      );
      el.cfgTgToken.value = "";
      renderBridge();
      showToast("Configuración guardada (cifrada con DPAPI)");
    } catch (err) {
      reportError("Error guardando config", err);
    }
  });

  el.btnClearTg.addEventListener("click", async () => {
    if (!Bridge.isReady()) return;
    const ok = await showConfirm(
      "Quitar Telegram",
      "¿Desconectar y borrar el token de Telegram de este equipo?"
    );
    if (!ok) return;
    try {
      const port = parseInt(el.cfgHttpPort.value, 10) || 8765;
      state.bridgeState = await Bridge.saveBridgeConfig(
        el.cfgHttpEnabled.checked,
        port,
        el.cfgAutoCopy.checked,
        "CLEAR",
        0
      );
      el.cfgTgToken.value = "";
      el.cfgTgUserId.value = "";
      renderBridge();
      showToast("Telegram desconectado");
    } catch (err) {
      reportError("Error quitando Telegram", err);
    }
  });

  el.bridgeSendForm.addEventListener("submit", async (e) => {
    e.preventDefault();
    if (!Bridge.isReady()) return;
    const text = el.bridgeSendInput.value.trim();
    if (!text) return;
    try {
      await Bridge.sendToPhone(text);
      el.bridgeSendInput.value = "";
      await refreshBridge();
      showToast("Enviado a tu Telegram");
    } catch (err) {
      reportError("No se pudo enviar", err);
    }
  });

  el.bridgeList.addEventListener("click", async (e) => {
    const btn = e.target.closest("button[data-baction]");
    if (!btn || !Bridge.isReady()) return;
    const action = btn.dataset.baction;
    const id = Number(btn.dataset.id);
    const item = (state.bridgeState?.items || []).find((x) => x.id === id);

    try {
      if (action === "copy" && item) {
        await navigator.clipboard.writeText(item.content);
        showToast("Copiado al portapapeles");
      } else if (action === "open") {
        const msg = await Bridge.openBridgeItemFile(id);
        showToast(msg || "Abierto");
      } else if (action === "inbox") {
        const msg = await Bridge.openBridgeInbox();
        showToast(msg || "Carpeta inbox abierta");
      } else if (action === "promote") {
        const note = await Bridge.promoteBridgeItemToNote(id);
        if (note) {
          await refreshData(note.id);
          showToast("Guardado en Notas");
        }
      } else if (action === "delete") {
        await Bridge.deleteBridgeItem(id);
        await refreshBridge();
      }
    } catch (err) {
      reportError("Error en Puente", err);
    }
  });

  // --- Settings Modal events ---
  el.btnSettings.addEventListener("click", () => openSettingsModal());
  el.btnSettingsCancel.addEventListener("click", () => closeSettingsModal());
  el.settingsModal.addEventListener("click", (e) => {
    if (e.target === el.settingsModal) closeSettingsModal();
  });
  el.setThemeTemplate.addEventListener("change", () => {
    applyTemplateStylesheet(el.setThemeTemplate.value);
  });

  el.keybindingsGrid.addEventListener("click", (e) => {
    const clearBtn = e.target.closest("button[data-kb-clear]");
    if (!clearBtn) return;
    const key = clearBtn.dataset.kbClear;
    state.draftKeybindings[key] = "";
    const input = el.keybindingsGrid.querySelector(`input[data-kb-key="${key}"]`);
    if (input) input.value = "";
  });

  el.keybindingsGrid.addEventListener("keydown", (e) => {
    const input = e.target.closest("input[data-kb-key]");
    if (!input) return;
    e.preventDefault();
    e.stopPropagation();
    const combo = formatKeyEvent(e);
    if (!combo) return;
    const key = input.dataset.kbKey;
    state.draftKeybindings[key] = combo;
    input.value = combo;
  });

  el.btnSettingsSave.addEventListener("click", async () => {
    const payload = collectSettingsFromModal();
    if (!Bridge.isReady()) {
      applySettings(payload);
      closeSettingsModal();
      return;
    }
    try {
      const saved = await Bridge.saveSettings(payload);
      applySettings(saved);
      closeSettingsModal();
      showToast("Ajustes guardados");
    } catch (err) {
      reportError("Error guardando ajustes", err);
    }
  });

  el.btnSettingsReset.addEventListener("click", async () => {
    const ok = await showConfirm(
      "Restaurar ajustes",
      "¿Volver todas las vistas, botones y atajos a los valores por defecto?"
    );
    if (!ok) return;
    try {
      const saved = Bridge.isReady()
        ? await Bridge.resetSettings()
        : JSON.parse(JSON.stringify(DEFAULT_SETTINGS));
      applySettings(saved);
      populateSettingsModal(saved);
      showToast("Ajustes restaurados");
    } catch (err) {
      reportError("Error restaurando ajustes", err);
    }
  });

  // Global keyboard shortcuts inside window (driven by user settings)
  window.addEventListener("keydown", async (e) => {
    if (!el.confirmModal.classList.contains("hidden")) {
      if (e.key === "Escape") {
        e.preventDefault();
        closeConfirm(false);
      } else if (e.key === "Enter") {
        e.preventDefault();
        closeConfirm(true);
      }
      return;
    }
    if (!el.settingsModal.classList.contains("hidden")) {
      if (e.key === "Escape" && !e.target.closest("input[data-kb-key]")) {
        e.preventDefault();
        closeSettingsModal();
      }
      return;
    }

    const kb = (state.settings && state.settings.keybindings) || DEFAULT_SETTINGS.keybindings;
    const tabs = (state.settings && state.settings.tabs) || DEFAULT_SETTINGS.tabs;

    if (matchesShortcut(e, kb.hide)) {
      e.preventDefault();
      await flushPendingSave();
      if (Bridge.isReady()) await Bridge.hideWindow();
      return;
    }
    if (matchesShortcut(e, kb.tab_notes)) {
      e.preventDefault();
      switchTab("notes");
      return;
    }
    if (tabs.shortcuts !== false && matchesShortcut(e, kb.tab_shortcuts)) {
      e.preventDefault();
      switchTab("shortcuts");
      return;
    }
    if (tabs.bridge !== false && matchesShortcut(e, kb.tab_bridge)) {
      e.preventDefault();
      switchTab("bridge");
      return;
    }
    if (matchesShortcut(e, kb.new_note)) {
      e.preventDefault();
      await createAndFocusNote();
      return;
    }
    if (matchesShortcut(e, kb.search)) {
      e.preventDefault();
      if (state.tab === "notes") {
        el.searchInput.focus();
        el.searchInput.select();
      } else if (state.tab === "shortcuts") {
        el.shortcutSearch.focus();
        el.shortcutSearch.select();
      }
      return;
    }
    if (matchesShortcut(e, kb.toggle_sidebar)) {
      e.preventDefault();
      el.notesView.classList.toggle("sidebar-collapsed");
      return;
    }
    if (state.tab === "notes" && matchesShortcut(e, kb.preview)) {
      e.preventDefault();
      setPreviewMode(!state.previewMode);
    }
  });
}

function normalizeKeyName(key) {
  if (!key) return "";
  if (key === " ") return "Space";
  if (key.length === 1) return key.toUpperCase();
  if (key === "Esc") return "Escape";
  return key;
}

function formatKeyEvent(e) {
  const k = e.key;
  if (k === "Control" || k === "Shift" || k === "Alt" || k === "Meta") return "";
  const parts = [];
  if (e.ctrlKey) parts.push("Ctrl");
  if (e.altKey) parts.push("Alt");
  if (e.shiftKey) parts.push("Shift");
  parts.push(normalizeKeyName(k));
  return parts.join("+");
}

function matchesShortcut(e, combo) {
  const raw = String(combo || "").trim();
  if (!raw) return false;
  const parts = raw.split("+").map((p) => p.trim()).filter(Boolean);
  if (!parts.length) return false;

  let wantCtrl = false;
  let wantAlt = false;
  let wantShift = false;
  let targetKey = "";

  for (const p of parts) {
    const low = p.toLowerCase();
    if (low === "ctrl" || low === "control") wantCtrl = true;
    else if (low === "alt") wantAlt = true;
    else if (low === "shift") wantShift = true;
    else targetKey = normalizeKeyName(p);
  }
  if (!targetKey) return false;
  return (
    Boolean(e.ctrlKey) === wantCtrl &&
    Boolean(e.altKey) === wantAlt &&
    Boolean(e.shiftKey) === wantShift &&
    normalizeKeyName(e.key).toLowerCase() === targetKey.toLowerCase()
  );
}

const ALLOWED_TEMPLATES = new Set(["win98", "win7", "win11", "terminal"]);

const THEME_TOGGLE_LABELS = {
  win98: { light: "Clásico 98", dark: "Nocturno" },
  win7: { light: "Claro 7", dark: "Nocturno" },
  win11: { light: "Claro 11", dark: "Nocturno" },
  terminal: { light: "Verde CRT", dark: "Ámbar CRT" },
};

let currentAppliedTemplate = "win98";

function updateThemeButtonLabel(tpl = currentAppliedTemplate) {
  if (!el.btnTheme) return;
  const labels = THEME_TOGGLE_LABELS[tpl] || THEME_TOGGLE_LABELS.win98;
  const isNight = document.body.classList.contains("theme-night");
  el.btnTheme.textContent = isNight ? labels.light : labels.dark;
}

function applyTemplateStylesheet(tpl) {
  const safe = ALLOWED_TEMPLATES.has(tpl) ? tpl : "win98";
  currentAppliedTemplate = safe;
  if (el.themeStylesheet) {
    const targetHref = `templates/${safe}/theme.css`;
    if (el.themeStylesheet.getAttribute("href") !== targetHref) {
      el.themeStylesheet.setAttribute("href", targetHref);
    }
  }
  updateThemeButtonLabel(safe);
}

function applySettings(rawSettings, isInitial = false) {
  const merged = {
    ...DEFAULT_SETTINGS,
    ...(rawSettings || {}),
    tabs: { ...DEFAULT_SETTINGS.tabs, ...((rawSettings && rawSettings.tabs) || {}) },
    buttons: { ...DEFAULT_SETTINGS.buttons, ...((rawSettings && rawSettings.buttons) || {}) },
    keybindings: {
      ...DEFAULT_SETTINGS.keybindings,
      ...((rawSettings && rawSettings.keybindings) || {}),
    },
  };
  state.settings = merged;
  applyTemplateStylesheet(merged.theme_template);

  // Tabs visibility
  el.tabShortcuts.classList.toggle("hidden", !merged.tabs.shortcuts);
  el.tabBridge.classList.toggle("hidden", !merged.tabs.bridge);
  if (state.tab === "shortcuts" && !merged.tabs.shortcuts) switchTab("notes");
  if (state.tab === "bridge" && !merged.tabs.bridge) switchTab("notes");

  // Buttons & statusbar visibility
  const btnMap = {
    sidebar: el.btnToggleSidebar,
    theme: el.btnTheme,
    export: el.btnExport,
    undo: el.btnUndo,
    pin: el.btnPin,
    preview: el.btnPreview,
    copy: el.btnCopy,
    delete: el.btnDelete,
  };
  for (const [key, node] of Object.entries(btnMap)) {
    if (node) node.classList.toggle("hidden", merged.buttons[key] === false);
  }
  if (el.statusBar) {
    el.statusBar.classList.toggle("hidden", merged.show_status_bar === false);
  }

  // Status bar hint reflects actual configured shortcuts
  const globalLabel = HOTKEY_LABELS[merged.global_hotkey] || "Ctrl Der + Shift Der";
  const hints = [globalLabel];
  if (merged.keybindings.hide) hints.push(`${merged.keybindings.hide} ocultar`);
  if (merged.keybindings.new_note) hints.push(`${merged.keybindings.new_note} nueva`);
  el.hotkeyPill.textContent = hints.join(" · ");

  if (isInitial) {
    el.notesView.classList.toggle("sidebar-collapsed", Boolean(merged.start_sidebar_hidden));
    const startTab =
      merged.default_tab === "shortcuts" && merged.tabs.shortcuts
        ? "shortcuts"
        : merged.default_tab === "bridge" && merged.tabs.bridge
        ? "bridge"
        : "notes";
    if (startTab !== "notes") switchTab(startTab);
  }
}

function populateSettingsModal(s) {
  el.setThemeTemplate.value = s.theme_template || "win98";
  el.setDefaultTab.value = s.default_tab || "notes";
  el.setTabShortcuts.checked = s.tabs.shortcuts !== false;
  el.setTabBridge.checked = s.tabs.bridge !== false;
  el.setStartSidebarHidden.checked = Boolean(s.start_sidebar_hidden);
  el.setShowStatusBar.checked = s.show_status_bar !== false;
  el.setAlwaysOnTop.checked = Boolean(s.always_on_top);

  el.setBtnSidebar.checked = s.buttons.sidebar !== false;
  el.setBtnTheme.checked = s.buttons.theme !== false;
  el.setBtnExport.checked = s.buttons.export !== false;
  el.setBtnUndo.checked = s.buttons.undo !== false;
  el.setBtnPin.checked = s.buttons.pin !== false;
  el.setBtnPreview.checked = s.buttons.preview !== false;
  el.setBtnCopy.checked = s.buttons.copy !== false;
  el.setBtnDelete.checked = s.buttons.delete !== false;

  el.setGlobalHotkey.value = s.global_hotkey || "rctrl+rshift";
  state.draftKeybindings = { ...(s.keybindings || {}) };

  el.keybindingsGrid.innerHTML = KEYBINDING_LABELS.map(([key, label]) => {
    const val = state.draftKeybindings[key] || "";
    return `
      <div class="kb-row">
        <span class="kb-label">${escapeHtml(label)}</span>
        <input type="text" class="kb-input" data-kb-key="${key}" value="${escapeHtml(val)}" placeholder="Desactivado" readonly />
        <button type="button" class="win98-btn" data-kb-clear="${key}">Quitar</button>
      </div>
    `;
  }).join("");
}

function collectSettingsFromModal() {
  return {
    global_hotkey: el.setGlobalHotkey.value,
    theme_template: el.setThemeTemplate.value,
    default_tab: el.setDefaultTab.value,
    always_on_top: el.setAlwaysOnTop.checked,
    start_sidebar_hidden: el.setStartSidebarHidden.checked,
    show_status_bar: el.setShowStatusBar.checked,
    tabs: {
      shortcuts: el.setTabShortcuts.checked,
      bridge: el.setTabBridge.checked,
    },
    buttons: {
      sidebar: el.setBtnSidebar.checked,
      theme: el.setBtnTheme.checked,
      export: el.setBtnExport.checked,
      undo: el.setBtnUndo.checked,
      pin: el.setBtnPin.checked,
      preview: el.setBtnPreview.checked,
      copy: el.setBtnCopy.checked,
      delete: el.setBtnDelete.checked,
    },
    keybindings: { ...state.draftKeybindings },
  };
}

function openSettingsModal() {
  populateSettingsModal(state.settings);
  el.settingsModal.classList.remove("hidden");
}

function closeSettingsModal() {
  el.settingsModal.classList.add("hidden");
  applyTemplateStylesheet(state.settings.theme_template);
}

async function waitForWails() {
  for (let i = 0; i < 80; i++) {
    if (Bridge.isReady()) return true;
    await new Promise((r) => setTimeout(r, 50));
  }
  return false;
}

async function init() {
  if (state.initialized) return;
  state.initialized = true;

  // Bind UI events immediately so buttons/tabs always react
  bindEvents();

  const ready = await waitForWails();
  if (!ready) {
    setSaveStatus("Sin conexión con Go/Wails", "error");
    return;
  }

  if (window.runtime && window.runtime.EventsOn) {
    window.runtime.EventsOn("quick-show", () => {
      if (state.tab === "notes" && !state.previewMode) {
        el.editor.focus();
      } else if (state.tab === "shortcuts") {
        el.shortcutSearch.focus();
      } else if (state.tab === "bridge") {
        el.bridgeSendInput.focus();
      }
    });
    window.runtime.EventsOn("bridge-updated", () => {
      refreshBridge();
      refreshData();
    });
  }

  try {
    const loadedSettings = await Bridge.getSettings();
    applySettings(loadedSettings, true);
  } catch (err) {
    applySettings(DEFAULT_SETTINGS, true);
    reportError("Ajustes", err);
  }

  await refreshData();
  if (state.tab === "notes") el.editor.focus();
}

if (document.readyState === "loading") {
  document.addEventListener("DOMContentLoaded", init);
} else {
  init();
}
