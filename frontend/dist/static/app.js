(() => {
  'use strict';

  function getAPI() {
    return window.go && window.go.app && window.go.app.App ? window.go.app.App : null;
  }

  const state = {
    section: 'notes',         // notes | graph | routes | bridge | settings
    notesMode: 'hub',         // hub | focus | stream
    editorOpen: false,
    activeNoteId: null,
    searchQuery: '',
    hubFilter: 'all',         // all | pinned | linked | untagged
    hubTag: null,
    hubSort: 'recent',        // recent | alpha | links
    hubDensity: 'grid',       // grid | compact
    hubPage: 1,
    hubPageSize: 12,
    streamLimit: 12,
    streamTag: null,
    streamScope: 'all',       // all | pinned | linked
    streamDate: 'all',        // all | today | 7d | 30d
    streamSort: 'newest',     // newest | oldest | alpha
    activeGraphTabId: 'general',
    graphSelectedId: null,
    routeTypeFilter: 'all',
    settingsTab: 'general',
    secretsVisible: false,
    cmdIndex: 0,

    notes: [],
    trashNotes: [],
    tags: [],
    shortcuts: [],
    bridge: null,
    meta: {},
    settings: {
      global_hotkey: 'rctrl+rshift',
      theme_template: 'grafito',
      default_tab: 'notes',
      notes_view_mode: 'hub',
      always_on_top: false,
      start_with_windows: true,
      show_status_bar: true,
      tabs: { graph: true, shortcuts: true, bridge: true, reader: true },
      buttons: { sidebar: true, theme: true, export: true, undo: true, pin: true, preview: true, copy: true, delete: true },
      keybindings: {},
      graph_tabs: [{ id: 'general', name: 'General', tags: [], built_in: true }],
      backup: { enabled: false, target_dir: '', schedule: 'daily', custom_hours: 6, include_db_copy: true },
      saved_docs: []
    },
    activeReadDoc: null,
    undoStack: new Map()
  };

  let currentRichNoteId = null;
  let saveTimer = null;
  let saveChain = Promise.resolve();

  // ---------- Helpers ----------
  function showToast(msg) {
    const el = document.getElementById('toast-msg');
    if (!el) return;
    el.textContent = msg;
    el.classList.remove('hidden');
    clearTimeout(showToast._t);
    showToast._t = setTimeout(() => el.classList.add('hidden'), 2400);
  }

  function escapeHtml(s) {
    return String(s || '').replace(/[&<>"']/g, c => ({ '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;', "'": '&#39;' }[c]));
  }

  function extractTags(text) {
    const m = String(text || '').match(/(?:^|[^a-zA-Z0-9_])#([a-zA-Z0-9_\-áéíóúñÁÉÍÓÚÑ]+)/g) || [];
    const set = new Set();
    m.forEach(raw => {
      const clean = raw.replace(/^[^#]*#/, '').toLowerCase();
      if (clean) set.add(clean);
    });
    return [...set];
  }

  function extractWikiLinks(text) {
    const res = [];
    const re = /\[\[([^\]]+)\]\]/g;
    let m;
    while ((m = re.exec(String(text || ''))) !== null) {
      const t = m[1].trim();
      if (t) res.push(t);
    }
    return [...new Set(res)];
  }

  function getConnectedNotes(note) {
    if (!note) return [];
    const links = extractWikiLinks(note.content).map(s => s.toLowerCase());
    const myTitle = (note.title || '').toLowerCase();
    return state.notes.filter(other => {
      if (other.id === note.id) return false;
      const otherLinks = extractWikiLinks(other.content).map(s => s.toLowerCase());
      return links.includes((other.title || '').toLowerCase()) || (myTitle && otherLinks.includes(myTitle));
    });
  }

  function formatRelativeTime(iso) {
    if (!iso) return 'Ahora';
    const d = new Date(iso);
    if (Number.isNaN(d.getTime())) return 'Reciente';
    const diffMin = Math.max(0, Math.floor((Date.now() - d.getTime()) / 60000));
    if (diffMin < 1) return 'Ahora';
    if (diffMin < 60) return `Hace ${diffMin} min`;
    const diffH = Math.floor(diffMin / 60);
    if (diffH < 24) return `Hace ${diffH} h`;
    const diffD = Math.floor(diffH / 24);
    if (diffD < 30) return `Hace ${diffD} d`;
    return d.toLocaleDateString('es-CL', { day: 'numeric', month: 'short' });
  }

  function getDayGroup(iso) {
    if (!iso) return 'HOY';
    const d = new Date(iso);
    if (Number.isNaN(d.getTime())) return 'RECIENTES';
    const now = new Date();
    const today = new Date(now.getFullYear(), now.getMonth(), now.getDate()).getTime();
    const that = new Date(d.getFullYear(), d.getMonth(), d.getDate()).getTime();
    const diffDays = Math.round((today - that) / 86400000);
    if (diffDays <= 0) return 'HOY';
    if (diffDays === 1) return 'AYER';
    if (diffDays <= 7) return 'ESTA SEMANA';
    return d.toLocaleDateString('es-CL', { month: 'long', year: 'numeric' }).toUpperCase();
  }

  function splitTitleAndBody(content) {
    const lines = String(content || '').split('\n');
    let firstIdx = lines.findIndex(l => l.trim() !== '');
    if (firstIdx === -1) return { title: '', body: '' };
    const rawFirst = lines[firstIdx].trim();
    const title = rawFirst.replace(/^#+\s*/, '').trim();
    const rest = lines.slice(firstIdx + 1).join('\n').replace(/^\n+/, '');
    return { title, body: rest };
  }

  function plainPreview(content) {
    const { body } = splitTitleAndBody(content);
    const src = body || content || '';
    return src
      .replace(/```[\s\S]*?```/g, '')
      .replace(/(?:^|\s)#[a-zA-Z0-9_\-áéíóúñÁÉÍÓÚÑ]+/g, '')
      .replace(/\[\[([^\]]+)\]\]/g, '$1')
      .replace(/^- \[[ xX]\] /gm, '• ')
      .replace(/^#+\s*/gm, '')
      .trim()
      .split('\n')
      .filter(Boolean)
      .slice(0, 2)
      .join(' ');
  }

  function getAllTagsWithCount() {
    const map = new Map();
    state.notes.forEach(n => {
      const tags = (Array.isArray(n.tags) && n.tags.length) ? n.tags : extractTags(n.content);
      tags.forEach(t => map.set(t, (map.get(t) || 0) + 1));
    });
    return [...map.entries()].sort((a, b) => b[1] - a[1]);
  }

  // ---------- Theme & Settings Application ----------
  function applyTheme(templateName) {
    const link = document.getElementById('theme-stylesheet');
    if (link) {
      link.href = `themes/${templateName || 'grafito'}.css`;
    }
    requestAnimationFrame(() => {
      if (state.section === 'graph') drawGraph();
    });
  }

  function applySettingsToUI() {
    const s = state.settings;
    applyTheme(s.theme_template || 'grafito');

    const tabs = s.tabs || {};
    document.getElementById('rail-graph').classList.toggle('hidden', tabs.graph === false);
    document.getElementById('rail-routes').classList.toggle('hidden', tabs.shortcuts === false);
    document.getElementById('rail-bridge').classList.toggle('hidden', tabs.bridge === false);
    document.getElementById('rail-reader').classList.toggle('hidden', tabs.reader === false);
    document.getElementById('status-bar').classList.toggle('hidden', s.show_status_bar === false);

    const hkLabel = state.meta.hotkey || 'Ctrl Der + Shift Der';
    document.getElementById('status-hotkey').textContent = `${hkLabel} · Ctrl+K paleta`;
  }

  async function persistSettings(partial) {
    const api = getAPI();
    const merged = {
      ...state.settings,
      ...partial,
      tabs: { ...(state.settings.tabs || {}), ...(partial.tabs || {}) },
      buttons: { ...(state.settings.buttons || {}), ...(partial.buttons || {}) },
      keybindings: { ...(state.settings.keybindings || {}), ...(partial.keybindings || {}) },
      graph_tabs: partial.graph_tabs || state.settings.graph_tabs,
      backup: { ...(state.settings.backup || {}), ...(partial.backup || {}) },
      saved_docs: partial.saved_docs !== undefined ? partial.saved_docs : state.settings.saved_docs
    };
    state.settings = merged;
    applySettingsToUI();
    if (!api) return;
    try {
      const saved = await api.SaveSettings(merged);
      if (saved) state.settings = saved;
      const meta = await api.GetMeta();
      if (meta) state.meta = meta;
      applySettingsToUI();
    } catch (err) {
      showToast('Error al guardar ajustes');
    }
  }

  // ---------- Backend Data Sync ----------
  async function refreshState() {
    const api = getAPI();
    if (!api) return;
    try {
      const res = await api.GetState('', '');
      state.notes = Array.isArray(res.notes) ? res.notes : [];
      state.trashNotes = Array.isArray(res.trash_notes) ? res.trash_notes : [];
      state.tags = Array.isArray(res.tags) ? res.tags : [];
      state.shortcuts = Array.isArray(res.shortcuts) ? res.shortcuts : [];
      if (state.notes.length && !state.notes.some(n => n.id === state.activeNoteId)) {
        state.activeNoteId = state.notes[0].id;
      }
      renderAll();
    } catch (err) {
      showToast('Error cargando notas');
    }
  }

  async function refreshBridge() {
    const api = getAPI();
    if (!api) return;
    try {
      state.bridge = await api.GetBridgeState();
      if (state.section === 'bridge') renderBridge();
      if (state.section === 'settings' && state.settingsTab === 'bridge') renderSettings();
    } catch (_) {}
  }

  function queueSaveNote(noteId, content) {
    const api = getAPI();
    if (!api || !noteId) return;
    clearTimeout(saveTimer);
    saveTimer = setTimeout(() => {
      saveChain = saveChain.then(async () => {
        try {
          const updated = await api.UpdateNote(noteId, content);
          if (updated) {
            const idx = state.notes.findIndex(n => n.id === updated.id);
            if (idx !== -1) state.notes[idx] = updated;
            const updEl = document.getElementById('ed-updated');
            if (updEl && state.activeNoteId === updated.id) updEl.textContent = 'Guardado';
          }
        } catch (err) {
          showToast('Error al guardar nota');
        }
      });
    }, 260);
  }

  // ---------- Universal Confirmation Dialog (never delete on accidental click) ----------
  let pendingConfirmAction = null;
  function askConfirm({ title, message, confirmLabel, onConfirm }) {
    document.getElementById('del-dlg-title').textContent = title || '¿Confirmar acción?';
    document.getElementById('del-dlg-msg').textContent = message || '¿Seguro que deseas continuar?';
    document.getElementById('confirm-delete-btn').textContent = confirmLabel || 'Eliminar';
    pendingConfirmAction = onConfirm;
    document.getElementById('delete-dialog').showModal();
  }

  document.getElementById('confirm-delete-btn').onclick = async () => {
    const fn = pendingConfirmAction;
    pendingConfirmAction = null;
    document.getElementById('delete-dialog').close();
    if (typeof fn === 'function') {
      await fn();
    }
  };

  // ---------- Viewport-Clamped Popover Positioning (directly under trigger button) ----------
  function positionPopoverUnder(popEl, triggerEl) {
    if (!popEl || !triggerEl) return;
    const rect = triggerEl.getBoundingClientRect();
    const pad = 10;
    const popW = popEl.offsetWidth || 190;
    const popH = popEl.offsetHeight || 200;

    let left = rect.left;
    if (left + popW > window.innerWidth - pad) {
      left = Math.max(pad, rect.right - popW);
    }
    if (left < pad) left = pad;

    let top = rect.bottom + 6;
    if (top + popH > window.innerHeight - pad) {
      top = Math.max(pad, rect.top - popH - 6);
    }

    popEl.style.left = `${Math.round(left)}px`;
    popEl.style.top = `${Math.round(top)}px`;
  }

  function wirePopoverAnchor(popId, triggerId) {
    const pop = document.getElementById(popId);
    const trigger = document.getElementById(triggerId);
    if (!pop || !trigger) return;
    pop.addEventListener('toggle', (e) => {
      if (e.newState === 'open' || pop.matches(':popover-open')) {
        requestAnimationFrame(() => positionPopoverUnder(pop, trigger));
      }
    });
    window.addEventListener('resize', () => {
      if (pop.matches(':popover-open')) positionPopoverUnder(pop, trigger);
    });
  }
  wirePopoverAnchor('tag-popover', 'btn-tag-popover');
  wirePopoverAnchor('sort-popover', 'btn-sort-popover');
  wirePopoverAnchor('template-popover', 'btn-template-popover');

  // ---------- Mandatory Light-Dismiss Fallback (Modern Web Guidance) ----------
  document.querySelectorAll('dialog[closedby="any"]').forEach(dlg => {
    if (!('closedBy' in HTMLDialogElement.prototype)) {
      dlg.addEventListener('click', (event) => {
        if (event.target !== dlg) return;
        const r = dlg.getBoundingClientRect();
        const inside = r.top <= event.clientY && event.clientY <= r.bottom && r.left <= event.clientX && event.clientX <= r.right;
        if (!inside) dlg.close();
      });
    }
  });

  // ---------- Contextual Header & Navigation ----------
  const views = {
    hub: document.getElementById('view-hub'),
    stream: document.getElementById('view-stream'),
    editor: document.getElementById('view-editor'),
    graph: document.getElementById('view-graph'),
    routes: document.getElementById('view-routes'),
    bridge: document.getElementById('view-bridge'),
    reader: document.getElementById('view-reader'),
    settings: document.getElementById('view-settings')
  };
  const searchInput = document.getElementById('global-search-input');
  const searchClear = document.getElementById('global-search-clear');

  function updateContextualHeader() {
    const titleEl = document.getElementById('header-title');
    const countEl = document.getElementById('header-count');
    const switcher = document.getElementById('notes-mode-switcher');
    const actionBtn = document.getElementById('btn-primary-action');
    const tplBtn = document.getElementById('btn-template-popover');
    const actionLabel = document.getElementById('primary-action-label');

    switcher.classList.toggle('hidden', state.section !== 'notes');
    actionBtn.classList.remove('hidden');
    if (tplBtn) tplBtn.classList.toggle('hidden', state.section !== 'notes');

    if (state.section === 'notes') {
      titleEl.textContent = state.notesMode === 'hub' ? 'Notas' : state.notesMode === 'focus' ? 'Foco' : 'Flujo';
      countEl.textContent = state.notes.length;
      countEl.classList.remove('hidden');
      searchInput.placeholder = 'Buscar notas, #tags o [[enlaces]]...';
      actionLabel.textContent = '+ Nueva nota';
    } else if (state.section === 'graph') {
      const gtabs = state.settings.graph_tabs || [{ id: 'general', name: 'General', tags: [] }];
      const gtab = gtabs.find(t => t.id === state.activeGraphTabId) || gtabs[0];
      titleEl.textContent = `Mapa · ${gtab.name}`;
      countEl.classList.add('hidden');
      searchInput.placeholder = `Filtrar nodos en "${gtab.name}"...`;
      actionLabel.textContent = '+ Nuevo grafo';
    } else if (state.section === 'routes') {
      titleEl.textContent = 'Rutas y Comandos';
      countEl.textContent = state.shortcuts.length;
      countEl.classList.remove('hidden');
      searchInput.placeholder = 'Buscar carpetas, comandos o URLs...';
      actionLabel.textContent = '+ Nueva ruta';
    } else if (state.section === 'bridge') {
      const items = (state.bridge && Array.isArray(state.bridge.items)) ? state.bridge.items : [];
      titleEl.textContent = 'Puente móvil';
      countEl.textContent = items.length;
      countEl.classList.remove('hidden');
      searchInput.placeholder = 'Buscar mensajes del celular...';
      actionLabel.textContent = 'Configurar';
    } else if (state.section === 'reader') {
      const docs = Array.isArray(state.settings.saved_docs) ? state.settings.saved_docs : [];
      titleEl.textContent = 'Lector .md';
      countEl.textContent = docs.length;
      countEl.classList.remove('hidden');
      searchInput.placeholder = 'Filtrar documentos guardados...';
      actionLabel.textContent = '+ Abrir archivo';
    } else {
      titleEl.textContent = 'Ajustes';
      countEl.classList.add('hidden');
      searchInput.placeholder = 'Ajustes del sistema...';
      actionBtn.classList.add('hidden');
    }
  }

  function renderAll() {
    document.querySelectorAll('.rail-btn').forEach(b => {
      b.dataset.active = (b.id === `rail-${state.section}`) ? 'true' : 'false';
    });
    Object.values(views).forEach(v => v.classList.add('hidden'));
    document.querySelectorAll('#notes-mode-switcher .seg-btn').forEach(b => {
      b.dataset.active = (b.dataset.mode === state.notesMode) ? 'true' : 'false';
    });

    updateContextualHeader();
    const statusLeft = document.getElementById('status-left');

    if (state.section === 'notes') {
      if (state.notesMode === 'focus') {
        views.editor.classList.remove('hidden');
        document.getElementById('btn-back-hub').classList.add('hidden');
        document.getElementById('focus-nav').classList.remove('hidden');
        renderEditor(false);
        const idx = Math.max(0, state.notes.findIndex(n => n.id === state.activeNoteId)) + 1;
        statusLeft.textContent = state.notes.length ? `Nota ${idx} de ${state.notes.length} · Edición directa` : 'Sin notas aún';
      } else if (state.editorOpen) {
        views.editor.classList.remove('hidden');
        document.getElementById('btn-back-hub').classList.remove('hidden');
        document.getElementById('focus-nav').classList.add('hidden');
        renderEditor(false);
        statusLeft.textContent = 'Edición directa · Esc para volver';
      } else if (state.notesMode === 'hub') {
        views.hub.classList.remove('hidden');
        renderHub();
        statusLeft.textContent = `${state.notes.length} notas · Hub`;
      } else {
        views.stream.classList.remove('hidden');
        renderStream();
        statusLeft.textContent = `${state.notes.length} notas · Flujo`;
      }
    } else if (state.section === 'graph') {
      views.graph.classList.remove('hidden');
      renderGraphTabs();
      requestAnimationFrame(() => { resizeGraph(); drawGraph(); renderGraphPreview(); });
      statusLeft.textContent = 'Arrastra nodos o crea pestañas de grafo por proyecto';
    } else if (state.section === 'routes') {
      views.routes.classList.remove('hidden');
      renderRoutes();
      statusLeft.textContent = `${state.shortcuts.length} accesos · Doble clic para abrir`;
    } else if (state.section === 'bridge') {
      views.bridge.classList.remove('hidden');
      renderBridge();
      statusLeft.textContent = 'Puente PC ↔ Celular';
    } else if (state.section === 'reader') {
      views.reader.classList.remove('hidden');
      renderReader();
      statusLeft.textContent = state.activeReadDoc ? `Solo lectura · ${state.activeReadDoc.name}` : 'Lector Markdown solo lectura';
    } else {
      views.settings.classList.remove('hidden');
      renderSettings();
      statusLeft.textContent = 'Ajustes guardados en %APPDATA%\\Velt';
    }
  }

  // ---------- HUB (Paginated for 100+ notes + 30-day Trash) ----------
  function trashDaysLeft(deletedAt) {
    const d = new Date(deletedAt || 0);
    if (Number.isNaN(d.getTime())) return 30;
    const elapsedDays = Math.floor((Date.now() - d.getTime()) / 86400000);
    return Math.max(1, 30 - elapsedDays);
  }

  function renderHub() {
    document.querySelectorAll('[data-hub-filter]').forEach(b => b.dataset.active = (b.dataset.hubFilter === state.hubFilter) ? 'true' : 'false');
    const trashCount = state.trashNotes.length;
    const trashLabelEl = document.getElementById('hub-trash-tab-label');
    if (trashLabelEl) trashLabelEl.textContent = trashCount > 0 ? `Papelera (${trashCount})` : 'Papelera';
    document.getElementById('btn-empty-trash').classList.toggle('hidden', state.hubFilter !== 'trash' || trashCount === 0);

    document.getElementById('btn-hub-grid').dataset.active = state.hubDensity === 'grid' ? 'true' : 'false';
    document.getElementById('btn-hub-compact').dataset.active = state.hubDensity === 'compact' ? 'true' : 'false';
    document.getElementById('tag-filter-label').textContent = state.hubTag ? `#${state.hubTag}` : '# Etiquetas';
    document.getElementById('sort-filter-label').textContent = state.hubSort === 'recent' ? 'Recientes' : state.hubSort === 'alpha' ? 'A–Z' : 'Conexiones';
    document.getElementById('btn-clear-filters').classList.toggle('hidden', state.hubFilter === 'all' && !state.hubTag && !state.searchQuery);

    const tagPop = document.getElementById('tag-popover');
    tagPop.innerHTML = `<button data-pick-tag="" class="pop-item" data-active="${!state.hubTag}"><span>Todas las etiquetas</span></button>` +
      getAllTagsWithCount().map(([t, c]) => `<button data-pick-tag="${escapeHtml(t)}" class="pop-item" data-active="${state.hubTag === t}"><span>#${escapeHtml(t)}</span><span style="color:var(--muted)">${c}</span></button>`).join('');

    const q = state.searchQuery.trim().toLowerCase();
    const container = document.getElementById('hub-cards');

    if (state.hubFilter === 'trash') {
      let trashList = [...state.trashNotes];
      if (q) trashList = trashList.filter(n => (n.title || '').toLowerCase().includes(q) || (n.content || '').toLowerCase().includes(q));
      document.getElementById('hub-showing').textContent = `${trashList.length} nota(s) en la papelera (se eliminan automáticamente tras 30 días)`;
      document.getElementById('hub-pagination').classList.add('hidden');
      if (!trashList.length) {
        container.className = '';
        container.innerHTML = `<div class="empty-state">La papelera está vacía. Las notas borradas se conservan aquí 30 días antes de eliminarse definitivamente.</div>`;
        return;
      }
      container.className = 'cards-grid';
      container.innerHTML = trashList.map(n => `
        <article class="note-card" style="cursor:default">
          <div>
            <div class="note-card-head">
              <h3 class="note-card-title">${escapeHtml(n.title || 'Sin título')}</h3>
              <span class="header-badge">${trashDaysLeft(n.deleted_at)} d</span>
            </div>
            <p class="note-card-preview">${escapeHtml(plainPreview(n.content) || 'Sin contenido adicional')}</p>
          </div>
          <div class="note-card-foot">
            <button data-restore-note="${n.id}" class="btn-secondary" style="height:26px">Restaurar</button>
            <button data-perm-del-note="${n.id}" class="btn-ghost" style="color:var(--danger);height:26px">Borrar definitivo</button>
          </div>
        </article>`).join('');
      return;
    }

    let list = [...state.notes];
    if (q) list = list.filter(n => (n.title || '').toLowerCase().includes(q) || (n.content || '').toLowerCase().includes(q));
    if (state.hubFilter === 'pinned') list = list.filter(n => n.pinned);
    if (state.hubFilter === 'linked') list = list.filter(n => getConnectedNotes(n).length > 0);
    if (state.hubFilter === 'untagged') list = list.filter(n => extractTags(n.content).length === 0);
    if (state.hubTag) list = list.filter(n => extractTags(n.content).includes(state.hubTag));

    list.sort((a, b) => {
      if (a.pinned !== b.pinned) return a.pinned ? -1 : 1;
      if (state.hubSort === 'alpha') return (a.title || '').localeCompare(b.title || '');
      if (state.hubSort === 'links') return getConnectedNotes(b).length - getConnectedNotes(a).length;
      return new Date(b.updated_at || 0).getTime() - new Date(a.updated_at || 0).getTime();
    });

    const total = list.length;
    const totalPages = Math.max(1, Math.ceil(total / state.hubPageSize));
    if (state.hubPage > totalPages) state.hubPage = totalPages;
    const start = (state.hubPage - 1) * state.hubPageSize;
    const pageItems = list.slice(start, start + state.hubPageSize);

    document.getElementById('hub-showing').textContent = total > state.hubPageSize
      ? `Mostrando ${start + 1}–${start + pageItems.length} de ${total} notas`
      : `Mostrando ${total} de ${state.notes.length} notas`;

    document.getElementById('hub-pagination').classList.toggle('hidden', totalPages <= 1);
    document.getElementById('hub-page-info').textContent = `Página ${state.hubPage} de ${totalPages}`;
    document.getElementById('hub-prev-page').disabled = state.hubPage <= 1;
    document.getElementById('hub-next-page').disabled = state.hubPage >= totalPages;

    if (!pageItems.length) {
      container.className = '';
      container.innerHTML = `<div class="empty-state">No hay notas para mostrar con este filtro.</div>`;
      return;
    }

    if (state.hubDensity === 'compact') {
      container.className = 'compact-list';
      container.innerHTML = pageItems.map(n => {
        const tags = extractTags(n.content).slice(0, 3);
        return `<div data-open-note="${n.id}" class="compact-row">
          <div style="display:flex;align-items:center;gap:8px;min-width:0">
            ${n.pinned ? '<span style="color:var(--accent)">★</span>' : ''}
            <span style="font-weight:500;white-space:nowrap;overflow:hidden;text-overflow:ellipsis">${escapeHtml(n.title || 'Sin título')}</span>
          </div>
          <div style="display:flex;align-items:center;gap:8px;font-size:12px;flex-shrink:0">
            ${tags.map(t => `<span class="tag-inline">#${escapeHtml(t)}</span>`).join('')}
            <span style="color:var(--muted)">${formatRelativeTime(n.updated_at)}</span>
          </div>
        </div>`;
      }).join('');
    } else {
      container.className = 'cards-grid';
      container.innerHTML = pageItems.map(n => {
        const tags = extractTags(n.content).slice(0, 3);
        const lc = getConnectedNotes(n).length;
        return `<article data-open-note="${n.id}" class="note-card">
          <div>
            <div class="note-card-head">
              <h3 class="note-card-title">${escapeHtml(n.title || 'Sin título')}</h3>
              ${n.pinned ? '<span style="color:var(--accent);font-size:12px">★</span>' : ''}
            </div>
            <p class="note-card-preview">${escapeHtml(plainPreview(n.content) || 'Sin contenido adicional')}</p>
          </div>
          <div class="note-card-foot">
            <div style="display:flex;flex-wrap:wrap;gap:6px;min-width:0">${tags.map(t => `<span class="tag-inline">#${escapeHtml(t)}</span>`).join('')}</div>
            <span style="flex-shrink:0">${lc > 0 ? `🔗 ${lc} · ` : ''}${formatRelativeTime(n.updated_at)}</span>
          </div>
        </article>`;
      }).join('');
    }
  }

  // ---------- STREAM (with Date, Scope, Sort, Tag & Search filters) ----------
  function matchesDateRange(iso, range) {
    if (range === 'all') return true;
    const d = new Date(iso || 0);
    if (Number.isNaN(d.getTime())) return false;
    const now = Date.now();
    const diffMs = now - d.getTime();
    if (range === 'today') {
      const todayStart = new Date();
      todayStart.setHours(0, 0, 0, 0);
      return d.getTime() >= todayStart.getTime();
    }
    if (range === '7d') return diffMs <= 7 * 86400000;
    if (range === '30d') return diffMs <= 30 * 86400000;
    return true;
  }

  function renderStream() {
    document.querySelectorAll('.stream-scope-btn').forEach(b => {
      b.dataset.active = (b.dataset.streamScope === state.streamScope) ? 'true' : 'false';
    });
    document.getElementById('stream-date-filter').value = state.streamDate;
    document.getElementById('stream-sort-filter').value = state.streamSort;

    const hasStreamFilters = state.streamScope !== 'all' || state.streamDate !== 'all' || state.streamSort !== 'newest' || !!state.streamTag || !!state.searchQuery;
    document.getElementById('stream-clear-filters').classList.toggle('hidden', !hasStreamFilters);

    const tagBar = document.getElementById('stream-tag-bar');
    tagBar.innerHTML = `<button data-stream-tag="" class="chip-btn" data-active="${!state.streamTag}">Todo</button>` +
      getAllTagsWithCount().slice(0, 12).map(([t, c]) => `<button data-stream-tag="${escapeHtml(t)}" class="chip-btn" data-active="${state.streamTag === t}">#${escapeHtml(t)} (${c})</button>`).join('');

    const q = state.searchQuery.trim().toLowerCase();
    let list = [...state.notes];
    if (q) list = list.filter(n => (n.title || '').toLowerCase().includes(q) || (n.content || '').toLowerCase().includes(q));
    if (state.streamScope === 'pinned') list = list.filter(n => n.pinned);
    if (state.streamScope === 'linked') list = list.filter(n => getConnectedNotes(n).length > 0);
    if (state.streamDate !== 'all') list = list.filter(n => matchesDateRange(n.updated_at, state.streamDate));
    if (state.streamTag) list = list.filter(n => extractTags(n.content).includes(state.streamTag));

    list.sort((a, b) => {
      if (state.streamSort === 'alpha') return (a.title || '').localeCompare(b.title || '');
      if (state.streamSort === 'oldest') return new Date(a.updated_at || 0).getTime() - new Date(b.updated_at || 0).getTime();
      return new Date(b.updated_at || 0).getTime() - new Date(a.updated_at || 0).getTime();
    });

    const visible = list.slice(0, state.streamLimit);
    document.getElementById('stream-showing').textContent = `Mostrando ${visible.length} de ${list.length} notas`;
    document.getElementById('stream-more-wrap').classList.toggle('hidden', visible.length >= list.length);
    document.getElementById('stream-load-more').textContent = `Cargar más (${visible.length} de ${list.length})`;

    const groups = new Map();
    visible.forEach(n => {
      const g = state.streamSort === 'alpha' ? 'ORDEN ALFABÉTICO' : getDayGroup(n.updated_at);
      if (!groups.has(g)) groups.set(g, []);
      groups.get(g).push(n);
    });

    const feed = document.getElementById('stream-feed');
    if (!visible.length) {
      feed.innerHTML = `<div class="empty-state">No hay notas en el flujo con esos filtros.</div>`;
      return;
    }
    feed.innerHTML = [...groups.entries()].map(([day, items]) => `
      <div style="margin-bottom:20px">
        <div class="stream-day-title">${day}</div>
        ${items.map(n => `
          <article class="stream-card">
            <div style="display:flex;justify-content:space-between;align-items:center;gap:10px;margin-bottom:8px">
              <div style="display:flex;align-items:center;gap:8px;min-width:0">
                <span class="mono" style="color:var(--muted)">${formatRelativeTime(n.updated_at)}</span>
                ${n.pinned ? '<span style="color:var(--accent)">★</span>' : ''}
                <strong style="white-space:nowrap;overflow:hidden;text-overflow:ellipsis">${escapeHtml(n.title || 'Sin título')}</strong>
              </div>
              <button data-open-note="${n.id}" class="btn-secondary" style="height:26px">Editar ↗</button>
            </div>
            <p style="margin:0;font-size:13px;line-height:1.55;color:var(--muted)">${escapeHtml(plainPreview(n.content) || 'Sin contenido')}</p>
          </article>`).join('')}
      </div>`).join('');
  }

  // ---------- DIRECT ALWAYS-EDITABLE RICH EDITOR ----------
  function markdownBodyToHtml(bodyText) {
    const lines = String(bodyText || '').split('\n');
    let html = '', inCode = false, codeBuf = [];
    for (const raw of lines) {
      if (raw.trim().startsWith('```')) {
        if (!inCode) { inCode = true; codeBuf = []; }
        else { inCode = false; html += `<pre>${escapeHtml(codeBuf.join('\n'))}</pre>`; }
        continue;
      }
      if (inCode) { codeBuf.push(raw); continue; }
      if (/^#{1,3}\s+/.test(raw)) {
        html += `<h2>${escapeHtml(raw.replace(/^#{1,3}\s+/, ''))}</h2>`;
        continue;
      }
      const cb = raw.match(/^- \[([ xX])\] (.*)$/);
      if (cb) {
        const checked = cb[1].toLowerCase() === 'x';
        html += `<div class="todo-row ${checked ? 'done' : ''}"><input type="checkbox" contenteditable="false" ${checked ? 'checked' : ''} /><span class="todo-text">${escapeHtml(cb[2])}</span></div>`;
        continue;
      }
      if (!raw.trim()) continue;
      if (/^(#[a-zA-Z0-9_\-áéíóúñÁÉÍÓÚÑ]+\s*)+$/.test(raw.trim())) continue;
      html += `<p>${escapeHtml(raw)}</p>`;
    }
    return html;
  }

  function editableHtmlToMarkdownBody(el, existingTags) {
    const blocks = [];
    el.childNodes.forEach(node => {
      if (node.nodeType === Node.TEXT_NODE) {
        const t = node.textContent.trim();
        if (t) blocks.push(t);
        return;
      }
      if (node.nodeType !== Node.ELEMENT_NODE) return;
      const tag = node.tagName.toLowerCase();
      if (tag === 'h2' || tag === 'h1' || tag === 'h3') {
        const t = node.textContent.trim();
        if (t) blocks.push(`## ${t}`);
      } else if (tag === 'pre') {
        blocks.push('```\n' + node.textContent.replace(/\n$/, '') + '\n```');
      } else if (node.classList.contains('todo-row')) {
        const cb = node.querySelector('input[type="checkbox"]');
        const txt = (node.querySelector('.todo-text') ? node.querySelector('.todo-text').textContent : node.textContent).trim();
        blocks.push(`- [${cb && cb.checked ? 'x' : ' '}] ${txt}`);
      } else if (tag === 'ul') {
        node.querySelectorAll('li').forEach(li => {
          const t = li.textContent.trim();
          if (t) blocks.push(`- ${t}`);
        });
      } else {
        const t = node.textContent.trim();
        if (t) blocks.push(t);
      }
    });
    const base = blocks.join('\n\n');
    const inlineTags = extractTags(base);
    const missing = existingTags.filter(t => !inlineTags.includes(t));
    return missing.length ? `${base}\n\n${missing.map(t => '#' + t).join(' ')}`.trim() : base;
  }

  function buildFullNoteContent(title, bodyMd) {
    const cleanTitle = (title || '').trim();
    const cleanBody = (bodyMd || '').trim();
    if (!cleanTitle && !cleanBody) return '';
    if (!cleanTitle) return cleanBody;
    if (!cleanBody) return `# ${cleanTitle}`;
    return `# ${cleanTitle}\n\n${cleanBody}`;
  }

  function renderEditor(forceReload) {
    const note = state.notes.find(n => n.id === state.activeNoteId) || state.notes[0];
    if (!note) {
      document.getElementById('ed-title').value = '';
      document.getElementById('ed-rich').innerHTML = '';
      return;
    }
    state.activeNoteId = note.id;
    const { title, body } = splitTitleAndBody(note.content);

    document.getElementById('editor-breadcrumb').textContent = title || note.title || 'Sin título';
    document.getElementById('ed-title').value = title;
    document.getElementById('ed-updated').textContent = formatRelativeTime(note.updated_at);
    document.getElementById('ed-pin').textContent = note.pinned ? '★ Fijada' : '☆ Fijar';
    document.getElementById('ed-pin').style.color = note.pinned ? 'var(--accent)' : '';
    document.getElementById('ed-undo').disabled = !state.undoStack.has(note.id);

    const tags = extractTags(note.content);
    document.getElementById('ed-tags-list').innerHTML = tags.map(t =>
      `<span class="tag-pill"><span>#${escapeHtml(t)}</span><button data-remove-tag="${escapeHtml(t)}" title="Quitar etiqueta">×</button></span>`
    ).join('');

    const richEl = document.getElementById('ed-rich');
    if (forceReload || currentRichNoteId !== note.id) {
      richEl.innerHTML = markdownBodyToHtml(body);
      currentRichNoteId = note.id;
    }

    const connected = getConnectedNotes(note);
    const footer = document.getElementById('ed-links-footer');
    footer.classList.toggle('hidden', !connected.length);
    footer.innerHTML = `<span>Enlazada con:</span>` + connected.map(c => `<button data-open-note="${c.id}" class="wiki-link">${escapeHtml(c.title || 'Sin título')}</button>`).join('<span>·</span>');
  }

  function syncEditorToStateAndSave() {
    const note = state.notes.find(x => x.id === state.activeNoteId);
    if (!note) return;
    if (!state.undoStack.has(note.id)) state.undoStack.set(note.id, note.content);
    const title = document.getElementById('ed-title').value;
    const existingTags = extractTags(note.content);
    const bodyMd = editableHtmlToMarkdownBody(document.getElementById('ed-rich'), existingTags);
    const full = buildFullNoteContent(title, bodyMd);
    note.content = full;
    note.title = title.trim() || 'Sin título';
    note.tags = extractTags(full);
    note.updated_at = new Date().toISOString();
    document.getElementById('editor-breadcrumb').textContent = note.title;
    document.getElementById('ed-updated').textContent = 'Guardando...';
    document.getElementById('ed-undo').disabled = false;
    queueSaveNote(note.id, full);
  }

  function openNote(id, focusTitle) {
    state.activeNoteId = id;
    state.section = 'notes';
    state.editorOpen = true;
    currentRichNoteId = null;
    renderAll();
    if (focusTitle) {
      const t = document.getElementById('ed-title');
      t.focus();
      t.select();
    } else {
      document.getElementById('ed-rich').focus();
    }
  }

  async function createNewNote(initialText, openImmediately) {
    const api = getAPI();
    if (!api) return;
    try {
      const created = await api.CreateNote(initialText || '');
      if (created) {
        state.notes.unshift(created);
        if (openImmediately) {
          openNote(created.id, !initialText);
        } else {
          renderAll();
          showToast('Nota guardada');
        }
      }
    } catch (_) {
      showToast('Error al crear nota');
    }
  }

  // ---------- MULTI-TAB GRAPHS (with adaptive node hit radius) ----------
  const canvas = document.getElementById('graph-canvas');
  const ctx = canvas.getContext('2d');
  let graphNodes = [], graphZoom = 1, draggingNode = null, hoveredNodeId = null;

  function findHitGraphNode(pt) {
    let best = null;
    let bestDist = Infinity;
    for (let i = 0; i < graphNodes.length; i++) {
      const g = graphNodes[i];
      const dist = Math.hypot(g.x - pt.x, g.y - pt.y);
      // Compute nearest neighbor distance so isolated nodes are generous to click (~38px),
      // while crowded clusters tighten smoothly down to the exact circle (~13px).
      let nearest = Infinity;
      for (let j = 0; j < graphNodes.length; j++) {
        if (i === j) continue;
        const nd = Math.hypot(g.x - graphNodes[j].x, g.y - graphNodes[j].y);
        if (nd < nearest) nearest = nd;
      }
      const maxGenerous = 38 / Math.max(0.5, graphZoom);
      const minTight = 13 / Math.max(0.5, graphZoom);
      const dynamicRadius = nearest === Infinity
        ? maxGenerous
        : Math.max(minTight, Math.min(maxGenerous, nearest * 0.45));

      if (dist <= dynamicRadius && dist < bestDist) {
        best = g;
        bestDist = dist;
      }
    }
    return best;
  }

  function getGraphTabs() {
    return (state.settings.graph_tabs && state.settings.graph_tabs.length)
      ? state.settings.graph_tabs
      : [{ id: 'general', name: 'General', tags: [], built_in: true }];
  }

  function getActiveGraphNotes() {
    const tabs = getGraphTabs();
    const tab = tabs.find(t => t.id === state.activeGraphTabId) || tabs[0];
    const q = state.searchQuery.trim().toLowerCase();
    return state.notes.filter(n => {
      const tags = extractTags(n.content);
      const tabOk = !tab.tags || !tab.tags.length || tab.tags.some(t => tags.includes(t.replace(/^#/, '').toLowerCase()));
      const qOk = !q || (n.title || '').toLowerCase().includes(q) || tags.some(t => t.includes(q));
      return tabOk && qOk;
    }).slice(0, 80); // Cap rendered nodes to keep Canvas crisp and fast
  }

  function renderGraphTabs() {
    const tabs = getGraphTabs();
    if (!tabs.some(t => t.id === state.activeGraphTabId)) state.activeGraphTabId = tabs[0].id;
    document.getElementById('graph-tabs-list').innerHTML = tabs.map(t => `
      <div data-gtab="${escapeHtml(t.id)}" class="graph-tab-pill" data-active="${t.id === state.activeGraphTabId}">
        <span>${escapeHtml(t.name)}</span>
        ${!t.built_in ? `<button data-del-gtab="${escapeHtml(t.id)}" title="Eliminar pestaña" style="color:var(--muted)">×</button>` : ''}
      </div>`).join('');

    const active = tabs.find(t => t.id === state.activeGraphTabId) || tabs[0];
    document.getElementById('graph-active-tags').innerHTML = (active.tags && active.tags.length)
      ? `<span>Filtro:</span>` + active.tags.map(t => `<span class="tag-pill">#${escapeHtml(t)}</span>`).join('')
      : `<span>Todas las notas</span>`;
  }

  function initGraphPositions() {
    const visible = getActiveGraphNotes();
    const cx = (canvas.clientWidth || 640) / 2;
    const cy = (canvas.clientHeight || 420) / 2;
    const r = Math.min(cx, cy) * 0.56;
    graphNodes = visible.map((n, i) => {
      const a = (i / Math.max(1, visible.length)) * Math.PI * 2 - Math.PI / 2;
      return { id: n.id, x: cx + Math.cos(a) * r, y: cy + Math.sin(a) * r };
    });
    if (visible.length && !visible.some(n => n.id === state.graphSelectedId)) {
      state.graphSelectedId = visible[0].id;
    }
  }

  function resizeGraph() {
    const rect = canvas.parentElement.getBoundingClientRect();
    const dpr = window.devicePixelRatio || 1;
    canvas.width = Math.max(1, rect.width) * dpr;
    canvas.height = Math.max(1, rect.height) * dpr;
    ctx.setTransform(dpr, 0, 0, dpr, 0, 0);
    initGraphPositions();
  }

  function drawGraph() {
    const cs = getComputedStyle(document.documentElement);
    const fg = cs.getPropertyValue('--text').trim() || '#eceef2';
    const muted = cs.getPropertyValue('--muted').trim() || '#8e95a3';
    const accent = cs.getPropertyValue('--accent').trim() || '#6e9bff';
    const border = cs.getPropertyValue('--border').trim() || '#262930';
    const card = cs.getPropertyValue('--card').trim() || '#17191e';

    const w = canvas.clientWidth, h = canvas.clientHeight;
    ctx.clearRect(0, 0, w, h);
    const visible = getActiveGraphNotes();
    if (!visible.length) {
      ctx.fillStyle = muted;
      ctx.font = '13px system-ui, sans-serif';
      ctx.textAlign = 'center';
      ctx.fillText('No hay notas en este grafo con el filtro actual.', w / 2, h / 2);
      return;
    }

    ctx.save();
    ctx.translate(w / 2, h / 2);
    ctx.scale(graphZoom, graphZoom);
    ctx.translate(-w / 2, -h / 2);

    const map = new Map(graphNodes.map(g => [g.id, g]));
    for (let i = 0; i < visible.length; i++) {
      for (let j = i + 1; j < visible.length; j++) {
        const a = visible[i], b = visible[j];
        const aLinks = extractWikiLinks(a.content).map(x => x.toLowerCase());
        const bLinks = extractWikiLinks(b.content).map(x => x.toLowerCase());
        const direct = aLinks.includes((b.title || '').toLowerCase()) || bLinks.includes((a.title || '').toLowerCase());
        const shared = extractTags(a.content).some(t => extractTags(b.content).includes(t));
        if (!direct && !shared) continue;
        const pa = map.get(a.id), pb = map.get(b.id);
        if (!pa || !pb) continue;
        const hi = a.id === state.graphSelectedId || b.id === state.graphSelectedId;
        ctx.beginPath(); ctx.moveTo(pa.x, pa.y); ctx.lineTo(pb.x, pb.y);
        ctx.strokeStyle = hi ? accent : border;
        ctx.lineWidth = hi ? 1.8 : 1;
        ctx.stroke();
      }
    }

    visible.forEach(n => {
      const p = map.get(n.id);
      if (!p) return;
      const sel = n.id === state.graphSelectedId;
      const hov = n.id === hoveredNodeId && !sel;
      if (hov || sel) {
        ctx.beginPath();
        ctx.arc(p.x, p.y, sel ? 18 : 16, 0, Math.PI * 2);
        ctx.fillStyle = accent;
        ctx.globalAlpha = sel ? 0.16 : 0.12;
        ctx.fill();
        ctx.globalAlpha = 1;
      }
      ctx.beginPath(); ctx.arc(p.x, p.y, sel ? 11 : (hov ? 9.5 : 8), 0, Math.PI * 2);
      ctx.fillStyle = sel ? accent : card; ctx.fill();
      ctx.lineWidth = sel ? 2.5 : (hov ? 2 : 1.5); ctx.strokeStyle = (sel || hov) ? fg : muted; ctx.stroke();
      ctx.font = (sel || hov) ? '600 12px system-ui, sans-serif' : '500 12px system-ui, sans-serif';
      ctx.fillStyle = (sel || hov) ? fg : muted; ctx.textAlign = 'center';
      ctx.fillText((n.title || 'Sin título').slice(0, 26), p.x, p.y + 24);
    });
    ctx.restore();
  }

  function renderGraphPreview() {
    const visible = getActiveGraphNotes();
    const n = visible.find(x => x.id === state.graphSelectedId) || visible[0];
    if (!n) {
      document.getElementById('gp-title').textContent = 'Sin nodos';
      document.getElementById('gp-tags').innerHTML = '';
      document.getElementById('gp-excerpt').textContent = 'Agrega notas con etiquetas o enlaces [[...]] para verlas aquí.';
      document.getElementById('gp-links').innerHTML = '';
      return;
    }
    state.graphSelectedId = n.id;
    document.getElementById('gp-title').textContent = n.title || 'Sin título';
    document.getElementById('gp-tags').innerHTML = extractTags(n.content).map(t => `<span class="tag-pill">#${escapeHtml(t)}</span>`).join('');
    document.getElementById('gp-excerpt').textContent = plainPreview(n.content) || 'Sin resumen.';
    const conns = getConnectedNotes(n);
    document.getElementById('gp-links').innerHTML = conns.length
      ? conns.map(c => `<button data-graph-focus="${c.id}" class="wiki-link" style="text-align:left">${escapeHtml(c.title || 'Sin título')}</button>`).join('')
      : `<span style="color:var(--muted)">Sin enlaces directos</span>`;
  }

  function screenToGraph(cx, cy) {
    const r = canvas.getBoundingClientRect();
    return { x: (cx - r.left - r.width / 2) / graphZoom + r.width / 2, y: (cy - r.top - r.height / 2) / graphZoom + r.height / 2 };
  }
  canvas.addEventListener('pointerdown', (e) => {
    const pt = screenToGraph(e.clientX, e.clientY);
    const hit = findHitGraphNode(pt);
    if (hit) { draggingNode = hit; state.graphSelectedId = hit.id; drawGraph(); renderGraphPreview(); }
  });
  window.addEventListener('pointermove', (e) => {
    if (draggingNode) {
      const pt = screenToGraph(e.clientX, e.clientY);
      draggingNode.x = pt.x; draggingNode.y = pt.y; drawGraph();
      return;
    }
    if (state.section === 'graph' && e.target === canvas) {
      const pt = screenToGraph(e.clientX, e.clientY);
      const hit = findHitGraphNode(pt);
      const nextId = hit ? hit.id : null;
      if (nextId !== hoveredNodeId) {
        hoveredNodeId = nextId;
        canvas.style.cursor = hit ? 'pointer' : 'grab';
        drawGraph();
      }
    }
  });
  window.addEventListener('pointerup', () => { draggingNode = null; });
  window.addEventListener('resize', () => { if (state.section === 'graph') { resizeGraph(); drawGraph(); } });

  // ---------- ROUTES & COMMANDS ----------
  function renderRoutes() {
    document.querySelectorAll('.route-tab').forEach(b => b.dataset.active = (b.dataset.routeType === state.routeTypeFilter) ? 'true' : 'false');
    const q = state.searchQuery.trim().toLowerCase();
    const list = state.shortcuts.filter(r => {
      const tOk = state.routeTypeFilter === 'all' || r.kind === state.routeTypeFilter;
      const qOk = !q || (r.name || '').toLowerCase().includes(q) || (r.target || '').toLowerCase().includes(q);
      return tOk && qOk;
    });
    const labels = { path: 'Ruta', command: 'Comando', url: 'URL' };
    const grid = document.getElementById('routes-grid');
    if (!list.length) {
      grid.innerHTML = `<div class="empty-state">No hay rutas registradas. Usa "+ Nueva ruta" arriba.</div>`;
      return;
    }
    grid.innerHTML = list.map(r => `
      <div data-run-route="${r.id}" class="route-card">
        <div style="display:flex;justify-content:space-between;align-items:flex-start;gap:10px">
          <div style="min-width:0">
            <div style="font-weight:600;margin-bottom:4px">${escapeHtml(r.name)}</div>
            <div class="mono" style="color:var(--muted);white-space:nowrap;overflow:hidden;text-overflow:ellipsis">${escapeHtml(r.target)}</div>
          </div>
          <span class="header-badge" style="flex-shrink:0">${labels[r.kind] || r.kind}</span>
        </div>
        <div style="display:flex;justify-content:space-between;align-items:center;padding-top:8px;border-top:1px solid var(--border);font-size:12px;color:var(--muted)">
          <span>Doble clic para abrir</span>
          <button data-del-route="${r.id}" class="btn-ghost" style="color:var(--danger);height:24px">Eliminar</button>
        </div>
      </div>`).join('');
  }

  // ---------- BRIDGE ----------
  function renderBridge() {
    const b = state.bridge;
    const wifiEl = document.getElementById('bridge-wifi-status');
    const tgEl = document.getElementById('bridge-tg-status');
    if (b && b.status) {
      wifiEl.textContent = b.status.http_running ? '● Wi-Fi local: activo' : '○ Wi-Fi local: detenido';
      wifiEl.style.color = b.status.http_running ? 'var(--success)' : 'var(--muted)';
      tgEl.textContent = b.status.telegram_running ? '● Telegram: activo' : (b.status.telegram_configured ? '○ Telegram: detenido' : 'Telegram: sin configurar');
      tgEl.style.color = b.status.telegram_running ? 'var(--success)' : 'var(--muted)';
    }

    const q = state.searchQuery.trim().toLowerCase();
    const items = (b && Array.isArray(b.items)) ? b.items.filter(m => !q || (m.content || '').toLowerCase().includes(q) || (m.file_name || '').toLowerCase().includes(q)) : [];
    const listEl = document.getElementById('bridge-list');
    if (!items.length) {
      listEl.innerHTML = `<div class="empty-state">Bandeja vacía. Configura HTTP Shortcuts o Telegram desde "Configurar".</div>`;
      return;
    }
    listEl.innerHTML = items.map(m => `
      <div class="bridge-card" style="display:flex;justify-content:space-between;align-items:flex-start;gap:12px">
        <div style="min-width:0;flex:1">
          <div style="display:flex;align-items:center;gap:8px;font-size:12px;color:var(--muted);margin-bottom:4px">
            <span class="header-badge">${escapeHtml(m.source)}</span>
            <span>${formatRelativeTime(m.created_at)}</span>
          </div>
          <div style="font-size:13.5px;word-break:break-word;user-select:text">${escapeHtml(m.kind === 'file' ? (m.file_name || m.file_path) : m.content)}</div>
        </div>
        <div style="display:flex;gap:6px;flex-shrink:0">
          ${m.kind === 'file' ? `<button data-bridge-open="${m.id}" class="btn-secondary">Abrir</button>` : ''}
          <button data-bridge-to-note="${m.id}" class="btn-secondary">→ Nota</button>
          <button data-bridge-del="${m.id}" class="btn-ghost" style="color:var(--danger)">✕</button>
        </div>
      </div>`).join('');
  }

  // ---------- READ-ONLY MARKDOWN READER ----------
  function formatInlineMd(escapedLine) {
    return escapedLine
      .replace(/`([^`]+)`/g, '<code>$1</code>')
      .replace(/\*\*([^*]+)\*\*/g, '<strong>$1</strong>')
      .replace(/__([^_]+)__/g, '<strong>$1</strong>')
      .replace(/\*([^*]+)\*/g, '<em>$1</em>')
      .replace(/\[([^\]]+)\]\((https?:\/\/[^\s)]+)\)/g, '<a href="$2" target="_blank" rel="noopener noreferrer">$1</a>');
  }

  function renderMarkdownReadOnly(raw) {
    const text = String(raw || '').replace(/\r\n/g, '\n');
    const lines = text.split('\n');
    let html = '';
    let inCode = false;
    let codeBuf = [];
    let inUl = false;
    let inOl = false;
    let inTable = false;

    const closeLists = () => {
      if (inUl) { html += '</ul>'; inUl = false; }
      if (inOl) { html += '</ol>'; inOl = false; }
      if (inTable) { html += '</tbody></table>'; inTable = false; }
    };

    for (let i = 0; i < lines.length; i++) {
      const line = lines[i];
      if (line.trim().startsWith('```')) {
        closeLists();
        if (!inCode) {
          inCode = true;
          codeBuf = [];
        } else {
          html += `<pre><code>${escapeHtml(codeBuf.join('\n'))}</code></pre>`;
          inCode = false;
        }
        continue;
      }
      if (inCode) {
        codeBuf.push(line);
        continue;
      }

      const trimmed = line.trim();
      if (!trimmed) {
        closeLists();
        continue;
      }

      // Table row detection (| a | b |)
      if (trimmed.startsWith('|') && trimmed.endsWith('|')) {
        const cells = trimmed.slice(1, -1).split('|').map(c => c.trim());
        if (!inTable) {
          closeLists();
          const nextLine = (lines[i + 1] || '').trim();
          const isSep = /^\|?[\s:-]+\|/.test(nextLine);
          html += '<table>';
          if (isSep) {
            html += '<thead><tr>' + cells.map(c => `<th>${formatInlineMd(escapeHtml(c))}</th>`).join('') + '</tr></thead><tbody>';
            i++; // skip separator line
          } else {
            html += '<tbody><tr>' + cells.map(c => `<td>${formatInlineMd(escapeHtml(c))}</td>`).join('') + '</tr>';
          }
          inTable = true;
          continue;
        }
        html += '<tr>' + cells.map(c => `<td>${formatInlineMd(escapeHtml(c))}</td>`).join('') + '</tr>';
        continue;
      } else if (inTable) {
        html += '</tbody></table>';
        inTable = false;
      }

      if (/^---+$/.test(trimmed) || /^\*\*\*+$/.test(trimmed)) {
        closeLists();
        html += '<hr />';
        continue;
      }

      const hMatch = trimmed.match(/^(#{1,4})\s+(.+)$/);
      if (hMatch) {
        closeLists();
        const lvl = hMatch[1].length;
        html += `<h${lvl}>${formatInlineMd(escapeHtml(hMatch[2]))}</h${lvl}>`;
        continue;
      }

      if (trimmed.startsWith('>')) {
        closeLists();
        html += `<blockquote>${formatInlineMd(escapeHtml(trimmed.replace(/^>\s?/, '')))}</blockquote>`;
        continue;
      }

      const todoMatch = trimmed.match(/^[-*]\s+\[([ xX])\]\s+(.*)$/);
      if (todoMatch) {
        if (inOl) { html += '</ol>'; inOl = false; }
        if (!inUl) { html += '<ul>'; inUl = true; }
        const checked = todoMatch[1].toLowerCase() === 'x' ? '☑ ' : '☐ ';
        html += `<li>${checked}${formatInlineMd(escapeHtml(todoMatch[2]))}</li>`;
        continue;
      }

      const ulMatch = trimmed.match(/^[-*]\s+(.+)$/);
      if (ulMatch) {
        if (inOl) { html += '</ol>'; inOl = false; }
        if (!inUl) { html += '<ul>'; inUl = true; }
        html += `<li>${formatInlineMd(escapeHtml(ulMatch[1]))}</li>`;
        continue;
      }

      const olMatch = trimmed.match(/^\d+\.\s+(.+)$/);
      if (olMatch) {
        if (inUl) { html += '</ul>'; inUl = false; }
        if (!inOl) { html += '<ol>'; inOl = true; }
        html += `<li>${formatInlineMd(escapeHtml(olMatch[1]))}</li>`;
        continue;
      }

      closeLists();
      html += `<p>${formatInlineMd(escapeHtml(line))}</p>`;
    }

    if (inCode) {
      html += `<pre><code>${escapeHtml(codeBuf.join('\n'))}</code></pre>`;
    }
    closeLists();
    return html || '<p style="color:var(--muted)">(Archivo vacío)</p>';
  }

  function renderReader() {
    const docs = Array.isArray(state.settings.saved_docs) ? state.settings.saved_docs : [];
    const q = state.searchQuery.trim().toLowerCase();
    const filtered = q ? docs.filter(d => (d.name || '').toLowerCase().includes(q) || (d.path || '').toLowerCase().includes(q)) : docs;

    const strip = document.getElementById('reader-docs-strip');
    if (!filtered.length) {
      strip.innerHTML = `<span style="font-size:12px;color:var(--muted)">Sin documentos abiertos aún</span>`;
    } else {
      strip.innerHTML = filtered.map(d => {
        const active = state.activeReadDoc && state.activeReadDoc.path.toLowerCase() === d.path.toLowerCase();
        return `<button data-read-doc="${escapeHtml(d.path)}" class="reader-doc-pill" data-active="${active}" title="${escapeHtml(d.path)}">${escapeHtml(d.name)}</button>`;
      }).join('');
    }

    const actionsEl = document.getElementById('reader-actions');
    const emptyEl = document.getElementById('reader-empty');
    const articleEl = document.getElementById('reader-article');

    if (!state.activeReadDoc) {
      actionsEl.classList.add('hidden');
      emptyEl.classList.remove('hidden');
      articleEl.classList.add('hidden');
      return;
    }

    actionsEl.classList.remove('hidden');
    emptyEl.classList.add('hidden');
    articleEl.classList.remove('hidden');

    document.getElementById('reader-doc-name').textContent = state.activeReadDoc.name || 'Documento';
    document.getElementById('reader-doc-path').textContent = state.activeReadDoc.path || '';
    document.getElementById('reader-rendered').innerHTML = renderMarkdownReadOnly(state.activeReadDoc.content || '');
  }

  async function openReadOnlyFileDialog() {
    const api = getAPI();
    if (!api) return;
    try {
      const doc = await api.OpenReadOnlyFileDialog();
      if (!doc || !doc.path) return;
      state.activeReadDoc = doc;
      const s = await api.GetSettings();
      if (s) state.settings = s;
      state.section = 'reader';
      renderAll();
      showToast(`Abierto en solo lectura: ${doc.name}`);
    } catch (err) {
      showToast(String(err || 'No se pudo abrir el archivo'));
    }
  }

  async function loadSavedDoc(path) {
    const api = getAPI();
    if (!api || !path) return;
    try {
      const doc = await api.ReadSavedDoc(path);
      if (doc && doc.path) {
        state.activeReadDoc = doc;
        renderAll();
      }
    } catch (err) {
      showToast(String(err || 'No se pudo leer el documento'));
    }
  }

  // ---------- SETTINGS ----------
  function renderSettings() {
    document.querySelectorAll('.set-tab').forEach(b => b.dataset.active = (b.dataset.setTab === state.settingsTab) ? 'true' : 'false');
    ['general', 'shortcuts', 'bridge', 'data'].forEach(t => {
      document.getElementById(`set-panel-${t}`).classList.toggle('hidden', t !== state.settingsTab);
    });

    const s = state.settings;
    document.getElementById('set-notes-mode').value = s.notes_view_mode || 'hub';
    document.getElementById('set-theme-template').value = s.theme_template || 'grafito';
    document.getElementById('set-default-tab').value = s.default_tab || 'notes';
    document.getElementById('set-always-on-top').checked = !!s.always_on_top;
    document.getElementById('set-start-with-windows').checked = s.start_with_windows !== false;
    document.getElementById('set-show-statusbar').checked = s.show_status_bar !== false;
    document.getElementById('set-tab-graph').checked = !s.tabs || s.tabs.graph !== false;
    document.getElementById('set-tab-shortcuts').checked = !s.tabs || s.tabs.shortcuts !== false;
    document.getElementById('set-tab-bridge').checked = !s.tabs || s.tabs.bridge !== false;
    document.getElementById('set-tab-reader').checked = !s.tabs || s.tabs.reader !== false;
    document.getElementById('set-global-hotkey').value = s.global_hotkey || 'rctrl+rshift';
    document.getElementById('meta-db-path').textContent = state.meta.db_path || '%APPDATA%\\Velt\\notes.db';

    const bk = s.backup || {};
    document.getElementById('bk-enabled').checked = !!bk.enabled;
    document.getElementById('bk-target-dir').value = bk.target_dir || '';
    document.getElementById('bk-schedule').value = bk.schedule || 'daily';
    document.getElementById('bk-custom-hours').value = bk.custom_hours || 6;
    document.getElementById('bk-include-db').checked = bk.include_db_copy !== false;
    document.getElementById('bk-custom-hours-wrap').classList.toggle('hidden', (bk.schedule || 'daily') !== 'custom_hours');
    const lastStatusEl = document.getElementById('bk-last-status');
    if (bk.last_backup_at) {
      const when = formatRelativeTime(bk.last_backup_at);
      lastStatusEl.textContent = `Último respaldo: ${when}${bk.last_backup_note ? ' · ' + bk.last_backup_note : ''}`;
    } else {
      lastStatusEl.textContent = 'Último respaldo: nunca';
    }

    if (state.bridge && state.bridge.config) {
      const cfg = state.bridge.config;
      const url = (state.bridge.status && state.bridge.status.http_url) ? state.bridge.status.http_url : `http://127.0.0.1:${cfg.port}/send`;
      document.getElementById('secret-ip').textContent = state.secretsVisible ? url : 'http://•••.•••.•••.•••/send';
      document.getElementById('secret-token').textContent = state.secretsVisible ? (cfg.http_token || '(sin token)') : '••••••••••••••••••••••••';
      document.getElementById('btn-toggle-secrets').textContent = state.secretsVisible ? 'Ocultar datos' : 'Mostrar datos';
      document.getElementById('cfg-http-enabled').checked = !!cfg.http_enabled;
      document.getElementById('cfg-auto-copy').checked = !!cfg.auto_copy;
      document.getElementById('cfg-http-port').value = cfg.port || 47891;
      document.getElementById('cfg-tg-userid').value = cfg.telegram_user_id || '';
    }
  }

  // ---------- COMMAND PALETTE ----------
  const cmdDialog = document.getElementById('cmd-dialog');
  const cmdInput = document.getElementById('cmd-input');

  function getCmdMatches() {
    const q = cmdInput.value.trim().toLowerCase();
    return (!q ? state.notes : state.notes.filter(n => (n.title || '').toLowerCase().includes(q) || (n.content || '').toLowerCase().includes(q))).slice(0, 25);
  }

  function renderCmdPalette() {
    const matches = getCmdMatches();
    if (state.cmdIndex >= matches.length) state.cmdIndex = 0;
    document.getElementById('cmd-results').innerHTML = matches.map((n, i) => `
      <button data-cmd-pick="${n.id}" class="pop-item" data-active="${i === state.cmdIndex}">
        <span style="white-space:nowrap;overflow:hidden;text-overflow:ellipsis">${n.pinned ? '★ ' : ''}${escapeHtml(n.title || 'Sin título')}</span>
        <span style="color:var(--muted);flex-shrink:0">${i === state.cmdIndex ? '↵' : formatRelativeTime(n.updated_at)}</span>
      </button>`).join('') || `<div class="empty-state">Sin coincidencias.</div>`;

    const active = matches[state.cmdIndex];
    document.getElementById('cmd-preview').innerHTML = active
      ? `<div><div style="font-weight:600;margin-bottom:8px">${escapeHtml(active.title || 'Sin título')}</div><p style="margin:0;font-size:12.5px;line-height:1.6;color:var(--muted)">${escapeHtml(plainPreview(active.content) || 'Sin contenido')}</p></div><div style="font-size:12px;color:var(--accent)">Enter para editar</div>`
      : '';
  }

  function openCmdPalette() {
    cmdInput.value = '';
    state.cmdIndex = 0;
    cmdDialog.showModal();
    renderCmdPalette();
    cmdInput.focus();
  }

  // ---------- EVENTS ----------
  ['notes', 'graph', 'routes', 'bridge', 'reader', 'settings'].forEach(sec => {
    document.getElementById(`rail-${sec}`).onclick = () => {
      state.section = sec;
      state.searchQuery = '';
      searchInput.value = '';
      searchClear.classList.add('hidden');
      if (sec === 'notes') state.editorOpen = (state.notesMode === 'focus');
      if (sec === 'bridge' || sec === 'settings') refreshBridge();
      if (sec === 'reader' && !state.activeReadDoc && state.settings.saved_docs && state.settings.saved_docs.length) {
        loadSavedDoc(state.settings.saved_docs[0].path);
        return;
      }
      renderAll();
    };
  });

  document.getElementById('win-hide').onclick = () => { const api = getAPI(); if (api) api.HideWindow(); };
  document.getElementById('win-close').onclick = () => { const api = getAPI(); if (api) api.HideWindow(); };

  searchInput.addEventListener('input', () => {
    state.searchQuery = searchInput.value;
    searchClear.classList.toggle('hidden', !state.searchQuery);
    state.hubPage = 1;
    if (state.section === 'notes') {
      if (state.editorOpen && state.notesMode === 'hub') state.editorOpen = false;
      renderAll();
    } else if (state.section === 'graph') { initGraphPositions(); drawGraph(); renderGraphPreview(); }
    else if (state.section === 'routes') renderRoutes();
    else if (state.section === 'bridge') renderBridge();
    else if (state.section === 'reader') renderReader();
  });
  searchClear.onclick = () => { searchInput.value = ''; state.searchQuery = ''; searchClear.classList.add('hidden'); renderAll(); };
  document.getElementById('btn-palette-kbd').onclick = openCmdPalette;
  document.getElementById('editor-breadcrumb-btn').onclick = openCmdPalette;

  document.getElementById('btn-primary-action').onclick = () => {
    if (state.section === 'notes') {
      createNewNote('', true);
    } else if (state.section === 'graph') {
      document.getElementById('graph-form').reset();
      document.getElementById('graph-dialog').showModal();
      document.getElementById('gf-name').focus();
    } else if (state.section === 'routes') {
      document.getElementById('route-form').reset();
      routeTypeUserManual = false;
      const rfType = document.getElementById('rf-type');
      if (state.routeTypeFilter && state.routeTypeFilter !== 'all') {
        rfType.value = state.routeTypeFilter;
      } else {
        rfType.value = 'path';
      }
      document.getElementById('route-dialog').showModal();
      document.getElementById('rf-name').focus();
    } else if (state.section === 'bridge') {
      state.section = 'settings';
      state.settingsTab = 'bridge';
      refreshBridge();
      renderAll();
    } else if (state.section === 'reader') {
      openReadOnlyFileDialog();
    }
  };

  document.querySelectorAll('#notes-mode-switcher .seg-btn').forEach(btn => {
    btn.onclick = () => {
      state.section = 'notes';
      state.notesMode = btn.dataset.mode;
      state.editorOpen = (state.notesMode === 'focus');
      persistSettings({ notes_view_mode: state.notesMode });
      renderAll();
    };
  });

  document.getElementById('hub-quick-check').onclick = () => {
    const bodyEl = document.getElementById('hub-quick-body');
    if (!bodyEl) return;
    bodyEl.value = bodyEl.value ? `${bodyEl.value}\n- [ ] ` : '- [ ] ';
    bodyEl.focus();
  };
  function submitHubQuickCapture() {
    const titleEl = document.getElementById('hub-quick-title');
    const bodyEl = document.getElementById('hub-quick-body');
    const title = titleEl ? titleEl.value.trim() : '';
    const body = bodyEl ? bodyEl.value.trim() : '';
    if (!title && !body) return;
    let content = '';
    if (title && body) content = `# ${title}\n\n${body}`;
    else if (title) content = `# ${title}`;
    else content = body;
    createNewNote(content, false);
    if (titleEl) titleEl.value = '';
    if (bodyEl) bodyEl.value = '';
  }
  document.getElementById('hub-quick-form').onsubmit = (e) => {
    e.preventDefault();
    submitHubQuickCapture();
  };
  document.getElementById('hub-quick-title').addEventListener('keydown', (e) => {
    if (e.key === 'Enter' && (e.ctrlKey || e.metaKey)) {
      e.preventDefault();
      submitHubQuickCapture();
    } else if (e.key === 'Enter') {
      e.preventDefault();
      document.getElementById('hub-quick-body')?.focus();
    }
  });
  document.getElementById('hub-quick-body').addEventListener('keydown', (e) => {
    if (e.key === 'Enter' && (e.ctrlKey || e.metaKey)) {
      e.preventDefault();
      submitHubQuickCapture();
    }
  });
  document.getElementById('stream-composer').onsubmit = (e) => {
    e.preventDefault();
    const ta = document.getElementById('stream-input');
    if (!ta.value.trim()) return;
    createNewNote(ta.value.trim(), false);
    ta.value = '';
  };

  document.querySelectorAll('[data-hub-filter]').forEach(b => b.onclick = () => { state.hubFilter = b.dataset.hubFilter; state.hubPage = 1; renderHub(); });
  document.getElementById('btn-hub-grid').onclick = () => { state.hubDensity = 'grid'; renderHub(); };
  document.getElementById('btn-hub-compact').onclick = () => { state.hubDensity = 'compact'; renderHub(); };
  document.getElementById('btn-clear-filters').onclick = () => { state.hubFilter = 'all'; state.hubTag = null; state.searchQuery = ''; searchInput.value = ''; state.hubPage = 1; renderHub(); };
  document.getElementById('hub-prev-page').onclick = () => { if (state.hubPage > 1) { state.hubPage--; renderHub(); } };
  document.getElementById('hub-next-page').onclick = () => { state.hubPage++; renderHub(); };
  document.getElementById('stream-load-more').onclick = () => { state.streamLimit += 12; renderStream(); };

  document.querySelectorAll('.stream-scope-btn').forEach(b => {
    b.onclick = () => { state.streamScope = b.dataset.streamScope; state.streamLimit = 12; renderStream(); };
  });
  document.getElementById('stream-date-filter').onchange = (e) => { state.streamDate = e.target.value; state.streamLimit = 12; renderStream(); };
  document.getElementById('stream-sort-filter').onchange = (e) => { state.streamSort = e.target.value; state.streamLimit = 12; renderStream(); };
  document.getElementById('stream-clear-filters').onclick = () => {
    state.streamScope = 'all';
    state.streamDate = 'all';
    state.streamSort = 'newest';
    state.streamTag = null;
    state.searchQuery = '';
    searchInput.value = '';
    searchClear.classList.add('hidden');
    state.streamLimit = 12;
    renderStream();
  };

  document.getElementById('tag-popover').onclick = (e) => {
    const b = e.target.closest('[data-pick-tag]');
    if (!b) return;
    state.hubTag = b.dataset.pickTag || null;
    state.hubPage = 1;
    document.getElementById('tag-popover').hidePopover?.();
    renderHub();
  };
  document.getElementById('sort-popover').onclick = (e) => {
    const b = e.target.closest('[data-sort]');
    if (!b) return;
    state.hubSort = b.dataset.sort;
    state.hubPage = 1;
    document.getElementById('sort-popover').hidePopover?.();
    renderHub();
  };
  document.getElementById('template-popover').onclick = (e) => {
    const b = e.target.closest('[data-tpl]');
    if (!b) return;
    document.getElementById('template-popover').hidePopover?.();
    const today = new Date().toLocaleDateString('es-CL', { day: '2-digit', month: '2-digit', year: 'numeric' });
    const templates = {
      blank: '',
      idea: `# Nueva idea\n\n## Contexto\n\n## Siguiente paso\n- [ ] \n\n#idea`,
      checklist: `# Checklist\n\n- [ ] Tarea 1\n- [ ] Tarea 2\n- [ ] Tarea 3\n\n#todo`,
      log: `# Bitácora · ${today}\n\n## Hoy\n- \n\n## Pendientes\n- [ ] \n\n#bitacora`,
      project: `# Proyecto · \n\n## Objetivo\n\n## Notas técnicas\n\n## Conexiones\n\n#aiko`
    };
    const content = templates[b.dataset.tpl] !== undefined ? templates[b.dataset.tpl] : '';
    createNewNote(content, true);
  };
  document.getElementById('btn-empty-trash').onclick = () => {
    if (!state.trashNotes.length) return;
    askConfirm({
      title: '¿Vaciar la papelera?',
      message: `Se eliminarán definitivamente ${state.trashNotes.length} nota(s) de la papelera. Esta acción no se puede deshacer.`,
      confirmLabel: 'Vaciar papelera',
      onConfirm: async () => {
        const api = getAPI();
        if (!api) return;
        await api.EmptyTrash();
        showToast('Papelera vaciada');
        await refreshState();
      }
    });
  };

  // Editor Events
  document.getElementById('btn-back-hub').onclick = () => { state.editorOpen = false; renderAll(); };
  document.getElementById('focus-prev').onclick = () => {
    if (!state.notes.length) return;
    const i = state.notes.findIndex(n => n.id === state.activeNoteId);
    state.activeNoteId = state.notes[(i - 1 + state.notes.length) % state.notes.length].id;
    currentRichNoteId = null;
    renderAll();
  };
  document.getElementById('focus-next').onclick = () => {
    if (!state.notes.length) return;
    const i = state.notes.findIndex(n => n.id === state.activeNoteId);
    state.activeNoteId = state.notes[(i + 1) % state.notes.length].id;
    currentRichNoteId = null;
    renderAll();
  };
  document.getElementById('ed-pin').onclick = async () => {
    const api = getAPI();
    if (!api || !state.activeNoteId) return;
    const updated = await api.TogglePin(state.activeNoteId);
    if (updated) {
      const idx = state.notes.findIndex(n => n.id === updated.id);
      if (idx !== -1) state.notes[idx] = updated;
      renderEditor(false);
    }
  };
  document.getElementById('ed-undo').onclick = () => {
    const n = state.notes.find(x => x.id === state.activeNoteId);
    if (n && state.undoStack.has(n.id)) {
      n.content = state.undoStack.get(n.id);
      state.undoStack.delete(n.id);
      queueSaveNote(n.id, n.content);
      renderEditor(true);
      showToast('Cambio deshecho');
    }
  };
  document.getElementById('ed-copy').onclick = () => {
    const n = state.notes.find(x => x.id === state.activeNoteId);
    if (n && navigator.clipboard) {
      navigator.clipboard.writeText(n.content || '');
      showToast('Nota copiada');
    }
  };
  document.getElementById('ed-delete').onclick = () => {
    const n = state.notes.find(x => x.id === state.activeNoteId);
    if (!n) return;
    askConfirm({
      title: '¿Mover esta nota a la papelera?',
      message: `"${n.title || 'Sin título'}" se moverá a la Papelera y podrás restaurarla durante los próximos 30 días.`,
      confirmLabel: 'Mover a papelera',
      onConfirm: async () => {
        const api = getAPI();
        if (!api || !state.activeNoteId) return;
        await api.DeleteNote(state.activeNoteId);
        currentRichNoteId = null;
        state.editorOpen = (state.notesMode === 'focus');
        showToast('Nota movida a la papelera (30 días)');
        await refreshState();
      }
    });
  };

  // ---------- Editor Autocomplete ([[links]] & #tags) ----------
  const acBox = document.getElementById('editor-autocomplete');
  let acState = { open: false, kind: null, query: '', items: [], index: 0, node: null, startOffset: 0, endOffset: 0 };

  function closeEditorAC() {
    acState.open = false;
    if (acBox) acBox.classList.add('hidden');
  }

  function renderEditorAC(caretRect) {
    if (!acBox || !acState.items.length) { closeEditorAC(); return; }
    acState.open = true;
    const label = acState.kind === 'link' ? 'Enlazar nota [[...]]' : 'Insertar etiqueta #...';
    acBox.innerHTML = `<div class="editor-ac-head">${label}</div>` + acState.items.map((it, i) => `
      <button type="button" data-ac-idx="${i}" class="pop-item" data-active="${i === acState.index}">
        <span style="white-space:nowrap;overflow:hidden;text-overflow:ellipsis">${escapeHtml(it.label)}</span>
        ${it.meta ? `<span style="color:var(--muted);flex-shrink:0">${escapeHtml(it.meta)}</span>` : ''}
      </button>`).join('');
    acBox.classList.remove('hidden');

    if (caretRect) {
      const pad = 10;
      const boxW = acBox.offsetWidth || 240;
      const boxH = acBox.offsetHeight || 160;
      let left = caretRect.left;
      let top = caretRect.bottom + 6;
      if (left + boxW > window.innerWidth - pad) left = Math.max(pad, window.innerWidth - boxW - pad);
      if (top + boxH > window.innerHeight - pad) top = Math.max(pad, caretRect.top - boxH - 6);
      acBox.style.left = `${Math.round(left)}px`;
      acBox.style.top = `${Math.round(top)}px`;
    }
  }

  function updateEditorAutocomplete() {
    const sel = window.getSelection();
    if (!sel || !sel.rangeCount || !sel.isCollapsed) { closeEditorAC(); return; }
    const range = sel.getRangeAt(0);
    const node = range.startContainer;
    if (!node || node.nodeType !== Node.TEXT_NODE || !edRich.contains(node)) { closeEditorAC(); return; }

    const before = node.textContent.slice(0, range.startOffset);
    let kind = null;
    let query = '';
    let startOffset = 0;

    const linkMatch = before.match(/\[\[([^\]\n]*)$/);
    const tagMatch = !linkMatch ? before.match(/(?:^|\s)#([a-zA-Z0-9_\-áéíóúñÁÉÍÓÚÑ]*)$/) : null;

    if (linkMatch) {
      kind = 'link';
      query = linkMatch[1];
      startOffset = range.startOffset - linkMatch[0].length;
    } else if (tagMatch) {
      kind = 'tag';
      query = tagMatch[1];
      startOffset = range.startOffset - (tagMatch[1].length + 1);
    } else {
      closeEditorAC();
      return;
    }

    const qLow = query.toLowerCase();
    let items = [];
    if (kind === 'link') {
      items = state.notes
        .filter(n => n.id !== state.activeNoteId && (n.title || '').toLowerCase().includes(qLow))
        .slice(0, 8)
        .map(n => ({ label: n.title || 'Sin título', value: `[[${n.title || 'Sin título'}]]`, meta: 'Nota' }));
    } else {
      items = getAllTagsWithCount()
        .filter(([t]) => t.includes(qLow))
        .slice(0, 8)
        .map(([t, c]) => ({ label: `#${t}`, value: `#${t} `, meta: String(c) }));
    }

    if (!items.length) { closeEditorAC(); return; }

    acState = {
      open: true,
      kind,
      query,
      items,
      index: 0,
      node,
      startOffset,
      endOffset: range.startOffset
    };

    const rect = range.getBoundingClientRect();
    renderEditorAC(rect && (rect.width || rect.height || rect.left || rect.top) ? rect : edRich.getBoundingClientRect());
  }

  function applyEditorAC(idx) {
    const item = acState.items[idx];
    if (!item || !acState.node) { closeEditorAC(); return; }
    const text = acState.node.textContent || '';
    const nextText = text.slice(0, acState.startOffset) + item.value + text.slice(acState.endOffset);
    acState.node.textContent = nextText;
    const newPos = acState.startOffset + item.value.length;
    const range = document.createRange();
    range.setStart(acState.node, Math.min(newPos, nextText.length));
    range.collapse(true);
    const sel = window.getSelection();
    sel.removeAllRanges();
    sel.addRange(range);
    closeEditorAC();
    syncEditorToStateAndSave();
  }

  if (acBox) {
    acBox.addEventListener('mousedown', (e) => {
      e.preventDefault();
      const btn = e.target.closest('[data-ac-idx]');
      if (btn) applyEditorAC(Number(btn.dataset.acIdx));
    });
  }

  document.getElementById('ed-title').addEventListener('input', syncEditorToStateAndSave);
  const edRich = document.getElementById('ed-rich');
  edRich.addEventListener('input', () => {
    syncEditorToStateAndSave();
    updateEditorAutocomplete();
  });
  edRich.addEventListener('keydown', (e) => {
    if (!acState.open) return;
    if (e.key === 'ArrowDown') {
      e.preventDefault();
      acState.index = (acState.index + 1) % acState.items.length;
      renderEditorAC(null);
    } else if (e.key === 'ArrowUp') {
      e.preventDefault();
      acState.index = (acState.index - 1 + acState.items.length) % acState.items.length;
      renderEditorAC(null);
    } else if (e.key === 'Enter' || e.key === 'Tab') {
      e.preventDefault();
      applyEditorAC(acState.index);
    } else if (e.key === 'Escape') {
      e.preventDefault();
      e.stopPropagation();
      closeEditorAC();
    }
  });
  edRich.addEventListener('blur', () => setTimeout(closeEditorAC, 120));
  edRich.addEventListener('change', (e) => {
    const cb = e.target.closest('input[type="checkbox"]');
    if (cb) { cb.closest('.todo-row')?.classList.toggle('done', cb.checked); syncEditorToStateAndSave(); }
  });
  document.querySelectorAll('.fmt-btn').forEach(btn => {
    btn.addEventListener('mousedown', e => e.preventDefault());
    btn.onclick = () => {
      edRich.focus();
      const f = btn.dataset.fmt;
      if (f === 'bold') document.execCommand('bold');
      else if (f === 'italic') document.execCommand('italic');
      else if (f === 'h2') document.execCommand('formatBlock', false, 'h2');
      else if (f === 'list') document.execCommand('insertUnorderedList');
      else if (f === 'todo') {
        const row = document.createElement('div');
        row.className = 'todo-row';
        row.innerHTML = '<input type="checkbox" contenteditable="false" /><span class="todo-text">Nueva tarea</span>';
        edRich.appendChild(row);
      } else if (f === 'code') {
        const pre = document.createElement('pre');
        pre.textContent = '// comando o código';
        edRich.appendChild(pre);
      }
      syncEditorToStateAndSave();
    };
  });
  document.getElementById('ed-add-tag').addEventListener('keydown', (e) => {
    if (e.key !== 'Enter') return;
    e.preventDefault();
    let v = e.target.value.trim().replace(/^#+/, '').replace(/\s+/g, '').toLowerCase();
    if (!v) return;
    const n = state.notes.find(x => x.id === state.activeNoteId);
    if (n && !extractTags(n.content).includes(v)) {
      n.content = `${(n.content || '').trim()}\n\n#${v}`.trim();
      n.tags = extractTags(n.content);
      queueSaveNote(n.id, n.content);
      renderEditor(false);
    }
    e.target.value = '';
  });

  // Forms: New Route (with real-time target auto-detection) & New Graph Tab
  let routeTypeUserManual = false;
  function detectRouteKind(rawTarget) {
    const v = String(rawTarget || '').trim();
    if (!v) return null;
    if (/^(https?:\/\/|www\.)/i.test(v)) return 'url';
    if (/^([a-zA-Z]:[\\/]|\\\\|%[^%]+%[\\/]?)/.test(v)) return 'path';
    if (/^[a-zA-Z0-9._-]+\.(com|org|net|io|dev|cl|es|app|ai|gg|me)(\/|$)/i.test(v)) return 'url';
    return 'command';
  }
  document.getElementById('rf-type').addEventListener('change', () => { routeTypeUserManual = true; });
  document.getElementById('rf-target').addEventListener('input', (e) => {
    if (routeTypeUserManual) return;
    const detected = detectRouteKind(e.target.value);
    if (detected) {
      document.getElementById('rf-type').value = detected;
    }
  });

  document.getElementById('route-form').onsubmit = async (e) => {
    e.preventDefault();
    const api = getAPI();
    if (!api) return;
    try {
      let targetVal = document.getElementById('rf-target').value.trim();
      const kindVal = document.getElementById('rf-type').value;
      if (kindVal === 'url' && targetVal && !/^https?:\/\//i.test(targetVal)) {
        targetVal = 'https://' + targetVal;
      }
      await api.CreateShortcut(
        document.getElementById('rf-name').value.trim(),
        kindVal,
        targetVal,
        document.getElementById('rf-category').value.trim() || 'general'
      );
      document.getElementById('route-dialog').close();
      showToast('Ruta guardada');
      await refreshState();
    } catch (err) {
      showToast(String(err || 'Error al guardar ruta'));
    }
  };

  document.getElementById('graph-form').onsubmit = async (e) => {
    e.preventDefault();
    const name = document.getElementById('gf-name').value.trim();
    const tags = document.getElementById('gf-tags').value.trim().split(/\s+/).filter(Boolean).map(t => t.replace(/^#+/, '').toLowerCase());
    if (!name) return;
    const id = 'g_' + Date.now();
    const nextTabs = [...getGraphTabs(), { id, name, tags, built_in: false }];
    state.activeGraphTabId = id;
    document.getElementById('graph-dialog').close();
    await persistSettings({ graph_tabs: nextTabs });
    showToast(`Grafo "${name}" creado`);
    renderAll();
  };

  // Bridge & Settings
  document.getElementById('bridge-open-inbox').onclick = async () => {
    const api = getAPI();
    if (!api) return;
    try { const msg = await api.OpenBridgeInbox(); showToast(msg || 'Inbox abierto'); } catch (e) { showToast(String(e)); }
  };
  document.getElementById('bridge-open-config').onclick = () => { state.section = 'settings'; state.settingsTab = 'bridge'; refreshBridge(); renderAll(); };
  document.getElementById('bridge-send-form').onsubmit = async (e) => {
    e.preventDefault();
    const api = getAPI();
    const inp = document.getElementById('bridge-send-input');
    if (!api || !inp.value.trim()) return;
    try {
      await api.SendToPhone(inp.value.trim());
      inp.value = '';
      showToast('Enviado al celular');
      await refreshBridge();
    } catch (err) {
      showToast(String(err || 'Configura Telegram primero'));
    }
  };

  document.querySelectorAll('.route-tab').forEach(b => b.onclick = () => { state.routeTypeFilter = b.dataset.routeType; renderRoutes(); });
  document.querySelectorAll('.set-tab').forEach(b => b.onclick = () => { state.settingsTab = b.dataset.setTab; if (state.settingsTab === 'bridge') refreshBridge(); renderSettings(); });

  document.getElementById('set-notes-mode').onchange = (e) => { state.notesMode = e.target.value; persistSettings({ notes_view_mode: state.notesMode }); showToast('Vista inicial guardada'); };
  document.getElementById('set-theme-template').onchange = (e) => { persistSettings({ theme_template: e.target.value }); showToast('Tema aplicado'); };
  document.getElementById('set-default-tab').onchange = (e) => { persistSettings({ default_tab: e.target.value }); showToast('Pestaña inicial guardada'); };
  document.getElementById('set-always-on-top').onchange = (e) => { persistSettings({ always_on_top: e.target.checked }); };
  document.getElementById('set-start-with-windows').onchange = (e) => {
    persistSettings({ start_with_windows: e.target.checked });
    showToast(e.target.checked ? 'Velt iniciará con Windows' : 'Inicio con Windows desactivado');
  };
  document.getElementById('set-show-statusbar').onchange = (e) => { persistSettings({ show_status_bar: e.target.checked }); };
  document.getElementById('set-tab-graph').onchange = (e) => { persistSettings({ tabs: { graph: e.target.checked } }); };
  document.getElementById('set-tab-shortcuts').onchange = (e) => { persistSettings({ tabs: { shortcuts: e.target.checked } }); };
  document.getElementById('set-tab-bridge').onchange = (e) => { persistSettings({ tabs: { bridge: e.target.checked } }); };
  document.getElementById('set-tab-reader').onchange = (e) => { persistSettings({ tabs: { reader: e.target.checked } }); };

  // Reader Actions
  document.getElementById('reader-open-empty').onclick = openReadOnlyFileDialog;
  document.getElementById('reader-reload').onclick = () => {
    if (state.activeReadDoc) {
      loadSavedDoc(state.activeReadDoc.path);
      showToast('Archivo recargado');
    }
  };
  document.getElementById('reader-open-folder').onclick = async () => {
    const api = getAPI();
    if (!api || !state.activeReadDoc) return;
    try { const msg = await api.OpenSavedDocFolder(state.activeReadDoc.path); showToast(msg || 'Carpeta abierta'); } catch (e) { showToast(String(e)); }
  };
  document.getElementById('reader-to-note').onclick = async () => {
    if (!state.activeReadDoc) return;
    await createNewNote(state.activeReadDoc.content || `# ${state.activeReadDoc.name}`, true);
    state.section = 'notes';
    renderAll();
    showToast('Copiado como nueva nota editable');
  };
  document.getElementById('reader-remove').onclick = () => {
    if (!state.activeReadDoc) return;
    const target = state.activeReadDoc;
    askConfirm({
      title: '¿Quitar documento de la lista?',
      message: `Se quitará "${target.name}" de tu lista de lectura en Velt. El archivo original en tu disco NO se borrará.`,
      confirmLabel: 'Quitar de la lista',
      onConfirm: async () => {
        const api = getAPI();
        if (!api) return;
        const nextDocs = await api.RemoveSavedDoc(target.path);
        state.settings.saved_docs = Array.isArray(nextDocs) ? nextDocs : [];
        state.activeReadDoc = null;
        if (state.settings.saved_docs.length) {
          await loadSavedDoc(state.settings.saved_docs[0].path);
        } else {
          renderAll();
        }
        showToast('Documento quitado de la lista');
      }
    });
  };
  document.getElementById('set-global-hotkey').onchange = (e) => { persistSettings({ global_hotkey: e.target.value }); showToast('Atajo actualizado'); };

  document.getElementById('btn-toggle-secrets').onclick = () => { state.secretsVisible = !state.secretsVisible; renderSettings(); };
  document.getElementById('btn-regen-token').onclick = async () => {
    const api = getAPI();
    if (!api) return;
    try { await api.RegenerateBridgeToken(); showToast('Token regenerado'); await refreshBridge(); } catch (e) { showToast(String(e)); }
  };
  document.getElementById('btn-save-bridge').onclick = async () => {
    const api = getAPI();
    if (!api) return;
    try {
      await api.SaveBridgeConfig(
        document.getElementById('cfg-http-enabled').checked,
        Number(document.getElementById('cfg-http-port').value) || 47891,
        document.getElementById('cfg-auto-copy').checked,
        document.getElementById('cfg-tg-token').value.trim(),
        Number(document.getElementById('cfg-tg-userid').value) || 0
      );
      document.getElementById('cfg-tg-token').value = '';
      showToast('Configuración del Puente guardada');
      await refreshBridge();
    } catch (err) {
      showToast(String(err || 'Error guardando Puente'));
    }
  };
  document.getElementById('bk-schedule').onchange = (e) => {
    document.getElementById('bk-custom-hours-wrap').classList.toggle('hidden', e.target.value !== 'custom_hours');
  };
  document.getElementById('btn-choose-bk-dir').onclick = async () => {
    const api = getAPI();
    if (!api) return;
    try {
      const dir = await api.ChooseBackupDirectory();
      if (dir) {
        document.getElementById('bk-target-dir').value = dir;
        showToast('Carpeta seleccionada');
      }
    } catch (e) { showToast(String(e)); }
  };
  document.getElementById('btn-open-bk-dir').onclick = async () => {
    const api = getAPI();
    if (!api) return;
    try { const msg = await api.OpenBackupDirectory(); showToast(msg || 'Carpeta abierta'); } catch (e) { showToast(String(e)); }
  };
  document.getElementById('btn-save-backup').onclick = async () => {
    const enabled = document.getElementById('bk-enabled').checked;
    const target_dir = document.getElementById('bk-target-dir').value.trim();
    const schedule = document.getElementById('bk-schedule').value;
    const custom_hours = Math.max(1, Math.min(720, Number(document.getElementById('bk-custom-hours').value) || 6));
    const include_db_copy = document.getElementById('bk-include-db').checked;
    if (enabled && !target_dir) {
      showToast('Elige primero una carpeta de respaldo');
      return;
    }
    await persistSettings({ backup: { enabled, target_dir, schedule, custom_hours, include_db_copy } });
    renderSettings();
    showToast('Programación de respaldo guardada');
  };
  document.getElementById('btn-run-backup').onclick = async () => {
    const api = getAPI();
    if (!api) return;
    try {
      // Save current directory/options first so "Respaldar ahora" uses what the user sees.
      const enabled = document.getElementById('bk-enabled').checked;
      const target_dir = document.getElementById('bk-target-dir').value.trim();
      const schedule = document.getElementById('bk-schedule').value;
      const custom_hours = Math.max(1, Math.min(720, Number(document.getElementById('bk-custom-hours').value) || 6));
      const include_db_copy = document.getElementById('bk-include-db').checked;
      await persistSettings({ backup: { enabled, target_dir, schedule, custom_hours, include_db_copy } });
      const res = await api.RunBackupNow();
      const s = await api.GetSettings();
      if (s) state.settings = s;
      renderSettings();
      showToast(`Respaldo completado: ${res.count} notas`);
    } catch (e) { showToast(String(e)); }
  };
  document.getElementById('btn-export-md').onclick = async () => {
    const api = getAPI();
    if (!api) return;
    try { const res = await api.ExportMarkdown(); showToast(`Exportadas ${res.count} notas a .md`); } catch (e) { showToast(String(e)); }
  };
  document.getElementById('btn-reset-settings').onclick = () => {
    askConfirm({
      title: '¿Restablecer ajustes?',
      message: 'Se restaurarán los temas, atajos y pestañas de grafos a sus valores por defecto. Tus notas no se borrarán.',
      confirmLabel: 'Restablecer',
      onConfirm: async () => {
        const api = getAPI();
        if (!api) return;
        state.settings = await api.ResetSettings();
        state.notesMode = state.settings.notes_view_mode || 'hub';
        applySettingsToUI();
        renderAll();
        showToast('Ajustes restablecidos');
      }
    });
  };

  document.getElementById('graph-zoom-in').onclick = () => { graphZoom = Math.min(2, graphZoom + 0.15); drawGraph(); };
  document.getElementById('graph-zoom-out').onclick = () => { graphZoom = Math.max(0.5, graphZoom - 0.15); drawGraph(); };
  document.getElementById('graph-reset').onclick = () => { graphZoom = 1; initGraphPositions(); drawGraph(); };
  document.getElementById('gp-open').onclick = () => { if (state.graphSelectedId) openNote(state.graphSelectedId, false); };

  // Delegated Clicks & Double Clicks
  document.addEventListener('click', async (e) => {
    const closeDlg = e.target.closest('[data-close-dlg]');
    if (closeDlg) { document.getElementById(closeDlg.dataset.closeDlg)?.close(); return; }

    const delGtab = e.target.closest('[data-del-gtab]');
    if (delGtab) {
      e.stopPropagation();
      const id = delGtab.dataset.delGtab;
      const targetTab = getGraphTabs().find(t => t.id === id);
      askConfirm({
        title: '¿Eliminar pestaña de grafo?',
        message: `¿Estás seguro de que deseas eliminar el grafo "${targetTab ? targetTab.name : ''}"? Tus notas seguirán intactas.`,
        confirmLabel: 'Eliminar grafo',
        onConfirm: async () => {
          const next = getGraphTabs().filter(t => t.id !== id);
          if (state.activeGraphTabId === id) state.activeGraphTabId = 'general';
          await persistSettings({ graph_tabs: next });
          showToast('Grafo eliminado');
          renderAll();
        }
      });
      return;
    }
    const gtab = e.target.closest('[data-gtab]');
    if (gtab) { state.activeGraphTabId = gtab.dataset.gtab; renderAll(); return; }

    const rmTag = e.target.closest('[data-remove-tag]');
    if (rmTag) {
      const n = state.notes.find(x => x.id === state.activeNoteId);
      if (n) {
        const esc = rmTag.dataset.removeTag.replace(/[.*+?^${}()|[\]\\]/g, '\\$&');
        n.content = (n.content || '').replace(new RegExp(`(^|\\s)#${esc}(?=\\s|$)`, 'gi'), ' ').replace(/\n{3,}/g, '\n\n').trim();
        n.tags = extractTags(n.content);
        queueSaveNote(n.id, n.content);
        renderEditor(false);
      }
      return;
    }

    const delRoute = e.target.closest('[data-del-route]');
    if (delRoute) {
      e.stopPropagation();
      const rid = Number(delRoute.dataset.delRoute);
      const sc = state.shortcuts.find(x => x.id === rid);
      askConfirm({
        title: '¿Eliminar ruta o comando?',
        message: `¿Estás seguro de que deseas eliminar "${sc ? sc.name : 'esta ruta'}"?`,
        confirmLabel: 'Eliminar ruta',
        onConfirm: async () => {
          const api = getAPI();
          if (api) { await api.DeleteShortcut(rid); showToast('Ruta eliminada'); await refreshState(); }
        }
      });
      return;
    }

    const b2n = e.target.closest('[data-bridge-to-note]');
    if (b2n) {
      const api = getAPI();
      if (api) { const note = await api.PromoteBridgeItemToNote(Number(b2n.dataset.bridgeToNote)); if (note) { showToast('Convertido en nota'); await refreshState(); openNote(note.id, false); } }
      return;
    }
    const bOpen = e.target.closest('[data-bridge-open]');
    if (bOpen) {
      const api = getAPI();
      if (api) { try { const msg = await api.OpenBridgeItemFile(Number(bOpen.dataset.bridgeOpen)); showToast(msg); } catch (err) { showToast(String(err)); } }
      return;
    }
    const bDel = e.target.closest('[data-bridge-del]');
    if (bDel) {
      const bid = Number(bDel.dataset.bridgeDel);
      askConfirm({
        title: '¿Eliminar elemento del Puente?',
        message: '¿Estás seguro de que deseas eliminar este mensaje de la bandeja del Puente?',
        confirmLabel: 'Eliminar',
        onConfirm: async () => {
          const api = getAPI();
          if (api) { await api.DeleteBridgeItem(bid); showToast('Elemento eliminado'); await refreshBridge(); }
        }
      });
      return;
    }

    const openBtn = e.target.closest('[data-open-note]');
    if (openBtn) { openNote(Number(openBtn.dataset.openNote), false); return; }

    const streamTag = e.target.closest('[data-stream-tag]');
    if (streamTag) { state.streamTag = streamTag.dataset.streamTag || null; renderStream(); return; }

    const cmdPick = e.target.closest('[data-cmd-pick]');
    if (cmdPick) { cmdDialog.close(); openNote(Number(cmdPick.dataset.cmdPick), false); return; }

    const gFocus = e.target.closest('[data-graph-focus]');
    if (gFocus) { state.graphSelectedId = Number(gFocus.dataset.graphFocus); drawGraph(); renderGraphPreview(); return; }

    const readDocBtn = e.target.closest('[data-read-doc]');
    if (readDocBtn) { loadSavedDoc(readDocBtn.dataset.readDoc); return; }

    const restoreBtn = e.target.closest('[data-restore-note]');
    if (restoreBtn) {
      const api = getAPI();
      if (api) {
        await api.RestoreNote(Number(restoreBtn.dataset.restoreNote));
        showToast('Nota restaurada');
        await refreshState();
      }
      return;
    }

    const permDelBtn = e.target.closest('[data-perm-del-note]');
    if (permDelBtn) {
      const nid = Number(permDelBtn.dataset.permDelNote);
      const target = state.trashNotes.find(x => x.id === nid);
      askConfirm({
        title: '¿Eliminar definitivamente?',
        message: `¿Borrar "${target ? target.title : 'esta nota'}" de forma permanente? Ya no podrás recuperarla.`,
        confirmLabel: 'Borrar definitivo',
        onConfirm: async () => {
          const api = getAPI();
          if (api) {
            await api.PermanentDeleteNote(nid);
            showToast('Nota eliminada definitivamente');
            await refreshState();
          }
        }
      });
    }
  });

  document.addEventListener('dblclick', async (e) => {
    const card = e.target.closest('[data-run-route]');
    if (!card) return;
    const api = getAPI();
    if (!api) return;
    try {
      const msg = await api.RunShortcut(Number(card.dataset.runRoute));
      showToast(msg || 'Ejecutado');
    } catch (err) {
      showToast(String(err || 'Error al abrir ruta'));
    }
  });

  // Keyboard Shortcuts
  cmdInput.addEventListener('input', () => { state.cmdIndex = 0; renderCmdPalette(); });
  cmdInput.addEventListener('keydown', (e) => {
    const m = getCmdMatches();
    if (e.key === 'ArrowDown') { e.preventDefault(); state.cmdIndex = (state.cmdIndex + 1) % Math.max(1, m.length); renderCmdPalette(); }
    else if (e.key === 'ArrowUp') { e.preventDefault(); state.cmdIndex = (state.cmdIndex - 1 + m.length) % Math.max(1, m.length); renderCmdPalette(); }
    else if (e.key === 'Enter' && m[state.cmdIndex]) { e.preventDefault(); cmdDialog.close(); openNote(m[state.cmdIndex].id, false); }
  });

  window.addEventListener('keydown', (e) => {
    const ctrl = e.ctrlKey || e.metaKey;
    if (ctrl && e.key.toLowerCase() === 'k') {
      e.preventDefault();
      if (cmdDialog.open) cmdDialog.close(); else openCmdPalette();
    } else if (ctrl && e.key.toLowerCase() === 'n') {
      e.preventDefault();
      createNewNote('', true);
    } else if (ctrl && e.key === '1') {
      e.preventDefault(); document.getElementById('rail-notes').click();
    } else if (ctrl && e.key === '2') {
      e.preventDefault(); document.getElementById('rail-graph').click();
    } else if (ctrl && e.key === '3') {
      e.preventDefault(); document.getElementById('rail-routes').click();
    } else if (ctrl && e.key === '4') {
      e.preventDefault(); document.getElementById('rail-bridge').click();
    } else if (ctrl && e.key === '5') {
      e.preventDefault(); document.getElementById('rail-reader').click();
    } else if (e.key === 'Escape' && !document.querySelector('dialog[open]')) {
      if (state.section === 'notes' && state.editorOpen && state.notesMode !== 'focus') {
        state.editorOpen = false;
        renderAll();
      } else {
        const api = getAPI();
        if (api) api.HideWindow();
      }
    }
  });

  // ---------- Bootstrap ----------
  async function init() {
    const api = getAPI();
    if (api) {
      try {
        const [settings, meta] = await Promise.all([api.GetSettings(), api.GetMeta()]);
        if (settings) state.settings = settings;
        if (meta) state.meta = meta;
        state.notesMode = state.settings.notes_view_mode || 'hub';
        const defTab = state.settings.default_tab || 'notes';
        state.section = defTab === 'shortcuts' ? 'routes' : defTab;
        if (state.section === 'notes' && state.notesMode === 'focus') state.editorOpen = true;
      } catch (_) {}
    }
    applySettingsToUI();
    await refreshState();
    await refreshBridge();

    if (window.runtime && typeof window.runtime.EventsOn === 'function') {
      window.runtime.EventsOn('bridge-updated', () => {
        refreshBridge();
        refreshState();
      });
      window.runtime.EventsOn('quick-show', () => {
        if (state.section === 'notes' && state.notesMode === 'hub' && !state.editorOpen) {
          document.getElementById('hub-quick-title')?.focus();
        }
      });
      window.runtime.EventsOn('tray-new-note', () => {
        state.section = 'notes';
        state.notesMode = 'hub';
        state.editorOpen = false;
        renderAll();
        setTimeout(() => document.getElementById('hub-quick-title')?.focus(), 40);
      });
      window.runtime.EventsOn('backup-updated', async () => {
        const api = getAPI();
        if (!api) return;
        try {
          const s = await api.GetSettings();
          if (s) {
            state.settings = s;
            if (state.section === 'settings' && state.settingsTab === 'data') renderSettings();
          }
        } catch (_) {}
      });
    }
  }

  init();
})();
