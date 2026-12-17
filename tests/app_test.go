package tests

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"secondbrain/internal/app"
	"secondbrain/internal/db"
)

func TestAppMethodsAndSecurityValidation(t *testing.T) {
	dir := t.TempDir()
	notesDB, err := db.OpenNotesDB(filepath.Join(dir, "app.db"))
	if err != nil {
		t.Fatalf("OpenNotesDB failed: %v", err)
	}
	defer notesDB.Close()

	var openedTargets []string
	var executedCmds []string
	confirmDecision := false

	application := app.NewAppForTest(
		notesDB,
		filepath.Join(dir, "exports"),
		func(target string) error {
			openedTargets = append(openedTargets, target)
			return nil
		},
		func(command string) error {
			executedCmds = append(executedCmds, command)
			return nil
		},
		func(name, command string) (bool, error) {
			return confirmDecision, nil
		},
	)

	// GetMeta
	meta := application.GetMeta()
	if meta["backend"] != "go-wails" || meta["hotkey"] == "" {
		t.Fatalf("unexpected meta: %+v", meta)
	}

	// GetState
	st, err := application.GetState("", "")
	if err != nil || len(st.Notes) == 0 || len(st.Shortcuts) == 0 {
		t.Fatalf("GetState failed: %+v (err=%v)", st, err)
	}

	// App Note CRUD wrappers
	n, err := application.CreateNote("# App Test\n#tag1")
	if err != nil || n == nil {
		t.Fatalf("app.CreateNote failed: %v", err)
	}
	u, err := application.UpdateNote(n.ID, "# App Updated\n#tag2")
	if err != nil || u.Title != "App Updated" {
		t.Fatalf("app.UpdateNote failed: %v", err)
	}
	p, err := application.TogglePin(n.ID)
	if err != nil || !p.Pinned {
		t.Fatalf("app.TogglePin failed: %v", err)
	}
	exp, err := application.ExportMarkdown()
	if err != nil || exp.Count < 2 {
		t.Fatalf("app.ExportMarkdown failed: %+v (err=%v)", exp, err)
	}
	del, err := application.DeleteNote(n.ID)
	if err != nil || !del {
		t.Fatalf("app.DeleteNote failed: %v", err)
	}

	// App Shortcut CRUD & RunShortcut(id) policy tests
	scURL, err := application.CreateShortcut("Docs", "url", "https://example.com/?a=1&b=2", "web")
	if err != nil || scURL == nil {
		t.Fatalf("app.CreateShortcut URL failed: %v", err)
	}
	if _, err := application.RunShortcut(scURL.ID); err != nil {
		t.Fatalf("RunShortcut(URL) failed: %v", err)
	}
	if len(openedTargets) != 1 || openedTargets[0] != "https://example.com/?a=1&b=2" {
		t.Fatalf("expected URL passed to openFn, got %v", openedTargets)
	}

	// Path must exist on disk; directories open directly, files require confirmation
	scMissingPath, err := application.CreateShortcut("Missing", "path", filepath.Join(dir, "no_existe_123"), "test")
	if err != nil {
		t.Fatalf("CreateShortcut missing path failed: %v", err)
	}
	if _, err := application.RunShortcut(scMissingPath.ID); err == nil {
		t.Fatalf("expected error running non-existent path")
	}

	scDir, err := application.CreateShortcut("Temp Dir", "path", dir, "test")
	if err != nil {
		t.Fatalf("CreateShortcut dir failed: %v", err)
	}
	confirmDecision = false
	if _, err := application.RunShortcut(scDir.ID); err != nil {
		t.Fatalf("expected directory to open directly without confirmation: %v", err)
	}

	sampleFile := filepath.Join(dir, "script.bat")
	if err := os.WriteFile(sampleFile, []byte("echo hi"), 0o600); err != nil {
		t.Fatalf("write sample file failed: %v", err)
	}
	scFile, err := application.CreateShortcut("Batch File", "path", sampleFile, "test")
	if err != nil {
		t.Fatalf("CreateShortcut file failed: %v", err)
	}
	confirmDecision = false
	fileMsg, err := application.RunShortcut(scFile.ID)
	if err != nil || fileMsg != "Apertura cancelada" {
		t.Fatalf("expected file launch blocked when confirmation declined: msg=%q err=%v", fileMsg, err)
	}
	confirmDecision = true
	if _, err := application.RunShortcut(scFile.ID); err != nil {
		t.Fatalf("expected file launch allowed when confirmed: %v", err)
	}

	// Command requires native confirmation
	scCmd, err := application.CreateShortcut("Check Go", "command", "go version", "dev")
	if err != nil {
		t.Fatalf("CreateShortcut command failed: %v", err)
	}
	confirmDecision = false
	msg, err := application.RunShortcut(scCmd.ID)
	if err != nil || msg != "Ejecución cancelada" || len(executedCmds) != 0 {
		t.Fatalf("expected command blocked when confirmation declined: msg=%q err=%v cmds=%v", msg, err, executedCmds)
	}
	confirmDecision = true
	if _, err := application.RunShortcut(scCmd.ID); err != nil || len(executedCmds) != 1 {
		t.Fatalf("expected command executed when confirmed: err=%v cmds=%v", err, executedCmds)
	}

	// Unknown shortcut ID rejected
	if _, err := application.RunShortcut(999999); err == nil {
		t.Fatalf("expected error for unknown shortcut ID")
	}

	list, err := application.ListShortcuts("docs")
	if err != nil || len(list) != 1 {
		t.Fatalf("app.ListShortcuts failed: %v", err)
	}
	delSc, err := application.DeleteShortcut(scURL.ID)
	if err != nil || !delSc {
		t.Fatalf("app.DeleteShortcut failed: %v", err)
	}

	// Security validation on shortcut targets
	if _, _, err := db.ValidateShortcutTarget("path", "   "); err == nil {
		t.Fatalf("expected error for empty target")
	}
	if _, _, err := db.ValidateShortcutTarget("unknown", "calc"); err == nil {
		t.Fatalf("expected error for unknown kind")
	}
	if _, _, err := db.ValidateShortcutTarget("url", "javascript:alert(1)"); err == nil {
		t.Fatalf("expected error for non-http(s) URL scheme")
	}
	if _, _, err := db.ValidateShortcutTarget("url", "file:///C:/Windows/System32/calc.exe"); err == nil {
		t.Fatalf("expected error for file:// scheme when kind=url")
	}
	k, target, err := db.ValidateShortcutTarget("url", "https://example.com/?a=1&b=2")
	if err != nil || k != "url" || target != "https://example.com/?a=1&b=2" {
		t.Fatalf("expected valid https URL with & to pass: %v", err)
	}

	// Hide/Show with nil ctx should fail safely without panicking
	if application.HideWindow() || application.ShowWindow() {
		t.Fatalf("expected false when Wails context is nil")
	}

	// UserSettings save, reload, normalization, and reset
	custom := app.DefaultSettings()
	custom.GlobalHotkey = "alt+space"
	custom.ThemeTemplate = "win11"
	custom.Tabs["bridge"] = false
	custom.DefaultTab = "bridge" // should fall back to "notes" since bridge tab is hidden
	custom.Buttons["export"] = false
	custom.Keybindings["new_note"] = "" // disabled shortcut
	custom.Keybindings["hide"] = "Ctrl+Q"

	saved, err := application.SaveSettings(custom)
	if err != nil {
		t.Fatalf("SaveSettings failed: %v", err)
	}
	if saved.GlobalHotkey != "alt+space" || saved.DefaultTab != "notes" || saved.Buttons["export"] || saved.Keybindings["new_note"] != "" || saved.Keybindings["hide"] != "Ctrl+Q" {
		t.Fatalf("unexpected saved settings: %+v", saved)
	}
	if metaAfter := application.GetMeta(); metaAfter["hotkey"] != "Alt + Espacio" {
		t.Fatalf("expected updated hotkey label in meta, got %q", metaAfter["hotkey"])
	}
	reset, err := application.ResetSettings()
	if err != nil || reset.GlobalHotkey != "rctrl+rshift" || !reset.Buttons["export"] || reset.Keybindings["new_note"] != "Ctrl+N" {
		t.Fatalf("ResetSettings failed: %+v (err=%v)", reset, err)
	}
}

func TestProgrammableBackup(t *testing.T) {
	dir := t.TempDir()
	notesDB, err := db.OpenNotesDB(filepath.Join(dir, "notes.db"))
	if err != nil {
		t.Fatalf("OpenNotesDB failed: %v", err)
	}
	defer notesDB.Close()

	application := app.NewAppForTest(notesDB, filepath.Join(dir, "exports"), nil, nil, nil)
	if _, err := application.CreateNote("# Nota de prueba\n\nContenido para respaldo #backup"); err != nil {
		t.Fatalf("CreateNote failed: %v", err)
	}

	// Schedule interval calculations
	cases := []struct {
		cfg  app.BackupConfig
		want time.Duration
	}{
		{app.BackupConfig{Enabled: false, Schedule: "daily"}, 0},
		{app.BackupConfig{Enabled: true, Schedule: "off"}, 0},
		{app.BackupConfig{Enabled: true, Schedule: "custom_hours", CustomHours: 4}, 4 * time.Hour},
		{app.BackupConfig{Enabled: true, Schedule: "daily"}, 24 * time.Hour},
		{app.BackupConfig{Enabled: true, Schedule: "every_2d"}, 48 * time.Hour},
		{app.BackupConfig{Enabled: true, Schedule: "every_5d"}, 5 * 24 * time.Hour},
		{app.BackupConfig{Enabled: true, Schedule: "weekly"}, 7 * 24 * time.Hour},
		{app.BackupConfig{Enabled: true, Schedule: "monthly"}, 30 * 24 * time.Hour},
	}
	for _, tc := range cases {
		if got := app.BackupIntervalDuration(tc.cfg); got != tc.want {
			t.Fatalf("BackupIntervalDuration(%+v) = %v, want %v", tc.cfg, got, tc.want)
		}
	}

	backupTarget := filepath.Join(dir, "drive_backup")
	s := application.GetSettings()
	s.Backup = app.BackupConfig{
		Enabled:       true,
		TargetDir:     backupTarget,
		Schedule:      "every_2d",
		CustomHours:   6,
		IncludeDBCopy: true,
	}
	saved, err := application.SaveSettings(s)
	if err != nil {
		t.Fatalf("SaveSettings backup failed: %v", err)
	}
	if !app.ShouldRunScheduledBackup(saved.Backup, time.Now()) {
		t.Fatalf("expected backup to be due when never run before")
	}

	res, err := application.RunBackupNow()
	if err != nil {
		t.Fatalf("RunBackupNow failed: %v", err)
	}
	if res.Count < 1 || !res.DBCopied || res.TargetDir != backupTarget {
		t.Fatalf("unexpected backup result: %+v", res)
	}
	if _, err := os.Stat(filepath.Join(backupTarget, "_db_backup", "notes.db")); err != nil {
		t.Fatalf("expected notes.db snapshot in backup target: %v", err)
	}

	after := application.GetSettings()
	if after.Backup.LastBackupAt == "" {
		t.Fatalf("expected LastBackupAt to be updated")
	}
	if app.ShouldRunScheduledBackup(after.Backup, time.Now().Add(1*time.Hour)) {
		t.Fatalf("expected backup NOT to be due 1h after running when schedule is every_2d")
	}
	if !app.ShouldRunScheduledBackup(after.Backup, time.Now().Add(49*time.Hour)) {
		t.Fatalf("expected backup to be due 49h after running when schedule is every_2d")
	}
}

func TestReadOnlyDocReader(t *testing.T) {
	dir := t.TempDir()
	notesDB, err := db.OpenNotesDB(filepath.Join(dir, "notes.db"))
	if err != nil {
		t.Fatalf("OpenNotesDB failed: %v", err)
	}
	defer notesDB.Close()

	application := app.NewAppForTest(notesDB, filepath.Join(dir, "exports"), nil, nil, nil)

	mdPath := filepath.Join(dir, "guia.md")
	if err := os.WriteFile(mdPath, []byte("# Guía\n\nTexto de prueba"), 0o600); err != nil {
		t.Fatalf("write md failed: %v", err)
	}
	unregisteredPath := filepath.Join(dir, "secreto.txt")
	if err := os.WriteFile(unregisteredPath, []byte("no registrado"), 0o600); err != nil {
		t.Fatalf("write unregistered failed: %v", err)
	}
	binPath := filepath.Join(dir, "binario.dat")
	if err := os.WriteFile(binPath, []byte{0x00, 0x01, 0x02, 0x03}, 0o600); err != nil {
		t.Fatalf("write binary failed: %v", err)
	}

	// Security: unregistered paths must be rejected by ReadSavedDoc
	if _, err := application.ReadSavedDoc(unregisteredPath); err == nil {
		t.Fatalf("expected ReadSavedDoc to reject unregistered file path")
	}

	// Binary files must be rejected
	if _, err := application.AddReadOnlyDoc(binPath); err == nil {
		t.Fatalf("expected AddReadOnlyDoc to reject binary file")
	}

	// Valid markdown file can be added and read
	doc, err := application.AddReadOnlyDoc(mdPath)
	if err != nil || doc.Name != "guia.md" || doc.Content != "# Guía\n\nTexto de prueba" {
		t.Fatalf("AddReadOnlyDoc failed: %+v (err=%v)", doc, err)
	}
	reRead, err := application.ReadSavedDoc(mdPath)
	if err != nil || reRead.Content != doc.Content {
		t.Fatalf("ReadSavedDoc failed: %+v (err=%v)", reRead, err)
	}

	// Removing from SavedDocs must NOT delete the original file on disk
	remaining, err := application.RemoveSavedDoc(mdPath)
	if err != nil || len(remaining) != 0 {
		t.Fatalf("RemoveSavedDoc failed: %+v (err=%v)", remaining, err)
	}
	if _, err := os.Stat(mdPath); err != nil {
		t.Fatalf("original file should still exist on disk after RemoveSavedDoc: %v", err)
	}
	if _, err := application.ReadSavedDoc(mdPath); err == nil {
		t.Fatalf("expected ReadSavedDoc to fail after removal from list")
	}
}
