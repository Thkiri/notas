package app

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/wailsapp/wails/v2/pkg/runtime"
)

type BackupRunResult struct {
	Count     int    `json:"count"`
	TargetDir string `json:"target_dir"`
	DBCopied  bool   `json:"db_copied"`
	Timestamp string `json:"timestamp"`
}

// BackupIntervalDuration returns the configured interval between automatic backups, or 0 if disabled.
func BackupIntervalDuration(cfg BackupConfig) time.Duration {
	if !cfg.Enabled {
		return 0
	}
	switch strings.ToLower(strings.TrimSpace(cfg.Schedule)) {
	case "custom_hours":
		h := cfg.CustomHours
		if h < 1 {
			h = 6
		}
		return time.Duration(h) * time.Hour
	case "daily":
		return 24 * time.Hour
	case "every_2d":
		return 48 * time.Hour
	case "every_5d":
		return 5 * 24 * time.Hour
	case "weekly":
		return 7 * 24 * time.Hour
	case "monthly":
		return 30 * 24 * time.Hour
	default:
		return 0
	}
}

// ShouldRunScheduledBackup reports whether a scheduled backup is due at now.
func ShouldRunScheduledBackup(cfg BackupConfig, now time.Time) bool {
	if !cfg.Enabled || strings.TrimSpace(cfg.TargetDir) == "" {
		return false
	}
	interval := BackupIntervalDuration(cfg)
	if interval <= 0 {
		return false
	}
	if strings.TrimSpace(cfg.LastBackupAt) == "" {
		return true
	}
	last, err := time.Parse(time.RFC3339, cfg.LastBackupAt)
	if err != nil {
		return true
	}
	return now.Sub(last) >= interval
}

func (a *App) ChooseBackupDirectory() (string, error) {
	a.mu.Lock()
	ctx := a.ctx
	currentDir := a.settings.Backup.TargetDir
	a.mu.Unlock()
	if ctx == nil {
		return "", fmt.Errorf("contexto de ventana no inicializado")
	}
	selected, err := runtime.OpenDirectoryDialog(ctx, runtime.OpenDialogOptions{
		Title:            "Elegir carpeta de respaldo (Local o Google Drive)",
		DefaultDirectory: currentDir,
	})
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(selected), nil
}

func (a *App) OpenBackupDirectory() (string, error) {
	a.mu.Lock()
	dir := strings.TrimSpace(a.settings.Backup.TargetDir)
	a.mu.Unlock()
	if dir == "" {
		dir = a.exportDir
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	if a.openFn == nil {
		return "", fmt.Errorf("abridor nativo no configurado")
	}
	if err := a.openFn(dir); err != nil {
		return "", err
	}
	return "Carpeta de respaldo abierta", nil
}

func (a *App) RunBackupNow() (BackupRunResult, error) {
	a.mu.Lock()
	cfg := a.settings.Backup
	ctx := a.ctx
	a.mu.Unlock()

	targetDir := strings.TrimSpace(cfg.TargetDir)
	if targetDir == "" {
		targetDir = a.exportDir
	}

	exp, err := a.db.ExportMarkdown(targetDir)
	if err != nil {
		return BackupRunResult{}, fmt.Errorf("error exportando notas: %w", err)
	}

	dbCopied := false
	if cfg.IncludeDBCopy && a.db != nil && a.db.Path() != "" {
		dbBytes, readErr := os.ReadFile(a.db.Path())
		if readErr == nil && len(dbBytes) > 0 {
			snapDir := filepath.Join(targetDir, "_db_backup")
			if mkErr := os.MkdirAll(snapDir, 0o755); mkErr == nil {
				if writeErr := os.WriteFile(filepath.Join(snapDir, "notes.db"), dbBytes, 0o600); writeErr == nil {
					dbCopied = true
				}
			}
		}
	}

	nowStr := time.Now().Format(time.RFC3339)
	note := fmt.Sprintf("%d notas (.md)", exp.Count)
	if dbCopied {
		note += " + notes.db"
	}

	a.mu.Lock()
	a.settings.Backup.LastBackupAt = nowStr
	a.settings.Backup.LastBackupNote = note
	updated := a.settings
	a.mu.Unlock()

	_, _ = SaveSettingsFile(a.settingsPath, updated)
	if ctx != nil {
		runtime.EventsEmit(ctx, "backup-updated")
	}

	return BackupRunResult{
		Count:     exp.Count,
		TargetDir: targetDir,
		DBCopied:  dbCopied,
		Timestamp: nowStr,
	}, nil
}

func (a *App) startBackupScheduler() {
	a.mu.Lock()
	if a.backupStopCh != nil {
		a.mu.Unlock()
		return
	}
	stopCh := make(chan struct{})
	a.backupStopCh = stopCh
	a.mu.Unlock()

	go func() {
		// Initial delayed check shortly after app startup.
		initTimer := time.NewTimer(15 * time.Second)
		defer initTimer.Stop()
		select {
		case <-stopCh:
			return
		case <-initTimer.C:
			a.checkAndRunScheduledBackup()
		}

		ticker := time.NewTicker(10 * time.Minute)
		defer ticker.Stop()
		for {
			select {
			case <-stopCh:
				return
			case <-ticker.C:
				a.checkAndRunScheduledBackup()
			}
		}
	}()
}

func (a *App) stopBackupScheduler() {
	a.mu.Lock()
	ch := a.backupStopCh
	a.backupStopCh = nil
	a.mu.Unlock()
	if ch != nil {
		close(ch)
	}
}

func (a *App) checkAndRunScheduledBackup() {
	a.mu.Lock()
	cfg := a.settings.Backup
	a.mu.Unlock()
	if ShouldRunScheduledBackup(cfg, time.Now()) {
		_, _ = a.RunBackupNow()
	}
}
