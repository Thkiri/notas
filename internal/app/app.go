package app

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sync"
	"syscall"
	"time"

	"github.com/wailsapp/wails/v2/pkg/runtime"

	"secondbrain/internal/bridge"
	"secondbrain/internal/db"
	"secondbrain/internal/platform"
)

const WindowTitle = "Velt"

type App struct {
	ctx              context.Context
	db               *db.NotesDB
	exportDir        string
	settingsPath     string
	settings         UserSettings
	bridgeSvc        *bridge.Service
	hotkey           *platform.HotkeyListener
	tray             *platform.TrayIcon
	mu               sync.Mutex
	visible          bool
	startMinimized   bool
	backupStopCh     chan struct{}
	applyAutoStartFn func(enabled bool) error
	openFn           func(target string) error
	execCommandFn    func(command string) error
	confirmExecFn    func(name, command string) (bool, error)
}

func resolveDataDir() string {
	exeDir := "."
	if exePath, err := os.Executable(); err == nil {
		exeDir = filepath.Dir(exePath)
	}
	cfgDir, err := os.UserConfigDir()
	if err != nil || cfgDir == "" {
		return exeDir
	}
	dataDir := filepath.Join(cfgDir, "Velt")
	if err := os.MkdirAll(dataDir, 0o755); err != nil {
		return exeDir
	}
	// One-time migration: if Velt has no notes.db yet, copy existing data from SecondBrain or legacy exeDir.
	targetDB := filepath.Join(dataDir, "notes.db")
	if _, err := os.Stat(targetDB); os.IsNotExist(err) {
		legacyCandidates := []string{
			filepath.Join(cfgDir, "SecondBrain"),
			exeDir,
		}
		for _, srcDir := range legacyCandidates {
			if _, statErr := os.Stat(filepath.Join(srcDir, "notes.db")); statErr == nil {
				for _, name := range []string{"notes.db", "settings.json", "bridge.json"} {
					src := filepath.Join(srcDir, name)
					dst := filepath.Join(dataDir, name)
					if raw, readErr := os.ReadFile(src); readErr == nil {
						_ = os.WriteFile(dst, raw, 0o600)
					}
				}
				break
			}
		}
	}
	return dataDir
}

func NewApp() (*App, error) {
	baseDir := resolveDataDir()
	dbPath := filepath.Join(baseDir, "notes.db")
	notesDB, err := db.OpenNotesDB(dbPath)
	if err != nil {
		return nil, err
	}
	settingsPath := filepath.Join(baseDir, "settings.json")
	a := &App{
		db:               notesDB,
		exportDir:        filepath.Join(baseDir, "exports_md"),
		settingsPath:     settingsPath,
		settings:         LoadSettings(settingsPath),
		visible:          true,
		applyAutoStartFn: platform.SetAutoStartWindows,
		openFn:           platform.ShellOpen,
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
	bridgeSvc, err := bridge.NewService(baseDir, notesDB, func() {
		a.mu.Lock()
		ctx := a.ctx
		a.mu.Unlock()
		if ctx != nil {
			runtime.EventsEmit(ctx, "bridge-updated")
		}
	})
	if err != nil {
		_ = notesDB.Close()
		return nil, err
	}
	a.bridgeSvc = bridgeSvc
	return a, nil
}

// NewAppForTest constructs an App with injected dependencies for unit tests.
func NewAppForTest(
	notesDB *db.NotesDB,
	exportDir string,
	openFn func(target string) error,
	execCommandFn func(command string) error,
	confirmExecFn func(name, command string) (bool, error),
) *App {
	return &App{
		db:            notesDB,
		exportDir:     exportDir,
		settingsPath:  filepath.Join(filepath.Dir(exportDir), "settings.json"),
		settings:      DefaultSettings(),
		visible:       true,
		openFn:        openFn,
		execCommandFn: execCommandFn,
		confirmExecFn: confirmExecFn,
	}
}

func (a *App) SetStartMinimized(minimized bool) {
	a.mu.Lock()
	a.startMinimized = minimized
	if minimized {
		a.visible = false
	}
	a.mu.Unlock()
}

func (a *App) Startup(ctx context.Context) {
	a.mu.Lock()
	a.ctx = ctx
	preset := a.settings.GlobalHotkey
	alwaysOnTop := a.settings.AlwaysOnTop
	startWithWindows := a.settings.StartWithWindows
	minimized := a.startMinimized
	applyAutoStart := a.applyAutoStartFn
	a.mu.Unlock()

	if applyAutoStart != nil {
		_ = applyAutoStart(startWithWindows)
	}
	runtime.WindowSetAlwaysOnTop(ctx, alwaysOnTop)
	a.hotkey = platform.StartHotkeyListener(preset, func() {
		a.ToggleWindow()
	})
	a.tray = platform.StartTray(
		fmt.Sprintf("Velt (%s)", platform.HotkeyPresetLabel(preset)),
		platform.TrayCallbacks{
			OnToggle: func() { a.ToggleWindow() },
			OnShow:   func() { a.ShowWindow() },
			OnNewNote: func() {
				a.ShowWindow()
				a.mu.Lock()
				c := a.ctx
				a.mu.Unlock()
				if c != nil {
					time.Sleep(80 * time.Millisecond)
					runtime.EventsEmit(c, "tray-new-note")
				}
			},
			OnOpenInbox: func() { _, _ = a.OpenBridgeInbox() },
			OnBackupNow: func() { _, _ = a.RunBackupNow() },
			OnHide:      func() { a.HideWindow() },
			OnQuit:      func() { a.QuitApp() },
			GetShortcuts: func() []platform.TrayShortcutItem {
				list, err := a.db.ListShortcuts("")
				if err != nil {
					return nil
				}
				items := make([]platform.TrayShortcutItem, 0, len(list))
				for _, sc := range list {
					items = append(items, platform.TrayShortcutItem{ID: sc.ID, Name: sc.Name})
				}
				return items
			},
			OnRunShortcut: func(id int64) {
				_, _ = a.RunShortcut(id)
			},
		},
	)
	if a.bridgeSvc != nil {
		a.bridgeSvc.Start()
	}
	a.startBackupScheduler()
	if !minimized {
		go func() {
			time.Sleep(80 * time.Millisecond)
			platform.FocusWindowByTitle(WindowTitle, alwaysOnTop)
		}()
	}
}

func (a *App) Shutdown(ctx context.Context) {
	a.stopBackupScheduler()
	if a.bridgeSvc != nil {
		a.bridgeSvc.Stop()
	}
	if a.tray != nil {
		a.tray.Stop()
	}
	if a.hotkey != nil {
		a.hotkey.Stop()
	}
	if a.db != nil {
		_ = a.db.Close()
	}
}

// --- Exposed methods for Wails frontend ---

func (a *App) GetState(query, tag string) (db.AppState, error) {
	notes, err := a.db.ListNotes(query, tag)
	if err != nil {
		return db.AppState{}, err
	}
	trashNotes, err := a.db.ListTrashNotes()
	if err != nil {
		return db.AppState{}, err
	}
	tags, err := a.db.ListTags()
	if err != nil {
		return db.AppState{}, err
	}
	shortcuts, err := a.db.ListShortcuts(query)
	if err != nil {
		return db.AppState{}, err
	}
	return db.AppState{Notes: notes, TrashNotes: trashNotes, Tags: tags, Shortcuts: shortcuts}, nil
}

func (a *App) CreateNote(content string) (*db.Note, error) {
	return a.db.CreateNote(content, false)
}

func (a *App) UpdateNote(id int64, content string) (*db.Note, error) {
	return a.db.UpdateNote(id, content)
}

func (a *App) TogglePin(id int64) (*db.Note, error) {
	return a.db.TogglePin(id)
}

func (a *App) DeleteNote(id int64) (bool, error) {
	return a.db.DeleteNote(id)
}

func (a *App) RestoreNote(id int64) (*db.Note, error) {
	return a.db.RestoreNote(id)
}

func (a *App) PermanentDeleteNote(id int64) (bool, error) {
	return a.db.PermanentDeleteNote(id)
}

func (a *App) EmptyTrash() (int64, error) {
	return a.db.EmptyTrash()
}

// --- Shortcuts CRUD & Execution ---

func (a *App) ListShortcuts(query string) ([]db.Shortcut, error) {
	return a.db.ListShortcuts(query)
}

func (a *App) CreateShortcut(name, kind, target, category string) (*db.Shortcut, error) {
	return a.db.CreateShortcut(name, kind, target, category)
}

func (a *App) DeleteShortcut(id int64) (bool, error) {
	return a.db.DeleteShortcut(id)
}

// RunShortcut resolves the saved shortcut strictly by ID in SQLite (never trusting
// arbitrary kind/target strings from the WebView) and requires native OS confirmation
// outside the WebView before executing PowerShell commands or opening files.
func (a *App) RunShortcut(id int64) (string, error) {
	sc, err := a.db.GetShortcut(id)
	if err != nil {
		return "", err
	}
	if sc == nil {
		return "", fmt.Errorf("acceso no encontrado (id=%d)", id)
	}

	k, t, err := db.ValidateShortcutTarget(sc.Kind, sc.Target)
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

func (a *App) ExportMarkdown() (db.ExportResult, error) {
	return a.db.ExportMarkdown(a.exportDir)
}

func (a *App) GetMeta() map[string]string {
	a.mu.Lock()
	preset := a.settings.GlobalHotkey
	a.mu.Unlock()
	return map[string]string{
		"db_path": a.db.Path(),
		"hotkey":  platform.HotkeyPresetLabel(preset),
		"backend": "go-wails",
	}
}

// --- User Settings ---

func (a *App) GetSettings() UserSettings {
	a.mu.Lock()
	defer a.mu.Unlock()
	return NormalizeSettings(a.settings)
}

func (a *App) SaveSettings(s UserSettings) (UserSettings, error) {
	// Preserve last backup metadata and saved docs if not supplied by caller.
	a.mu.Lock()
	prevLastAt := a.settings.Backup.LastBackupAt
	prevLastNote := a.settings.Backup.LastBackupNote
	prevDocs := a.settings.SavedDocs
	applyAutoStart := a.applyAutoStartFn
	a.mu.Unlock()
	if s.Backup.LastBackupAt == "" {
		s.Backup.LastBackupAt = prevLastAt
	}
	if s.Backup.LastBackupNote == "" {
		s.Backup.LastBackupNote = prevLastNote
	}
	if s.SavedDocs == nil {
		s.SavedDocs = prevDocs
	}

	saved, err := SaveSettingsFile(a.settingsPath, s)
	if err != nil {
		return UserSettings{}, err
	}
	a.mu.Lock()
	a.settings = saved
	hk := a.hotkey
	ctx := a.ctx
	a.mu.Unlock()

	if applyAutoStart != nil {
		if autoErr := applyAutoStart(saved.StartWithWindows); autoErr != nil {
			return saved, autoErr
		}
	}
	if hk != nil {
		hk.SetPreset(saved.GlobalHotkey)
	}
	if ctx != nil {
		runtime.WindowSetAlwaysOnTop(ctx, saved.AlwaysOnTop)
	}
	return saved, nil
}

func (a *App) ResetSettings() (UserSettings, error) {
	return a.SaveSettings(DefaultSettings())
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
	keepOnTop := a.settings.AlwaysOnTop
	a.mu.Unlock()

	go func() {
		time.Sleep(50 * time.Millisecond)
		platform.FocusWindowByTitle(WindowTitle, keepOnTop)
		runtime.EventsEmit(a.ctx, "quick-show")
	}()
	return true
}

func (a *App) ToggleWindow() {
	a.mu.Lock()
	vis := a.visible
	a.mu.Unlock()
	if vis && platform.IsWindowForeground(WindowTitle) {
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

// --- Bridge (Puente PC <-> Celular) ---

func (a *App) GetBridgeState() (bridge.State, error) {
	if a.bridgeSvc == nil {
		return bridge.State{}, fmt.Errorf("puente no inicializado")
	}
	return a.bridgeSvc.GetState()
}

func (a *App) SaveBridgeConfig(httpEnabled bool, port int, autoCopy bool, telegramToken string, telegramUserID int64) (bridge.State, error) {
	if a.bridgeSvc == nil {
		return bridge.State{}, fmt.Errorf("puente no inicializado")
	}
	return a.bridgeSvc.UpdateConfig(httpEnabled, port, autoCopy, telegramToken, telegramUserID)
}

func (a *App) RegenerateBridgeToken() (string, error) {
	if a.bridgeSvc == nil {
		return "", fmt.Errorf("puente no inicializado")
	}
	return a.bridgeSvc.RegenerateToken()
}

func (a *App) SendToPhone(text string) (*db.BridgeItem, error) {
	if a.bridgeSvc == nil {
		return nil, fmt.Errorf("puente no inicializado")
	}
	return a.bridgeSvc.SendToPhone(text)
}

func (a *App) PromoteBridgeItemToNote(id int64) (*db.Note, error) {
	item, err := a.db.GetBridgeItem(id)
	if err != nil {
		return nil, err
	}
	if item == nil {
		return nil, fmt.Errorf("elemento no encontrado")
	}
	content := item.Content
	if item.Kind == "file" && item.FilePath != "" {
		content = fmt.Sprintf("# %s\n\nArchivo recibido (%s):\n`%s`\n\n#puente", item.FileName, item.Source, item.FilePath)
	}
	return a.db.CreateNote(content, false)
}

func (a *App) OpenBridgeItemFile(id int64) (string, error) {
	item, err := a.db.GetBridgeItem(id)
	if err != nil {
		return "", err
	}
	if item == nil || item.FilePath == "" {
		return "", fmt.Errorf("archivo no encontrado")
	}
	if _, err := os.Stat(item.FilePath); err != nil {
		return "", fmt.Errorf("el archivo ya no existe en disco")
	}
	if a.confirmExecFn == nil {
		return "", fmt.Errorf("confirmación nativa no configurada")
	}
	approved, err := a.confirmExecFn(item.FileName, item.FilePath)
	if err != nil {
		return "", err
	}
	if !approved {
		return "Apertura cancelada", nil
	}
	if a.openFn == nil {
		return "", fmt.Errorf("abridor nativo no configurado")
	}
	if err := a.openFn(item.FilePath); err != nil {
		return "", err
	}
	return "Abierto: " + item.FileName, nil
}

func (a *App) OpenBridgeInbox() (string, error) {
	if a.bridgeSvc == nil {
		return "", fmt.Errorf("puente no inicializado")
	}
	dir := a.bridgeSvc.InboxDir()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	if a.openFn == nil {
		return "", fmt.Errorf("abridor nativo no configurado")
	}
	if err := a.openFn(dir); err != nil {
		return "", err
	}
	return "Carpeta inbox abierta", nil
}

func (a *App) DeleteBridgeItem(id int64) (bool, error) {
	return a.db.DeleteBridgeItem(id)
}
