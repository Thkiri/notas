package app

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"

	"secondbrain/internal/platform"
)

type GraphTabConfig struct {
	ID      string   `json:"id"`
	Name    string   `json:"name"`
	Tags    []string `json:"tags"`
	BuiltIn bool     `json:"built_in,omitempty"`
}

type SavedDoc struct {
	Path    string `json:"path"`
	Name    string `json:"name"`
	AddedAt string `json:"added_at"`
}

type BackupConfig struct {
	Enabled        bool   `json:"enabled"`
	TargetDir      string `json:"target_dir"`
	Schedule       string `json:"schedule"` // off | custom_hours | daily | every_2d | every_5d | weekly | monthly
	CustomHours    int    `json:"custom_hours"`
	IncludeDBCopy  bool   `json:"include_db_copy"`
	LastBackupAt   string `json:"last_backup_at,omitempty"`
	LastBackupNote string `json:"last_backup_note,omitempty"`
}

type UserSettings struct {
	GlobalHotkey       string            `json:"global_hotkey"`
	ThemeTemplate      string            `json:"theme_template"`
	DefaultTab         string            `json:"default_tab"`
	NotesViewMode      string            `json:"notes_view_mode"`
	AlwaysOnTop        bool              `json:"always_on_top"`
	StartWithWindows   bool              `json:"start_with_windows"`
	StartSidebarHidden bool              `json:"start_sidebar_hidden"`
	ShowStatusBar      bool              `json:"show_status_bar"`
	Tabs               map[string]bool   `json:"tabs"`
	Buttons            map[string]bool   `json:"buttons"`
	Keybindings        map[string]string `json:"keybindings"`
	GraphTabs          []GraphTabConfig  `json:"graph_tabs"`
	Backup             BackupConfig      `json:"backup"`
	SavedDocs          []SavedDoc        `json:"saved_docs"`
}

func DefaultGraphTabs() []GraphTabConfig {
	return []GraphTabConfig{
		{ID: "general", Name: "General", Tags: []string{}, BuiltIn: true},
	}
}

func DefaultBackupConfig() BackupConfig {
	return BackupConfig{
		Enabled:       false,
		TargetDir:     "",
		Schedule:      "daily",
		CustomHours:   6,
		IncludeDBCopy: true,
	}
}

func DefaultSettings() UserSettings {
	return UserSettings{
		GlobalHotkey:       "rctrl+rshift",
		ThemeTemplate:      "grafito",
		DefaultTab:         "notes",
		NotesViewMode:      "hub",
		AlwaysOnTop:        false,
		StartWithWindows:   true,
		StartSidebarHidden: false,
		ShowStatusBar:      true,
		Tabs: map[string]bool{
			"graph":     true,
			"shortcuts": true,
			"bridge":    true,
			"reader":    true,
		},
		Buttons: map[string]bool{
			"sidebar": true,
			"theme":   true,
			"export":  true,
			"undo":    true,
			"pin":     true,
			"preview": true,
			"copy":    true,
			"delete":  true,
		},
		Keybindings: map[string]string{
			"hide":           "Escape",
			"new_note":       "Ctrl+N",
			"search":         "Ctrl+K",
			"preview":        "Ctrl+M",
			"toggle_sidebar": `Ctrl+\`,
			"tab_notes":      "Ctrl+1",
			"tab_graph":      "Ctrl+2",
			"tab_shortcuts":  "Ctrl+3",
			"tab_bridge":     "Ctrl+4",
		},
		GraphTabs: DefaultGraphTabs(),
		Backup:    DefaultBackupConfig(),
		SavedDocs: []SavedDoc{},
	}
}

func normalizeThemeTemplate(tpl string) string {
	switch strings.ToLower(strings.TrimSpace(tpl)) {
	case "grafito", "papel", "bosque", "arquitectonico", "win98", "win7", "win11", "terminal":
		return strings.ToLower(strings.TrimSpace(tpl))
	default:
		return "grafito"
	}
}

func normalizeNotesViewMode(mode string) string {
	switch strings.ToLower(strings.TrimSpace(mode)) {
	case "hub", "focus", "stream":
		return strings.ToLower(strings.TrimSpace(mode))
	default:
		return "hub"
	}
}

func normalizeGraphTabs(in []GraphTabConfig) []GraphTabConfig {
	out := []GraphTabConfig{
		{ID: "general", Name: "General", Tags: []string{}, BuiltIn: true},
	}
	seen := map[string]bool{"general": true}
	for _, g := range in {
		id := strings.TrimSpace(g.ID)
		name := strings.TrimSpace(g.Name)
		if id == "" || id == "general" || name == "" || seen[id] {
			continue
		}
		seen[id] = true
		cleanTags := make([]string, 0, len(g.Tags))
		tagSeen := map[string]bool{}
		for _, t := range g.Tags {
			nt := strings.ToLower(strings.TrimSpace(strings.TrimPrefix(t, "#")))
			if nt == "" || tagSeen[nt] {
				continue
			}
			tagSeen[nt] = true
			cleanTags = append(cleanTags, nt)
		}
		out = append(out, GraphTabConfig{
			ID:      id,
			Name:    name,
			Tags:    cleanTags,
			BuiltIn: false,
		})
	}
	return out
}

func normalizeBackupConfig(in BackupConfig) BackupConfig {
	out := in
	out.TargetDir = strings.TrimSpace(in.TargetDir)
	switch strings.ToLower(strings.TrimSpace(in.Schedule)) {
	case "off", "custom_hours", "daily", "every_2d", "every_5d", "weekly", "monthly":
		out.Schedule = strings.ToLower(strings.TrimSpace(in.Schedule))
	default:
		out.Schedule = "daily"
	}
	if out.CustomHours < 1 {
		out.CustomHours = 6
	}
	if out.CustomHours > 720 {
		out.CustomHours = 720
	}
	return out
}

func normalizeSavedDocs(in []SavedDoc) []SavedDoc {
	out := make([]SavedDoc, 0, len(in))
	seen := map[string]bool{}
	for _, d := range in {
		p := strings.TrimSpace(d.Path)
		if p == "" {
			continue
		}
		key := strings.ToLower(filepath.Clean(p))
		if seen[key] {
			continue
		}
		seen[key] = true
		name := strings.TrimSpace(d.Name)
		if name == "" {
			name = filepath.Base(p)
		}
		out = append(out, SavedDoc{
			Path:    filepath.Clean(p),
			Name:    name,
			AddedAt: strings.TrimSpace(d.AddedAt),
		})
	}
	return out
}

func NormalizeSettings(in UserSettings) UserSettings {
	def := DefaultSettings()
	out := UserSettings{
		GlobalHotkey:       platform.NormalizeHotkeyPreset(in.GlobalHotkey),
		ThemeTemplate:      normalizeThemeTemplate(in.ThemeTemplate),
		DefaultTab:         strings.ToLower(strings.TrimSpace(in.DefaultTab)),
		NotesViewMode:      normalizeNotesViewMode(in.NotesViewMode),
		AlwaysOnTop:        in.AlwaysOnTop,
		StartWithWindows:   in.StartWithWindows,
		StartSidebarHidden: in.StartSidebarHidden,
		ShowStatusBar:      in.ShowStatusBar,
		Tabs:               make(map[string]bool, len(def.Tabs)),
		Buttons:            make(map[string]bool, len(def.Buttons)),
		Keybindings:        make(map[string]string, len(def.Keybindings)),
		GraphTabs:          normalizeGraphTabs(in.GraphTabs),
		Backup:             normalizeBackupConfig(in.Backup),
		SavedDocs:          normalizeSavedDocs(in.SavedDocs),
	}

	for k, v := range def.Tabs {
		if in.Tabs != nil {
			if val, ok := in.Tabs[k]; ok {
				out.Tabs[k] = val
				continue
			}
		}
		out.Tabs[k] = v
	}

	if out.DefaultTab != "notes" && out.DefaultTab != "graph" && out.DefaultTab != "shortcuts" && out.DefaultTab != "bridge" {
		out.DefaultTab = "notes"
	}
	if out.DefaultTab == "graph" && !out.Tabs["graph"] {
		out.DefaultTab = "notes"
	}
	if out.DefaultTab == "shortcuts" && !out.Tabs["shortcuts"] {
		out.DefaultTab = "notes"
	}
	if out.DefaultTab == "bridge" && !out.Tabs["bridge"] {
		out.DefaultTab = "notes"
	}

	for k, v := range def.Buttons {
		if in.Buttons != nil {
			if val, ok := in.Buttons[k]; ok {
				out.Buttons[k] = val
				continue
			}
		}
		out.Buttons[k] = v
	}

	for k, v := range def.Keybindings {
		if in.Keybindings != nil {
			if val, ok := in.Keybindings[k]; ok {
				out.Keybindings[k] = strings.TrimSpace(val)
				continue
			}
		}
		out.Keybindings[k] = v
	}

	return out
}

func LoadSettings(path string) UserSettings {
	raw, err := os.ReadFile(path)
	if err != nil {
		return DefaultSettings()
	}
	var parsed UserSettings
	if err := json.Unmarshal(raw, &parsed); err != nil {
		return DefaultSettings()
	}
	var rawMap map[string]json.RawMessage
	if err := json.Unmarshal(raw, &rawMap); err == nil {
		if _, ok := rawMap["start_with_windows"]; !ok {
			parsed.StartWithWindows = true
		}
		if _, ok := rawMap["backup"]; !ok {
			parsed.Backup = DefaultBackupConfig()
		}
	}
	return NormalizeSettings(parsed)
}

func SaveSettingsFile(path string, s UserSettings) (UserSettings, error) {
	norm := NormalizeSettings(s)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return norm, err
	}
	data, err := json.MarshalIndent(norm, "", "  ")
	if err != nil {
		return norm, err
	}
	if err := os.WriteFile(path, data, 0o600); err != nil {
		return norm, err
	}
	return norm, nil
}
