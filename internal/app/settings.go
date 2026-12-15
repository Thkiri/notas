package app

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"

	"secondbrain/internal/platform"
)

type UserSettings struct {
	GlobalHotkey       string            `json:"global_hotkey"`
	ThemeTemplate      string            `json:"theme_template"`
	DefaultTab         string            `json:"default_tab"`
	AlwaysOnTop        bool              `json:"always_on_top"`
	StartSidebarHidden bool              `json:"start_sidebar_hidden"`
	ShowStatusBar      bool              `json:"show_status_bar"`
	Tabs               map[string]bool   `json:"tabs"`
	Buttons            map[string]bool   `json:"buttons"`
	Keybindings        map[string]string `json:"keybindings"`
}

func DefaultSettings() UserSettings {
	return UserSettings{
		GlobalHotkey:       "rctrl+rshift",
		ThemeTemplate:      "win98",
		DefaultTab:         "notes",
		AlwaysOnTop:        false,
		StartSidebarHidden: false,
		ShowStatusBar:      true,
		Tabs: map[string]bool{
			"shortcuts": true,
			"bridge":    true,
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
			"tab_shortcuts":  "Ctrl+2",
			"tab_bridge":     "Ctrl+3",
		},
	}
}

func normalizeThemeTemplate(tpl string) string {
	switch strings.ToLower(strings.TrimSpace(tpl)) {
	case "win98", "win7", "win11", "terminal":
		return strings.ToLower(strings.TrimSpace(tpl))
	default:
		return "win98"
	}
}

func NormalizeSettings(in UserSettings) UserSettings {
	def := DefaultSettings()
	out := UserSettings{
		GlobalHotkey:       platform.NormalizeHotkeyPreset(in.GlobalHotkey),
		ThemeTemplate:      normalizeThemeTemplate(in.ThemeTemplate),
		DefaultTab:         strings.ToLower(strings.TrimSpace(in.DefaultTab)),
		AlwaysOnTop:        in.AlwaysOnTop,
		StartSidebarHidden: in.StartSidebarHidden,
		ShowStatusBar:      in.ShowStatusBar,
		Tabs:               make(map[string]bool, len(def.Tabs)),
		Buttons:            make(map[string]bool, len(def.Buttons)),
		Keybindings:        make(map[string]string, len(def.Keybindings)),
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

	if out.DefaultTab != "notes" && out.DefaultTab != "shortcuts" && out.DefaultTab != "bridge" {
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
