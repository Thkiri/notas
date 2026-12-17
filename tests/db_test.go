package tests

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"secondbrain/internal/db"
)

func TestExtractTags(t *testing.T) {
	tags := db.ExtractTags("Hola #Idea #Aiko #idea #dev-1 #español no#pegar #123")
	want := []string{"idea", "aiko", "dev-1", "español", "123"}
	if len(tags) != len(want) {
		t.Fatalf("got %v, want %v", tags, want)
	}
	for i := range want {
		if tags[i] != want[i] {
			t.Fatalf("index %d: got %q, want %q", i, tags[i], want[i])
		}
	}
	if len(db.ExtractTags("")) != 0 {
		t.Fatalf("expected empty tags for empty string")
	}
}

func TestDeriveTitle(t *testing.T) {
	if got := db.DeriveTitle("   \n\n###   Mi Nota  \nsegunda"); got != "Mi Nota" {
		t.Fatalf("got %q, want 'Mi Nota'", got)
	}
	if got := db.DeriveTitle("   \n   "); got != "Sin título" {
		t.Fatalf("got %q, want 'Sin título'", got)
	}
	longLine := strings.Repeat("a", 120)
	if got := db.DeriveTitle(longLine); len([]rune(got)) != 80 {
		t.Fatalf("expected title truncated to 80 runes, got %d", len([]rune(got)))
	}
}

func TestNotesCRUDAndSearch(t *testing.T) {
	dir := t.TempDir()
	notesDB, err := db.OpenNotesDB(filepath.Join(dir, "notes.db"))
	if err != nil {
		t.Fatalf("OpenNotesDB failed: %v", err)
	}
	defer notesDB.Close()

	// Seeded note exists
	initial, err := notesDB.ListNotes("", "")
	if err != nil || len(initial) != 1 {
		t.Fatalf("expected 1 seeded note, got %d (err=%v)", len(initial), err)
	}

	// CreateNote
	n, err := notesDB.CreateNote("# Proyecto Aiko\nNotas clave #aiko #go", false)
	if err != nil || n == nil || n.ID == 0 {
		t.Fatalf("CreateNote failed: %v", err)
	}
	if n.Title != "Proyecto Aiko" || n.Pinned {
		t.Fatalf("unexpected note fields: %+v", n)
	}

	// GetNote (found & not found)
	got, err := notesDB.GetNote(n.ID)
	if err != nil || got == nil || got.ID != n.ID {
		t.Fatalf("GetNote failed: %v", err)
	}
	missing, err := notesDB.GetNote(999999)
	if err != nil || missing != nil {
		t.Fatalf("expected nil for missing note, got %+v (err=%v)", missing, err)
	}

	// UpdateNote
	updated, err := notesDB.UpdateNote(n.ID, "# Aiko DB\nTabla len_notes #aiko #sqlite")
	if err != nil || updated.Title != "Aiko DB" {
		t.Fatalf("UpdateNote failed: %v", err)
	}

	// FTS5 Search + special characters (SQL / FTS injection resilience)
	found, err := notesDB.ListNotes("len_notes", "")
	if err != nil || len(found) != 1 || found[0].ID != n.ID {
		t.Fatalf("FTS search failed: got %d (err=%v)", len(found), err)
	}
	if _, err := notesDB.ListNotes(`" OR 1=1; DROP TABLE notes;-- *'^`, ""); err != nil {
		t.Fatalf("FTS query with special chars should not error: %v", err)
	}

	// Tag filter + ListTags
	byTag, err := notesDB.ListNotes("", "#sqlite")
	if err != nil || len(byTag) != 1 || byTag[0].ID != n.ID {
		t.Fatalf("tag filter failed: got %d (err=%v)", len(byTag), err)
	}
	tags, err := notesDB.ListTags()
	if err != nil || len(tags) == 0 {
		t.Fatalf("ListTags failed: %v", err)
	}

	// TogglePin (on and off)
	pinned, err := notesDB.TogglePin(n.ID)
	if err != nil || !pinned.Pinned {
		t.Fatalf("TogglePin ON failed: %+v (err=%v)", pinned, err)
	}
	unpinned, err := notesDB.TogglePin(n.ID)
	if err != nil || unpinned.Pinned {
		t.Fatalf("TogglePin OFF failed: %+v (err=%v)", unpinned, err)
	}

	// DeleteNote (existing & non-existing)
	deleted, err := notesDB.DeleteNote(n.ID)
	if err != nil || !deleted {
		t.Fatalf("DeleteNote failed: %v", err)
	}
	deletedAgain, err := notesDB.DeleteNote(n.ID)
	if err != nil || deletedAgain {
		t.Fatalf("expected false deleting already-deleted note")
	}
}

func TestExportMarkdownSanitization(t *testing.T) {
	dir := t.TempDir()
	notesDB, err := db.OpenNotesDB(filepath.Join(dir, "notes.db"))
	if err != nil {
		t.Fatalf("OpenNotesDB failed: %v", err)
	}
	defer notesDB.Close()

	// Unsafe path characters in title
	_, err = notesDB.CreateNote(`# ..\..\evil:name*?"<>|`, false)
	if err != nil {
		t.Fatalf("CreateNote failed: %v", err)
	}

	exportDir := filepath.Join(dir, "exports")
	res, err := notesDB.ExportMarkdown(exportDir)
	if err != nil || res.Count != 2 {
		t.Fatalf("ExportMarkdown failed: %+v (err=%v)", res, err)
	}

	entries, err := os.ReadDir(exportDir)
	if err != nil || len(entries) != 2 {
		t.Fatalf("expected 2 exported .md files, got %d (err=%v)", len(entries), err)
	}
	for _, entry := range entries {
		if !strings.HasSuffix(entry.Name(), ".md") {
			t.Fatalf("unexpected exported file: %s", entry.Name())
		}
	}
}

func TestShortcutsCRUD(t *testing.T) {
	dir := t.TempDir()
	notesDB, err := db.OpenNotesDB(filepath.Join(dir, "notes.db"))
	if err != nil {
		t.Fatalf("OpenNotesDB failed: %v", err)
	}
	defer notesDB.Close()

	// Validation: empty name or target rejected
	if _, err := notesDB.CreateShortcut("", "path", `C:\Temp`, ""); err == nil {
		t.Fatalf("expected error for empty shortcut name")
	}
	if _, err := notesDB.CreateShortcut("Test", "path", "   ", ""); err == nil {
		t.Fatalf("expected error for empty shortcut target")
	}

	// Unknown kind is rejected; invalid URL scheme is rejected
	if _, err := notesDB.CreateShortcut("Bad Kind", "invalid-kind", `C:\Aiko`, ""); err == nil {
		t.Fatalf("expected error for invalid shortcut kind")
	}
	if _, err := notesDB.CreateShortcut("Bad URL", "url", "javascript:alert(1)", ""); err == nil {
		t.Fatalf("expected error for non-http(s) URL")
	}

	// Valid path with empty category defaults to "general"
	sc, err := notesDB.CreateShortcut("Aiko Repo", "path", dir, "")
	if err != nil {
		t.Fatalf("CreateShortcut failed: %v", err)
	}
	if sc.Kind != "path" || sc.Category != "general" {
		t.Fatalf("unexpected defaults: %+v", sc)
	}
	gotSc, err := notesDB.GetShortcut(sc.ID)
	if err != nil || gotSc == nil || gotSc.ID != sc.ID {
		t.Fatalf("GetShortcut failed: %+v (err=%v)", gotSc, err)
	}

	// Search shortcuts
	found, err := notesDB.ListShortcuts("aiko")
	if err != nil || len(found) != 1 || found[0].ID != sc.ID {
		t.Fatalf("ListShortcuts filter failed: got %d (err=%v)", len(found), err)
	}

	// Delete shortcut
	ok, err := notesDB.DeleteShortcut(sc.ID)
	if err != nil || !ok {
		t.Fatalf("DeleteShortcut failed: %v", err)
	}
}

func TestTrash30Days(t *testing.T) {
	dir := t.TempDir()
	notesDB, err := db.OpenNotesDB(filepath.Join(dir, "trash.db"))
	if err != nil {
		t.Fatalf("OpenNotesDB failed: %v", err)
	}
	defer notesDB.Close()

	n, err := notesDB.CreateNote("# Nota recuperable\nContenido #temp", true)
	if err != nil || n == nil {
		t.Fatalf("CreateNote failed: %v", err)
	}

	// Soft delete moves note to Trash and hides it from ListNotes
	if ok, err := notesDB.DeleteNote(n.ID); err != nil || !ok {
		t.Fatalf("DeleteNote failed: %v", err)
	}
	active, _ := notesDB.ListNotes("recuperable", "")
	if len(active) != 0 {
		t.Fatalf("expected trashed note excluded from ListNotes, got %d", len(active))
	}
	trash, err := notesDB.ListTrashNotes()
	if err != nil || len(trash) != 1 || trash[0].ID != n.ID {
		t.Fatalf("expected 1 note in trash, got %+v (err=%v)", trash, err)
	}

	// RestoreNote brings it back to active notes
	restored, err := notesDB.RestoreNote(n.ID)
	if err != nil || restored == nil || restored.DeletedAt != "" {
		t.Fatalf("RestoreNote failed: %+v (err=%v)", restored, err)
	}
	activeAfter, _ := notesDB.ListNotes("recuperable", "")
	if len(activeAfter) != 1 {
		t.Fatalf("expected restored note in ListNotes, got %d", len(activeAfter))
	}

	// PermanentDeleteNote removes it completely
	if ok, err := notesDB.DeleteNote(n.ID); err != nil || !ok {
		t.Fatalf("second DeleteNote failed: %v", err)
	}
	if ok, err := notesDB.PermanentDeleteNote(n.ID); err != nil || !ok {
		t.Fatalf("PermanentDeleteNote failed: %v", err)
	}
	trashAfter, _ := notesDB.ListTrashNotes()
	if len(trashAfter) != 0 {
		t.Fatalf("expected empty trash after PermanentDeleteNote, got %d", len(trashAfter))
	}
}
