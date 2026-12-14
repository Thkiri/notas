package bridge

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net"
	"os"
	"path/filepath"

	"secondbrain/internal/platform"
)

const (
	DefaultPort    = 8765
	MaxUploadBytes = 50 << 20 // 50 MB
)

type Config struct {
	HTTPEnabled          bool
	Port                 int
	AutoCopy             bool
	HTTPToken            string
	TelegramToken        string
	TelegramUserID       int64
	TelegramLastUpdateID int64
}

type diskConfig struct {
	HTTPEnabled          bool   `json:"http_enabled"`
	Port                 int    `json:"port"`
	AutoCopy             bool   `json:"auto_copy"`
	HTTPTokenEnc         string `json:"http_token_enc"`
	TelegramTokenEnc     string `json:"telegram_token_enc,omitempty"`
	TelegramUserID       int64  `json:"telegram_user_id,omitempty"`
	TelegramLastUpdateID int64  `json:"telegram_last_update_id,omitempty"`
}

func GenerateToken() (string, error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}

func LoadOrCreateConfig(configPath string) (Config, error) {
	raw, err := os.ReadFile(configPath)
	if err != nil {
		if !os.IsNotExist(err) {
			return Config{}, err
		}
		tok, err := GenerateToken()
		if err != nil {
			return Config{}, err
		}
		cfg := Config{
			HTTPEnabled: true,
			Port:        DefaultPort,
			AutoCopy:    true,
			HTTPToken:   tok,
		}
		if err := SaveConfig(configPath, cfg); err != nil {
			return Config{}, err
		}
		return cfg, nil
	}

	var dc diskConfig
	if err := json.Unmarshal(raw, &dc); err != nil {
		return Config{}, fmt.Errorf("bridge.json corrupto: %w", err)
	}
	if dc.Port <= 0 || dc.Port > 65535 {
		dc.Port = DefaultPort
	}

	httpTok, err := platform.UnprotectSecret(dc.HTTPTokenEnc)
	if err != nil || httpTok == "" {
		httpTok, err = GenerateToken()
		if err != nil {
			return Config{}, err
		}
	}
	tgTok, _ := platform.UnprotectSecret(dc.TelegramTokenEnc)

	return Config{
		HTTPEnabled:          dc.HTTPEnabled,
		Port:                 dc.Port,
		AutoCopy:             dc.AutoCopy,
		HTTPToken:            httpTok,
		TelegramToken:        tgTok,
		TelegramUserID:       dc.TelegramUserID,
		TelegramLastUpdateID: dc.TelegramLastUpdateID,
	}, nil
}

func SaveConfig(configPath string, cfg Config) error {
	if err := os.MkdirAll(filepath.Dir(configPath), 0o755); err != nil {
		return err
	}
	if cfg.Port <= 0 || cfg.Port > 65535 {
		cfg.Port = DefaultPort
	}
	httpEnc, err := platform.ProtectSecret(cfg.HTTPToken)
	if err != nil {
		return err
	}
	tgEnc, err := platform.ProtectSecret(cfg.TelegramToken)
	if err != nil {
		return err
	}
	dc := diskConfig{
		HTTPEnabled:          cfg.HTTPEnabled,
		Port:                 cfg.Port,
		AutoCopy:             cfg.AutoCopy,
		HTTPTokenEnc:         httpEnc,
		TelegramTokenEnc:     tgEnc,
		TelegramUserID:       cfg.TelegramUserID,
		TelegramLastUpdateID: cfg.TelegramLastUpdateID,
	}
	data, err := json.MarshalIndent(dc, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(configPath, data, 0o600)
}

// LocalIPv4 returns the best private LAN IPv4 address for display in Config.
func LocalIPv4() string {
	ifaces, err := net.Interfaces()
	if err != nil {
		return "127.0.0.1"
	}
	fallback := "127.0.0.1"
	for _, iface := range ifaces {
		if (iface.Flags&net.FlagUp) == 0 || (iface.Flags&net.FlagLoopback) != 0 {
			continue
		}
		addrs, err := iface.Addrs()
		if err != nil {
			continue
		}
		for _, a := range addrs {
			ipNet, ok := a.(*net.IPNet)
			if !ok || ipNet.IP == nil {
				continue
			}
			ip4 := ipNet.IP.To4()
			if ip4 == nil || ip4.IsLoopback() || ip4.IsLinkLocalUnicast() {
				continue
			}
			// Prefer standard RFC1918 private LAN addresses (192.168.x.x, 10.x.x.x, 172.16-31.x.x)
			if ip4[0] == 192 && ip4[1] == 168 {
				return ip4.String()
			}
			if ip4[0] == 10 || (ip4[0] == 172 && ip4[1] >= 16 && ip4[1] <= 31) {
				fallback = ip4.String()
			}
		}
	}
	return fallback
}
