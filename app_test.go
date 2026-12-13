package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestAppMethodsAndSecurityValidation(t *testing.T) {
	dir := t.TempDir()
	db, err := OpenNotesDB(filepath.Join(dir, "app.db"))
	if err != nil {
		t.Fatalf("OpenNotesDB failed: %v", err)
	}
	defer db.Close()

	var openedTargets []string
	var executedCmds []string
	confirmDecision := false

	app := &App{
		db:        db,
		exportDir: filepath.Join(dir, "exports"),
		visible:   true,
		openFn: func(target string) error {
			openedTargets = append(openedTargets, target)
			return nil
		},
		execCommandFn: func(command string) error {
			executedCmds = append(executedCmds, command)
			return nil
		},
		confirmExecFn: func(name, command string) (bool, error) {
			return confirmDecision, nil
		},
	}

	// GetMeta
	meta := app.GetMeta()
	if meta["backend"] != "go-wails" || meta["hotkey"] == "" {
		t.Fatalf("unexpected meta: %+v", meta)
	}

	// GetState
	st, err := app.GetState("", "")
	if err != nil || len(st.Notes) == 0 || len(st.Shortcuts) == 0 {
		t.Fatalf("GetState failed: %+v (err=%v)", st, err)
	}

	// App Note CRUD wrappers
	n, err := app.CreateNote("# App Test\n#tag1")
	if err != nil || n == nil {
		t.Fatalf("app.CreateNote failed: %v", err)
	}
	u, err := app.UpdateNote(n.ID, "# App Updated\n#tag2")
	if err != nil || u.Title != "App Updated" {
		t.Fatalf("app.UpdateNote failed: %v", err)
	}
	p, err := app.TogglePin(n.ID)
	if err != nil || !p.Pinned {
		t.Fatalf("app.TogglePin failed: %v", err)
	}
	exp, err := app.ExportMarkdown()
	if err != nil || exp.Count < 2 {
		t.Fatalf("app.ExportMarkdown failed: %+v (err=%v)", exp, err)
	}
	del, err := app.DeleteNote(n.ID)
	if err != nil || !del {
		t.Fatalf("app.DeleteNote failed: %v", err)
	}

	// App Shortcut CRUD & RunShortcut(id) policy tests
	scURL, err := app.CreateShortcut("Docs", "url", "https://example.com/?a=1&b=2", "web")
	if err != nil || scURL == nil {
		t.Fatalf("app.CreateShortcut URL failed: %v", err)
	}
	if _, err := app.RunShortcut(scURL.ID); err != nil {
		t.Fatalf("RunShortcut(URL) failed: %v", err)
	}
	if len(openedTargets) != 1 || openedTargets[0] != "https://example.com/?a=1&b=2" {
		t.Fatalf("expected URL passed to openFn, got %v", openedTargets)
	}

	// Path must exist on disk; directories open directly, files require confirmation
	scMissingPath, err := app.CreateShortcut("Missing", "path", filepath.Join(dir, "no_existe_123"), "test")
	if err != nil {
		t.Fatalf("CreateShortcut missing path failed: %v", err)
	}
	if _, err := app.RunShortcut(scMissingPath.ID); err == nil {
		t.Fatalf("expected error running non-existent path")
	}

	scDir, err := app.CreateShortcut("Temp Dir", "path", dir, "test")
	if err != nil {
		t.Fatalf("CreateShortcut dir failed: %v", err)
	}
	confirmDecision = false
	if _, err := app.RunShortcut(scDir.ID); err != nil {
		t.Fatalf("expected directory to open directly without confirmation: %v", err)
	}

	sampleFile := filepath.Join(dir, "script.bat")
	if err := os.WriteFile(sampleFile, []byte("echo hi"), 0o600); err != nil {
		t.Fatalf("write sample file failed: %v", err)
	}
	scFile, err := app.CreateShortcut("Batch File", "path", sampleFile, "test")
	if err != nil {
		t.Fatalf("CreateShortcut file failed: %v", err)
	}
	confirmDecision = false
	fileMsg, err := app.RunShortcut(scFile.ID)
	if err != nil || fileMsg != "Apertura cancelada" {
		t.Fatalf("expected file launch blocked when confirmation declined: msg=%q err=%v", fileMsg, err)
	}
	confirmDecision = true
	if _, err := app.RunShortcut(scFile.ID); err != nil {
		t.Fatalf("expected file launch allowed when confirmed: %v", err)
	}

	// Command requires native confirmation
	scCmd, err := app.CreateShortcut("Check Go", "command", "go version", "dev")
	if err != nil {
		t.Fatalf("CreateShortcut command failed: %v", err)
	}
	confirmDecision = false
	msg, err := app.RunShortcut(scCmd.ID)
	if err != nil || msg != "Ejecución cancelada" || len(executedCmds) != 0 {
		t.Fatalf("expected command blocked when confirmation declined: msg=%q err=%v cmds=%v", msg, err, executedCmds)
	}
	confirmDecision = true
	if _, err := app.RunShortcut(scCmd.ID); err != nil || len(executedCmds) != 1 {
		t.Fatalf("expected command executed when confirmed: err=%v cmds=%v", err, executedCmds)
	}

	// Unknown shortcut ID rejected
	if _, err := app.RunShortcut(999999); err == nil {
		t.Fatalf("expected error for unknown shortcut ID")
	}

	list, err := app.ListShortcuts("docs")
	if err != nil || len(list) != 1 {
		t.Fatalf("app.ListShortcuts failed: %v", err)
	}
	delSc, err := app.DeleteShortcut(scURL.ID)
	if err != nil || !delSc {
		t.Fatalf("app.DeleteShortcut failed: %v", err)
	}

	// Security validation on shortcut targets
	if _, _, err := validateShortcutTarget("path", "   "); err == nil {
		t.Fatalf("expected error for empty target")
	}
	if _, _, err := validateShortcutTarget("unknown", "calc"); err == nil {
		t.Fatalf("expected error for unknown kind")
	}
	if _, _, err := validateShortcutTarget("url", "javascript:alert(1)"); err == nil {
		t.Fatalf("expected error for non-http(s) URL scheme")
	}
	if _, _, err := validateShortcutTarget("url", "file:///C:/Windows/System32/calc.exe"); err == nil {
		t.Fatalf("expected error for file:// scheme when kind=url")
	}
	k, target, err := validateShortcutTarget("url", "https://example.com/?a=1&b=2")
	if err != nil || k != "url" || target != "https://example.com/?a=1&b=2" {
		t.Fatalf("expected valid https URL with & to pass: %v", err)
	}

	// Hide/Show with nil ctx should fail safely without panicking
	if app.HideWindow() || app.ShowWindow() {
		t.Fatalf("expected false when Wails context is nil")
	}
}
