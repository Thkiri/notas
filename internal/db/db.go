package db

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"

	_ "modernc.org/sqlite"
)

var (
	tagRegex      = regexp.MustCompile(`(?i)(?:^|[^a-zA-Z0-9_])#([a-zA-Z0-9_\-áéíóúñÁÉÍÓÚÑ]+)`)
	unsafeFileRe  = regexp.MustCompile(`[<>:"/\\|?*]+`)
	ftsSanitizeRe = regexp.MustCompile(`["*'^]`)
)

type Note struct {
	ID        int64    `json:"id"`
	Title     string   `json:"title"`
	Content   string   `json:"content"`
	Tags      []string `json:"tags"`
	Pinned    bool     `json:"pinned"`
	CreatedAt string   `json:"created_at"`
	UpdatedAt string   `json:"updated_at"`
	DeletedAt string   `json:"deleted_at,omitempty"`
}

type Shortcut struct {
	ID        int64  `json:"id"`
	Name      string `json:"name"`
	Kind      string `json:"kind"` // "path", "command", "url"
	Target    string `json:"target"`
	Category  string `json:"category"`
	CreatedAt string `json:"created_at"`
}

type TagCount struct {
	Name  string `json:"name"`
	Count int    `json:"count"`
}

type AppState struct {
	Notes      []Note     `json:"notes"`
	TrashNotes []Note     `json:"trash_notes"`
	Tags       []TagCount `json:"tags"`
	Shortcuts  []Shortcut `json:"shortcuts"`
}

type ExportResult struct {
	Count int    `json:"count"`
	Path  string `json:"path"`
}

type BridgeItem struct {
	ID        int64  `json:"id"`
	Source    string `json:"source"` // "wifi", "telegram", "pc"
	Kind      string `json:"kind"`   // "text", "file"
	Content   string `json:"content"`
	FilePath  string `json:"file_path"`
	FileName  string `json:"file_name"`
	CreatedAt string `json:"created_at"`
}

type NotesDB struct {
	db   *sql.DB
	path string
}

func utcNowISO() string {
	return time.Now().UTC().Format(time.RFC3339)
}

func ExtractTags(text string) []string {
	matches := tagRegex.FindAllStringSubmatch(text, -1)
	seen := make(map[string]struct{}, len(matches))
	tags := make([]string, 0, len(matches))
	for _, m := range matches {
		if len(m) < 2 {
			continue
		}
		t := strings.ToLower(m[1])
		if _, ok := seen[t]; !ok {
			seen[t] = struct{}{}
			tags = append(tags, t)
		}
	}
	return tags
}

func DeriveTitle(content string) string {
	for _, line := range strings.Split(content, "\n") {
		cleaned := strings.TrimSpace(strings.TrimLeft(strings.TrimSpace(line), "#"))
		if cleaned != "" {
			runes := []rune(cleaned)
			if len(runes) > 80 {
				return string(runes[:80])
			}
			return cleaned
		}
	}
	return "Sin título"
}

func NormalizeShortcutKind(kind string) string {
	switch strings.ToLower(strings.TrimSpace(kind)) {
	case "path", "command", "url":
		return strings.ToLower(strings.TrimSpace(kind))
	default:
		return ""
	}
}

func ValidateShortcutTarget(kind, target string) (string, string, error) {
	k := NormalizeShortcutKind(kind)
	if k == "" {
		return "", "", fmt.Errorf("tipo de acceso no permitido: %q", kind)
	}
	t := strings.TrimSpace(target)
	if t == "" {
		return "", "", fmt.Errorf("objetivo vacío")
	}
	switch k {
	case "url":
		parsed, err := url.Parse(t)
		if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Host == "" {
			return "", "", fmt.Errorf("URL inválida: debe usar http:// o https:// con un host válido")
		}
	case "path":
		if strings.ContainsAny(t, "\r\n") {
			return "", "", fmt.Errorf("la ruta no puede contener saltos de línea")
		}
	case "command":
		if strings.ContainsAny(t, "\x00") {
			return "", "", fmt.Errorf("comando inválido")
		}
	}
	return k, t, nil
}

func OpenNotesDB(dbPath string) (*NotesDB, error) {
	if err := os.MkdirAll(filepath.Dir(dbPath), 0o755); err != nil {
		return nil, err
	}
	db, err := sql.Open("sqlite", dbPath)
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)

	n := &NotesDB{db: db, path: dbPath}
	if err := n.initSchema(); err != nil {
		_ = db.Close()
		return nil, err
	}
	_, _ = n.PurgeExpiredTrash(30)
	if err := n.seedIfEmpty(); err != nil {
		_ = db.Close()
		return nil, err
	}
	return n, nil
}

func (n *NotesDB) Path() string {
	return n.path
}

func (n *NotesDB) Close() error {
	if n.db != nil {
		return n.db.Close()
	}
	return nil
}

func (n *NotesDB) initSchema() error {
	schema := `
PRAGMA journal_mode=WAL;

CREATE TABLE IF NOT EXISTS notes (
	id INTEGER PRIMARY KEY AUTOINCREMENT,
	title TEXT NOT NULL DEFAULT 'Sin título',
	content TEXT NOT NULL DEFAULT '',
	tags TEXT NOT NULL DEFAULT '[]',
	pinned INTEGER NOT NULL DEFAULT 0,
	created_at TEXT NOT NULL,
	updated_at TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS shortcuts (
	id INTEGER PRIMARY KEY AUTOINCREMENT,
	name TEXT NOT NULL,
	kind TEXT NOT NULL DEFAULT 'path',
	target TEXT NOT NULL,
	category TEXT NOT NULL DEFAULT 'general',
	created_at TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS bridge_items (
	id INTEGER PRIMARY KEY AUTOINCREMENT,
	source TEXT NOT NULL DEFAULT 'wifi',
	kind TEXT NOT NULL DEFAULT 'text',
	content TEXT NOT NULL DEFAULT '',
	file_path TEXT NOT NULL DEFAULT '',
	file_name TEXT NOT NULL DEFAULT '',
	created_at TEXT NOT NULL
);

CREATE VIRTUAL TABLE IF NOT EXISTS notes_fts USING fts5(
	title,
	content,
	tags,
	content='notes',
	content_rowid='id'
);

CREATE TRIGGER IF NOT EXISTS notes_ai AFTER INSERT ON notes BEGIN
	INSERT INTO notes_fts(rowid, title, content, tags)
	VALUES (new.id, new.title, new.content, new.tags);
END;

CREATE TRIGGER IF NOT EXISTS notes_ad AFTER DELETE ON notes BEGIN
	INSERT INTO notes_fts(notes_fts, rowid, title, content, tags)
	VALUES ('delete', old.id, old.title, old.content, old.tags);
END;

CREATE TRIGGER IF NOT EXISTS notes_au AFTER UPDATE ON notes BEGIN
	INSERT INTO notes_fts(notes_fts, rowid, title, content, tags)
	VALUES ('delete', old.id, old.title, old.content, old.tags);
	INSERT INTO notes_fts(rowid, title, content, tags)
	VALUES (new.id, new.title, new.content, new.tags);
END;
`
	_, err := n.db.Exec(schema)
	if err != nil {
		return err
	}
	return n.ensureDeletedAtColumn()
}

func (n *NotesDB) ensureDeletedAtColumn() error {
	rows, err := n.db.Query("PRAGMA table_info(notes)")
	if err != nil {
		return err
	}
	hasCol := false
	for rows.Next() {
		var cid int
		var name, ctype string
		var notnull int
		var dflt sql.NullString
		var pk int
		if err := rows.Scan(&cid, &name, &ctype, &notnull, &dflt, &pk); err == nil && name == "deleted_at" {
			hasCol = true
		}
	}
	_ = rows.Close()
	if !hasCol {
		_, err = n.db.Exec("ALTER TABLE notes ADD COLUMN deleted_at TEXT NOT NULL DEFAULT ''")
		return err
	}
	return nil
}

func (n *NotesDB) seedIfEmpty() error {
	var count int
	if err := n.db.QueryRow("SELECT COUNT(*) FROM notes").Scan(&count); err != nil {
		return err
	}
	if count == 0 {
		welcome := "# Bienvenido a Second Brain (Go + Wails)\n\n" +
			"Notas rápidas + lanzador de rutas y comandos en un solo .exe.\n\n" +
			"Atajos rápidos:\n" +
			"- **Ctrl Derecho + Shift Derecho**: mostrar / ocultar desde cualquier app\n" +
			"- **Esc**: ocultar rápido (guardado automático)\n" +
			"- **Ctrl + N**: nueva nota\n" +
			"- **Ctrl + K**: buscar\n" +
			"- **Ctrl + M**: alternar vista previa Markdown\n\n" +
			"Usa etiquetas como #idea #todo #aiko para filtrar al instante.\n\n" +
			"- [ ] Agregar tus carpetas y comandos frecuentes en la pestaña Rutas\n" +
			"- [ ] Conectar estas tablas a la BD de Aiko\n"
		if _, err := n.CreateNote(welcome, true); err != nil {
			return err
		}
	}

	var scCount int
	if err := n.db.QueryRow("SELECT COUNT(*) FROM shortcuts").Scan(&scCount); err != nil {
		return err
	}
	if scCount == 0 {
		homeDir, err := os.UserHomeDir()
		if err == nil && homeDir != "" {
			_, _ = n.CreateShortcut("Carpeta Usuario", "path", homeDir, "sistema")
			_, _ = n.CreateShortcut("Carpeta Descargas", "path", filepath.Join(homeDir, "Downloads"), "sistema")
		}
	}
	return nil
}

func scanNote(rows *sql.Rows) (Note, error) {
	var note Note
	var tagsJSON string
	var pinnedInt int
	if err := rows.Scan(&note.ID, &note.Title, &note.Content, &tagsJSON, &pinnedInt, &note.CreatedAt, &note.UpdatedAt, &note.DeletedAt); err != nil {
		return note, err
	}
	note.Pinned = pinnedInt != 0
	note.Tags = []string{}
	_ = json.Unmarshal([]byte(tagsJSON), &note.Tags)
	if note.Tags == nil {
		note.Tags = []string{}
	}
	return note, nil
}

func (n *NotesDB) ListNotes(query, tag string) ([]Note, error) {
	query = strings.TrimSpace(query)
	tag = strings.ToLower(strings.TrimPrefix(strings.TrimSpace(tag), "#"))

	var rows *sql.Rows
	var err error

	if query != "" {
		rawTokens := strings.Fields(query)
		tokens := make([]string, 0, len(rawTokens))
		for _, t := range rawTokens {
			clean := ftsSanitizeRe.ReplaceAllString(t, "")
			if clean != "" {
				tokens = append(tokens, fmt.Sprintf(`"%s"*`, clean))
			}
		}
		if len(tokens) > 0 {
			ftsExpr := strings.Join(tokens, " AND ")
			rows, err = n.db.Query(`
				SELECT n.id, n.title, n.content, n.tags, n.pinned, n.created_at, n.updated_at, n.deleted_at
				FROM notes n
				JOIN notes_fts f ON n.id = f.rowid
				WHERE notes_fts MATCH ? AND n.deleted_at = ''
				ORDER BY n.pinned DESC, n.updated_at DESC
			`, ftsExpr)
		}
	}

	if rows == nil && err == nil {
		rows, err = n.db.Query(`
			SELECT id, title, content, tags, pinned, created_at, updated_at, deleted_at
			FROM notes
			WHERE deleted_at = ''
			ORDER BY pinned DESC, updated_at DESC
		`)
	}
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	notes := make([]Note, 0)
	for rows.Next() {
		note, err := scanNote(rows)
		if err != nil {
			return nil, err
		}
		if tag != "" {
			matched := false
			for _, t := range note.Tags {
				if t == tag {
					matched = true
					break
				}
			}
			if !matched {
				continue
			}
		}
		notes = append(notes, note)
	}
	return notes, rows.Err()
}

func (n *NotesDB) ListTags() ([]TagCount, error) {
	rows, err := n.db.Query("SELECT tags FROM notes WHERE deleted_at = ''")
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	counts := make(map[string]int)
	for rows.Next() {
		var tagsJSON string
		if err := rows.Scan(&tagsJSON); err != nil {
			return nil, err
		}
		var tags []string
		_ = json.Unmarshal([]byte(tagsJSON), &tags)
		for _, t := range tags {
			counts[t]++
		}
	}

	result := make([]TagCount, 0, len(counts))
	for name, count := range counts {
		result = append(result, TagCount{Name: name, Count: count})
	}
	sort.Slice(result, func(i, j int) bool {
		if result[i].Count != result[j].Count {
			return result[i].Count > result[j].Count
		}
		return result[i].Name < result[j].Name
	})
	return result, rows.Err()
}

func (n *NotesDB) GetNote(id int64) (*Note, error) {
	rows, err := n.db.Query(`
		SELECT id, title, content, tags, pinned, created_at, updated_at, deleted_at
		FROM notes WHERE id = ?
	`, id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	if !rows.Next() {
		return nil, nil
	}
	note, err := scanNote(rows)
	if err != nil {
		return nil, err
	}
	return &note, nil
}

func (n *NotesDB) CreateNote(content string, pinned bool) (*Note, error) {
	now := utcNowISO()
	title := DeriveTitle(content)
	tagsBytes, _ := json.Marshal(ExtractTags(content))
	pinnedInt := 0
	if pinned {
		pinnedInt = 1
	}

	res, err := n.db.Exec(`
		INSERT INTO notes (title, content, tags, pinned, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?)
	`, title, content, string(tagsBytes), pinnedInt, now, now)
	if err != nil {
		return nil, err
	}
	id, err := res.LastInsertId()
	if err != nil {
		return nil, err
	}
	return n.GetNote(id)
}

func (n *NotesDB) UpdateNote(id int64, content string) (*Note, error) {
	now := utcNowISO()
	title := DeriveTitle(content)
	tagsBytes, _ := json.Marshal(ExtractTags(content))

	_, err := n.db.Exec(`
		UPDATE notes
		SET title = ?, content = ?, tags = ?, updated_at = ?
		WHERE id = ?
	`, title, content, string(tagsBytes), now, id)
	if err != nil {
		return nil, err
	}
	return n.GetNote(id)
}

func (n *NotesDB) TogglePin(id int64) (*Note, error) {
	_, err := n.db.Exec(`
		UPDATE notes
		SET pinned = CASE WHEN pinned = 1 THEN 0 ELSE 1 END
		WHERE id = ?
	`, id)
	if err != nil {
		return nil, err
	}
	return n.GetNote(id)
}

// DeleteNote moves a note to Trash (soft delete for 30 days).
func (n *NotesDB) DeleteNote(id int64) (bool, error) {
	now := utcNowISO()
	res, err := n.db.Exec("UPDATE notes SET deleted_at = ?, pinned = 0 WHERE id = ? AND deleted_at = ''", now, id)
	if err != nil {
		return false, err
	}
	affected, err := res.RowsAffected()
	return affected > 0, err
}

func (n *NotesDB) ListTrashNotes() ([]Note, error) {
	rows, err := n.db.Query(`
		SELECT id, title, content, tags, pinned, created_at, updated_at, deleted_at
		FROM notes
		WHERE deleted_at != ''
		ORDER BY deleted_at DESC
	`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	notes := make([]Note, 0)
	for rows.Next() {
		note, err := scanNote(rows)
		if err != nil {
			return nil, err
		}
		notes = append(notes, note)
	}
	return notes, rows.Err()
}

func (n *NotesDB) RestoreNote(id int64) (*Note, error) {
	res, err := n.db.Exec("UPDATE notes SET deleted_at = '' WHERE id = ? AND deleted_at != ''", id)
	if err != nil {
		return nil, err
	}
	affected, err := res.RowsAffected()
	if err != nil || affected == 0 {
		return nil, err
	}
	return n.GetNote(id)
}

func (n *NotesDB) PermanentDeleteNote(id int64) (bool, error) {
	res, err := n.db.Exec("DELETE FROM notes WHERE id = ?", id)
	if err != nil {
		return false, err
	}
	affected, err := res.RowsAffected()
	return affected > 0, err
}

func (n *NotesDB) EmptyTrash() (int64, error) {
	res, err := n.db.Exec("DELETE FROM notes WHERE deleted_at != ''")
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}

func (n *NotesDB) PurgeExpiredTrash(days int) (int64, error) {
	if days <= 0 {
		days = 30
	}
	cutoff := time.Now().UTC().AddDate(0, 0, -days).Format(time.RFC3339)
	res, err := n.db.Exec("DELETE FROM notes WHERE deleted_at != '' AND deleted_at < ?", cutoff)
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}

// --- Shortcuts (Rutas, Comandos, URLs) ---

func (n *NotesDB) GetShortcut(id int64) (*Shortcut, error) {
	row := n.db.QueryRow(`
		SELECT id, name, kind, target, category, created_at
		FROM shortcuts WHERE id = ?
	`, id)
	var s Shortcut
	if err := row.Scan(&s.ID, &s.Name, &s.Kind, &s.Target, &s.Category, &s.CreatedAt); err != nil {
		if err == sql.ErrNoRows {
			return nil, nil
		}
		return nil, err
	}
	return &s, nil
}

func (n *NotesDB) ListShortcuts(query string) ([]Shortcut, error) {
	query = strings.ToLower(strings.TrimSpace(query))
	rows, err := n.db.Query(`
		SELECT id, name, kind, target, category, created_at
		FROM shortcuts
		ORDER BY category ASC, name ASC
	`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	items := make([]Shortcut, 0)
	for rows.Next() {
		var s Shortcut
		if err := rows.Scan(&s.ID, &s.Name, &s.Kind, &s.Target, &s.Category, &s.CreatedAt); err != nil {
			return nil, err
		}
		if k := NormalizeShortcutKind(s.Kind); k != "" {
			s.Kind = k
		} else {
			s.Kind = "unknown"
		}
		if query != "" {
			haystack := strings.ToLower(s.Name + " " + s.Target + " " + s.Category + " " + s.Kind)
			if !strings.Contains(haystack, query) {
				continue
			}
		}
		items = append(items, s)
	}
	return items, rows.Err()
}

func (n *NotesDB) CreateShortcut(name, kind, target, category string) (*Shortcut, error) {
	name = strings.TrimSpace(name)
	target = strings.TrimSpace(target)
	if name == "" || target == "" {
		return nil, fmt.Errorf("nombre y ruta/comando son obligatorios")
	}
	k := NormalizeShortcutKind(kind)
	if k == "" {
		return nil, fmt.Errorf("tipo de acceso inválido: %q (usa path, command o url)", kind)
	}
	if _, _, err := ValidateShortcutTarget(k, target); err != nil {
		return nil, err
	}
	category = strings.ToLower(strings.TrimSpace(category))
	if category == "" {
		category = "general"
	}
	now := utcNowISO()
	res, err := n.db.Exec(`
		INSERT INTO shortcuts (name, kind, target, category, created_at)
		VALUES (?, ?, ?, ?, ?)
	`, name, k, target, category, now)
	if err != nil {
		return nil, err
	}
	id, err := res.LastInsertId()
	if err != nil {
		return nil, err
	}
	return &Shortcut{
		ID:        id,
		Name:      name,
		Kind:      k,
		Target:    target,
		Category:  category,
		CreatedAt: now,
	}, nil
}

func (n *NotesDB) DeleteShortcut(id int64) (bool, error) {
	res, err := n.db.Exec("DELETE FROM shortcuts WHERE id = ?", id)
	if err != nil {
		return false, err
	}
	affected, err := res.RowsAffected()
	return affected > 0, err
}

// --- Bridge Items (Puente PC <-> Celular) ---

func (n *NotesDB) AddBridgeItem(source, kind, content, filePath, fileName string) (*BridgeItem, error) {
	source = strings.ToLower(strings.TrimSpace(source))
	if source != "wifi" && source != "telegram" && source != "pc" {
		source = "wifi"
	}
	kind = strings.ToLower(strings.TrimSpace(kind))
	if kind != "text" && kind != "file" {
		kind = "text"
	}
	now := utcNowISO()
	res, err := n.db.Exec(`
		INSERT INTO bridge_items (source, kind, content, file_path, file_name, created_at)
		VALUES (?, ?, ?, ?, ?, ?)
	`, source, kind, content, filePath, fileName, now)
	if err != nil {
		return nil, err
	}
	id, err := res.LastInsertId()
	if err != nil {
		return nil, err
	}
	return &BridgeItem{
		ID:        id,
		Source:    source,
		Kind:      kind,
		Content:   content,
		FilePath:  filePath,
		FileName:  fileName,
		CreatedAt: now,
	}, nil
}

func (n *NotesDB) ListBridgeItems(limit int) ([]BridgeItem, error) {
	if limit <= 0 || limit > 500 {
		limit = 100
	}
	rows, err := n.db.Query(`
		SELECT id, source, kind, content, file_path, file_name, created_at
		FROM bridge_items
		ORDER BY id DESC
		LIMIT ?
	`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	items := make([]BridgeItem, 0)
	for rows.Next() {
		var item BridgeItem
		if err := rows.Scan(&item.ID, &item.Source, &item.Kind, &item.Content, &item.FilePath, &item.FileName, &item.CreatedAt); err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	return items, rows.Err()
}

func (n *NotesDB) GetBridgeItem(id int64) (*BridgeItem, error) {
	row := n.db.QueryRow(`
		SELECT id, source, kind, content, file_path, file_name, created_at
		FROM bridge_items WHERE id = ?
	`, id)
	var item BridgeItem
	if err := row.Scan(&item.ID, &item.Source, &item.Kind, &item.Content, &item.FilePath, &item.FileName, &item.CreatedAt); err != nil {
		if err == sql.ErrNoRows {
			return nil, nil
		}
		return nil, err
	}
	return &item, nil
}

func (n *NotesDB) DeleteBridgeItem(id int64) (bool, error) {
	res, err := n.db.Exec("DELETE FROM bridge_items WHERE id = ?", id)
	if err != nil {
		return false, err
	}
	affected, err := res.RowsAffected()
	return affected > 0, err
}

func (n *NotesDB) ExportMarkdown(exportDir string) (ExportResult, error) {
	if err := os.MkdirAll(exportDir, 0o755); err != nil {
		return ExportResult{}, err
	}
	notes, err := n.ListNotes("", "")
	if err != nil {
		return ExportResult{}, err
	}

	absExportDir, err := filepath.Abs(exportDir)
	if err != nil {
		return ExportResult{}, err
	}
	exported := 0
	for _, note := range notes {
		safeTitle := unsafeFileRe.ReplaceAllString(note.Title, "_")
		safeTitle = strings.ReplaceAll(safeTitle, "..", "_")
		safeTitle = strings.Trim(strings.TrimSpace(safeTitle), ".")
		if safeTitle == "" {
			safeTitle = fmt.Sprintf("nota_%d", note.ID)
		}
		runes := []rune(safeTitle)
		if len(runes) > 50 {
			safeTitle = string(runes[:50])
		}
		filename := fmt.Sprintf("%03d_%s.md", note.ID, safeTitle)
		outPath := filepath.Clean(filepath.Join(absExportDir, filename))
		if !strings.HasPrefix(outPath, absExportDir+string(os.PathSeparator)) {
			return ExportResult{}, fmt.Errorf("ruta de exportación inválida: %s", filename)
		}
		titleJSON, _ := json.Marshal(note.Title)
		tagsJSON, _ := json.Marshal(note.Tags)
		frontmatter := fmt.Sprintf(
			"---\nid: %d\ntitle: %s\ntags: %s\npinned: %t\ncreated_at: %s\nupdated_at: %s\n---\n\n",
			note.ID, string(titleJSON), string(tagsJSON), note.Pinned, note.CreatedAt, note.UpdatedAt,
		)
		if err := os.WriteFile(outPath, []byte(frontmatter+note.Content), 0o600); err != nil {
			return ExportResult{}, err
		}
		exported++
	}
	return ExportResult{Count: exported, Path: exportDir}, nil
}
