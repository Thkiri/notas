package app

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/wailsapp/wails/v2/pkg/runtime"
)

const maxReadOnlyDocBytes = 5 * 1024 * 1024 // 5 MB

type ReadDocResult struct {
	Path    string `json:"path"`
	Name    string `json:"name"`
	Content string `json:"content"`
	ModTime string `json:"mod_time"`
	Size    int64  `json:"size"`
}

func readTextFileSafe(path string) (ReadDocResult, error) {
	cleanPath := filepath.Clean(strings.TrimSpace(path))
	if cleanPath == "" || cleanPath == "." {
		return ReadDocResult{}, fmt.Errorf("ruta de archivo vacía")
	}
	info, err := os.Stat(cleanPath)
	if err != nil {
		return ReadDocResult{}, fmt.Errorf("el archivo no existe o no es accesible")
	}
	if info.IsDir() {
		return ReadDocResult{}, fmt.Errorf("la ruta seleccionada es una carpeta, no un archivo")
	}
	if info.Size() > maxReadOnlyDocBytes {
		return ReadDocResult{}, fmt.Errorf("el archivo supera el límite de 5 MB para lectura")
	}
	raw, err := os.ReadFile(cleanPath)
	if err != nil {
		return ReadDocResult{}, fmt.Errorf("no se pudo leer el archivo: %w", err)
	}
	// Reject binary files (NUL byte heuristic in first 8 KB)
	probe := raw
	if len(probe) > 8192 {
		probe = probe[:8192]
	}
	if bytes.IndexByte(probe, 0) != -1 {
		return ReadDocResult{}, fmt.Errorf("el archivo parece binario; solo se admiten archivos de texto o Markdown")
	}
	return ReadDocResult{
		Path:    cleanPath,
		Name:    filepath.Base(cleanPath),
		Content: string(raw),
		ModTime: info.ModTime().Format(time.RFC3339),
		Size:    info.Size(),
	}, nil
}

// AddReadOnlyDoc registers a file path in SavedDocs and reads its content in read-only mode.
func (a *App) AddReadOnlyDoc(path string) (ReadDocResult, error) {
	res, err := readTextFileSafe(path)
	if err != nil {
		return ReadDocResult{}, err
	}

	a.mu.Lock()
	next := make([]SavedDoc, 0, len(a.settings.SavedDocs)+1)
	next = append(next, SavedDoc{
		Path:    res.Path,
		Name:    res.Name,
		AddedAt: time.Now().Format(time.RFC3339),
	})
	for _, existing := range a.settings.SavedDocs {
		if !strings.EqualFold(filepath.Clean(existing.Path), res.Path) {
			next = append(next, existing)
		}
	}
	a.settings.SavedDocs = next
	updated := a.settings
	a.mu.Unlock()

	_, _ = SaveSettingsFile(a.settingsPath, updated)
	return res, nil
}

// OpenReadOnlyFileDialog opens the native OS file picker and loads the chosen .md/.txt file in read-only mode.
func (a *App) OpenReadOnlyFileDialog() (ReadDocResult, error) {
	a.mu.Lock()
	ctx := a.ctx
	a.mu.Unlock()
	if ctx == nil {
		return ReadDocResult{}, fmt.Errorf("contexto de ventana no inicializado")
	}
	selected, err := runtime.OpenFileDialog(ctx, runtime.OpenDialogOptions{
		Title: "Abrir archivo Markdown o texto (solo lectura)",
		Filters: []runtime.FileFilter{
			{DisplayName: "Markdown y Texto (*.md;*.txt)", Pattern: "*.md;*.markdown;*.txt;*.log;*.json;*.yml;*.yaml"},
			{DisplayName: "Todos los archivos (*.*)", Pattern: "*.*"},
		},
	})
	if err != nil {
		return ReadDocResult{}, err
	}
	selected = strings.TrimSpace(selected)
	if selected == "" {
		return ReadDocResult{}, nil // user cancelled
	}
	return a.AddReadOnlyDoc(selected)
}

func (a *App) isSavedDocPath(path string) bool {
	target := filepath.Clean(strings.TrimSpace(path))
	a.mu.Lock()
	defer a.mu.Unlock()
	for _, d := range a.settings.SavedDocs {
		if strings.EqualFold(filepath.Clean(d.Path), target) {
			return true
		}
	}
	return false
}

// ReadSavedDoc reads a previously added read-only document from disk (strictly restricted to SavedDocs).
func (a *App) ReadSavedDoc(path string) (ReadDocResult, error) {
	if !a.isSavedDocPath(path) {
		return ReadDocResult{}, fmt.Errorf("documento no registrado en la lista de lectura")
	}
	return readTextFileSafe(path)
}

// RemoveSavedDoc removes a file entry from the read-only library without deleting the file on disk.
func (a *App) RemoveSavedDoc(path string) ([]SavedDoc, error) {
	target := filepath.Clean(strings.TrimSpace(path))
	a.mu.Lock()
	next := make([]SavedDoc, 0, len(a.settings.SavedDocs))
	for _, d := range a.settings.SavedDocs {
		if !strings.EqualFold(filepath.Clean(d.Path), target) {
			next = append(next, d)
		}
	}
	a.settings.SavedDocs = next
	updated := a.settings
	a.mu.Unlock()

	if _, err := SaveSettingsFile(a.settingsPath, updated); err != nil {
		return nil, err
	}
	return next, nil
}

// OpenSavedDocFolder opens the parent folder of a registered read-only doc in Windows Explorer.
func (a *App) OpenSavedDocFolder(path string) (string, error) {
	if !a.isSavedDocPath(path) {
		return "", fmt.Errorf("documento no registrado en la lista de lectura")
	}
	dir := filepath.Dir(filepath.Clean(path))
	if _, err := os.Stat(dir); err != nil {
		return "", fmt.Errorf("la carpeta ya no existe")
	}
	if a.openFn == nil {
		return "", fmt.Errorf("abridor nativo no configurado")
	}
	if err := a.openFn(dir); err != nil {
		return "", err
	}
	return "Carpeta abierta", nil
}
