package main

import (
	"context"
	"fmt"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/wailsapp/wails/v2/pkg/runtime"
)

const windowTitle = "Second Brain"

type App struct {
	ctx            context.Context
	db             *NotesDB
	exportDir      string
	hotkey         *HotkeyListener
	mu             sync.Mutex
	visible        bool
	openFn         func(target string) error
	execCommandFn  func(command string) error
	confirmExecFn  func(name, command string) (bool, error)
}

func NewApp() (*App, error) {
	exePath, err := os.Executable()
	baseDir := "."
	if err == nil {
		baseDir = filepath.Dir(exePath)
	}
	dbPath := filepath.Join(baseDir, "notes.db")
	db, err := OpenNotesDB(dbPath)
	if err != nil {
		return nil, err
	}
	a := &App{
		db:        db,
		exportDir: filepath.Join(baseDir, "exports_md"),
		visible:   true,
		openFn:    shellOpen,
		execCommandFn: func(command string) error {
			cmd := exec.Command("powershell.exe", "-NoProfile", "-NoExit", "-Command", command)
			cmd.SysProcAttr = &syscall.SysProcAttr{CreationFlags: 0x00000010} // CREATE_NEW_CONSOLE
			return cmd.Start()
		},
	}
	a.confirmExecFn = func(name, command string) (bool, error) {
		if a.ctx == nil {
			return false, fmt.Errorf("contexto de ventana no inicializado")
		}
		choice, err := runtime.MessageDialog(a.ctx, runtime.MessageDialogOptions{
			Type:          runtime.QuestionDialog,
			Title:         "Confirmar acción",
			Message:       fmt.Sprintf("¿Permitir ejecutar/abrir %q?\n\n%s", name, command),
			DefaultButton: "No",
			CancelButton:  "No",
		})
		if err != nil {
			return false, err
		}
		return choice == "Yes", nil
	}
	return a, nil
}

func (a *App) startup(ctx context.Context) {
	a.ctx = ctx
	a.hotkey = StartRightCtrlShiftListener(func() {
		a.toggleWindow()
	})
}

func (a *App) shutdown(ctx context.Context) {
	if a.hotkey != nil {
		a.hotkey.Stop()
	}
	if a.db != nil {
		_ = a.db.Close()
	}
}

// --- Exposed methods for Wails frontend ---

func (a *App) GetState(query, tag string) (AppState, error) {
	notes, err := a.db.ListNotes(query, tag)
	if err != nil {
		return AppState{}, err
	}
	tags, err := a.db.ListTags()
	if err != nil {
		return AppState{}, err
	}
	shortcuts, err := a.db.ListShortcuts(query)
	if err != nil {
		return AppState{}, err
	}
	return AppState{Notes: notes, Tags: tags, Shortcuts: shortcuts}, nil
}

func (a *App) CreateNote(content string) (*Note, error) {
	return a.db.CreateNote(content, false)
}

func (a *App) UpdateNote(id int64, content string) (*Note, error) {
	return a.db.UpdateNote(id, content)
}

func (a *App) TogglePin(id int64) (*Note, error) {
	return a.db.TogglePin(id)
}

func (a *App) DeleteNote(id int64) (bool, error) {
	return a.db.DeleteNote(id)
}

// --- Shortcuts CRUD & Execution ---

func (a *App) ListShortcuts(query string) ([]Shortcut, error) {
	return a.db.ListShortcuts(query)
}

func (a *App) CreateShortcut(name, kind, target, category string) (*Shortcut, error) {
	return a.db.CreateShortcut(name, kind, target, category)
}

func (a *App) DeleteShortcut(id int64) (bool, error) {
	return a.db.DeleteShortcut(id)
}

func validateShortcutTarget(kind, target string) (string, string, error) {
	k := normalizeShortcutKind(kind)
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

// RunShortcut resolves the saved shortcut strictly by ID in SQLite (never trusting
// arbitrary kind/target strings from the WebView) and requires native OS confirmation
// outside the WebView before executing PowerShell commands.
func (a *App) RunShortcut(id int64) (string, error) {
	sc, err := a.db.GetShortcut(id)
	if err != nil {
		return "", err
	}
	if sc == nil {
		return "", fmt.Errorf("acceso no encontrado (id=%d)", id)
	}

	k, t, err := validateShortcutTarget(sc.Kind, sc.Target)
	if err != nil {
		return "", err
	}

	switch k {
	case "command":
		if a.confirmExecFn == nil || a.execCommandFn == nil {
			return "", fmt.Errorf("ejecutor de comandos no configurado")
		}
		approved, err := a.confirmExecFn(sc.Name, t)
		if err != nil {
			return "", err
		}
		if !approved {
			return "Ejecución cancelada", nil
		}
		if err := a.execCommandFn(t); err != nil {
			return "", err
		}
		return "Comando ejecutado: " + sc.Name, nil
	case "path":
		info, err := os.Stat(t)
		if err != nil {
			return "", fmt.Errorf("la ruta no existe: %s", t)
		}
		// Directories open directly; files (including executables/scripts) require native OS confirmation.
		if !info.IsDir() {
			if a.confirmExecFn == nil {
				return "", fmt.Errorf("confirmación nativa no configurada")
			}
			approved, err := a.confirmExecFn(sc.Name, t)
			if err != nil {
				return "", err
			}
			if !approved {
				return "Apertura cancelada", nil
			}
		}
		if a.openFn == nil {
			return "", fmt.Errorf("abridor nativo no configurado")
		}
		if err := a.openFn(t); err != nil {
			return "", err
		}
		return "Abierto: " + sc.Name, nil
	case "url":
		if a.openFn == nil {
			return "", fmt.Errorf("abridor nativo no configurado")
		}
		if err := a.openFn(t); err != nil {
			return "", err
		}
		return "Abierto: " + sc.Name, nil
	default:
		return "", fmt.Errorf("tipo de acceso no soportado: %q", k)
	}
}

func (a *App) ExportMarkdown() (ExportResult, error) {
	return a.db.ExportMarkdown(a.exportDir)
}

func (a *App) GetMeta() map[string]string {
	return map[string]string{
		"db_path": a.db.path,
		"hotkey":  "Ctrl Der + Shift Der",
		"backend": "go-wails",
	}
}

func (a *App) HideWindow() bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.ctx == nil {
		return false
	}
	runtime.WindowHide(a.ctx)
	a.visible = false
	return true
}

func (a *App) ShowWindow() bool {
	a.mu.Lock()
	if a.ctx == nil {
		a.mu.Unlock()
		return false
	}
	runtime.WindowShow(a.ctx)
	runtime.WindowUnminimise(a.ctx)
	a.visible = true
	a.mu.Unlock()

	go func() {
		time.Sleep(50 * time.Millisecond)
		focusWindowByTitle(windowTitle)
		runtime.EventsEmit(a.ctx, "quick-show")
	}()
	return true
}

func (a *App) toggleWindow() {
	a.mu.Lock()
	vis := a.visible
	a.mu.Unlock()
	if vis {
		a.HideWindow()
	} else {
		a.ShowWindow()
	}
}

func (a *App) QuitApp() {
	if a.ctx != nil {
		runtime.Quit(a.ctx)
	}
}
