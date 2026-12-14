package bridge

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"

	"secondbrain/internal/db"
	"secondbrain/internal/platform"
)

var unsafeInboxChars = regexp.MustCompile(`[<>:"/\\|?*\x00-\x1f]+`)

type Status struct {
	HTTPRunning        bool   `json:"http_running"`
	HTTPURL            string `json:"http_url"`
	HTTPError          string `json:"http_error"`
	TelegramRunning    bool   `json:"telegram_running"`
	TelegramConfigured bool   `json:"telegram_configured"`
	TelegramError      string `json:"telegram_error"`
	InboxDir           string `json:"inbox_dir"`
}

type PublicConfig struct {
	HTTPEnabled        bool   `json:"http_enabled"`
	Port               int    `json:"port"`
	AutoCopy           bool   `json:"auto_copy"`
	HTTPToken          string `json:"http_token"`
	TelegramConfigured bool   `json:"telegram_configured"`
	TelegramUserID     int64  `json:"telegram_user_id"`
}

type State struct {
	Status Status          `json:"status"`
	Config PublicConfig    `json:"config"`
	Items  []db.BridgeItem `json:"items"`
}

type Service struct {
	mu         sync.RWMutex
	db         *db.NotesDB
	configPath string
	inboxDir   string
	cfg        Config
	onUpdate   func()
	copyFn     func(string) error

	httpServer *http.Server
	httpRun    bool
	httpErr    string

	tgCancel context.CancelFunc
	tgRun    bool
	tgErr    string
	tgClient *http.Client
}

func NewService(baseDir string, notesDB *db.NotesDB, onUpdate func()) (*Service, error) {
	configPath := filepath.Join(baseDir, "bridge.json")
	inboxDir := filepath.Join(baseDir, "inbox")
	cfg, err := LoadOrCreateConfig(configPath)
	if err != nil {
		return nil, err
	}
	return &Service{
		db:         notesDB,
		configPath: configPath,
		inboxDir:   inboxDir,
		cfg:        cfg,
		onUpdate:   onUpdate,
		copyFn:     platform.CopyToClipboard,
		tgClient: &http.Client{
			Timeout: 40 * time.Second,
		},
	}, nil
}

func (s *Service) InboxDir() string {
	return s.inboxDir
}

func (s *Service) Start() {
	s.mu.Lock()
	httpEnabled := s.cfg.HTTPEnabled
	tgReady := s.cfg.TelegramToken != "" && s.cfg.TelegramUserID != 0
	s.mu.Unlock()

	if httpEnabled {
		s.startHTTP()
	}
	if tgReady {
		s.startTelegram()
	}
}

func (s *Service) Stop() {
	s.stopHTTP()
	s.stopTelegram()
}

func (s *Service) GetState() (State, error) {
	items, err := s.db.ListBridgeItems(100)
	if err != nil {
		return State{}, err
	}
	s.mu.RLock()
	cfg := s.cfg
	httpRun := s.httpRun
	httpErr := s.httpErr
	tgRun := s.tgRun
	tgErr := s.tgErr
	s.mu.RUnlock()

	ip := LocalIPv4()
	tgConfigured := cfg.TelegramToken != "" && cfg.TelegramUserID != 0

	return State{
		Status: Status{
			HTTPRunning:        httpRun,
			HTTPURL:            fmt.Sprintf("http://%s:%d/send", ip, cfg.Port),
			HTTPError:          httpErr,
			TelegramRunning:    tgRun,
			TelegramConfigured: tgConfigured,
			TelegramError:      tgErr,
			InboxDir:           s.inboxDir,
		},
		Config: PublicConfig{
			HTTPEnabled:        cfg.HTTPEnabled,
			Port:               cfg.Port,
			AutoCopy:           cfg.AutoCopy,
			HTTPToken:          cfg.HTTPToken,
			TelegramConfigured: tgConfigured,
			TelegramUserID:     cfg.TelegramUserID,
		},
		Items: items,
	}, nil
}

func (s *Service) UpdateConfig(httpEnabled bool, port int, autoCopy bool, telegramToken string, telegramUserID int64) (State, error) {
	if port <= 0 || port > 65535 {
		return State{}, fmt.Errorf("puerto inválido (usa entre 1024 y 65535)")
	}
	s.Stop()

	s.mu.Lock()
	s.cfg.HTTPEnabled = httpEnabled
	s.cfg.Port = port
	s.cfg.AutoCopy = autoCopy
	s.cfg.TelegramUserID = telegramUserID

	trimmedTG := strings.TrimSpace(telegramToken)
	if trimmedTG == "CLEAR" {
		s.cfg.TelegramToken = ""
		s.cfg.TelegramUserID = 0
		s.cfg.TelegramLastUpdateID = 0
	} else if trimmedTG != "" {
		s.cfg.TelegramToken = trimmedTG
	}
	cfgCopy := s.cfg
	s.mu.Unlock()

	if err := SaveConfig(s.configPath, cfgCopy); err != nil {
		return State{}, err
	}

	s.Start()
	return s.GetState()
}

func (s *Service) RegenerateToken() (string, error) {
	tok, err := GenerateToken()
	if err != nil {
		return "", err
	}
	s.mu.Lock()
	s.cfg.HTTPToken = tok
	cfgCopy := s.cfg
	s.mu.Unlock()

	if err := SaveConfig(s.configPath, cfgCopy); err != nil {
		return "", err
	}
	return tok, nil
}

func (s *Service) handleIncomingText(source, rawText string) (*db.BridgeItem, bool, error) {
	text := strings.TrimSpace(rawText)
	if text == "" {
		return nil, false, fmt.Errorf("texto vacío")
	}

	savedAsNote := false
	lower := strings.ToLower(text)
	if strings.HasPrefix(lower, "/nota ") || strings.HasPrefix(lower, "/n ") {
		idx := strings.IndexByte(text, ' ')
		noteBody := strings.TrimSpace(text[idx+1:])
		if noteBody != "" {
			if _, err := s.db.CreateNote(noteBody, false); err == nil {
				savedAsNote = true
			}
		}
	}

	item, err := s.db.AddBridgeItem(source, "text", text, "", "")
	if err != nil {
		return nil, savedAsNote, err
	}

	s.mu.RLock()
	autoCopy := s.cfg.AutoCopy
	copyFn := s.copyFn
	s.mu.RUnlock()

	if autoCopy && copyFn != nil {
		_ = copyFn(text)
	}

	s.notifyUI()
	return item, savedAsNote, nil
}

func (s *Service) saveInboxFile(source, originalName string, r io.Reader) (*db.BridgeItem, error) {
	if err := os.MkdirAll(s.inboxDir, 0o755); err != nil {
		return nil, err
	}
	absInbox, err := filepath.Abs(s.inboxDir)
	if err != nil {
		return nil, err
	}

	base := filepath.Base(strings.ReplaceAll(originalName, "\\", "/"))
	safe := unsafeInboxChars.ReplaceAllString(base, "_")
	safe = strings.ReplaceAll(safe, "..", "_")
	safe = strings.Trim(strings.TrimSpace(safe), ".")
	if safe == "" {
		safe = "archivo.bin"
	}
	runes := []rune(safe)
	if len(runes) > 80 {
		ext := filepath.Ext(safe)
		safe = string(runes[:64]) + ext
	}

	stamped := fmt.Sprintf("%s_%s", time.Now().Format("20060102_150405"), safe)
	outPath := filepath.Clean(filepath.Join(absInbox, stamped))
	if !strings.HasPrefix(outPath, absInbox+string(os.PathSeparator)) {
		return nil, fmt.Errorf("nombre de archivo inválido")
	}

	f, err := os.OpenFile(outPath, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600)
	if err != nil {
		return nil, err
	}
	written, copyErr := io.Copy(f, io.LimitReader(r, MaxUploadBytes+1))
	closeErr := f.Close()
	if copyErr != nil {
		_ = os.Remove(outPath)
		return nil, copyErr
	}
	if closeErr != nil {
		_ = os.Remove(outPath)
		return nil, closeErr
	}
	if written > MaxUploadBytes {
		_ = os.Remove(outPath)
		return nil, fmt.Errorf("archivo excede el límite de 50 MB")
	}

	item, err := s.db.AddBridgeItem(source, "file", fmt.Sprintf("%s (%d KB)", safe, (written+1023)/1024), outPath, safe)
	if err != nil {
		return nil, err
	}
	s.notifyUI()
	return item, nil
}

func (s *Service) notifyUI() {
	if s.onUpdate != nil {
		go s.onUpdate()
	}
}
