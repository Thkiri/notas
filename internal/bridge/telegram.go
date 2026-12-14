package bridge

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"path/filepath"
	"strings"
	"time"

	"secondbrain/internal/db"
)

type tgUpdatesResp struct {
	OK          bool       `json:"ok"`
	Description string     `json:"description"`
	Result      []tgUpdate `json:"result"`
}

type tgUpdate struct {
	UpdateID int64      `json:"update_id"`
	Message  *tgMessage `json:"message"`
}

type tgMessage struct {
	MessageID int64        `json:"message_id"`
	From      *tgUser      `json:"from"`
	Chat      *tgChat      `json:"chat"`
	Text      string       `json:"text"`
	Caption   string       `json:"caption"`
	Document  *tgDocument  `json:"document"`
	Photo     []tgPhotoSz  `json:"photo"`
}

type tgUser struct {
	ID int64 `json:"id"`
}

type tgChat struct {
	ID int64 `json:"id"`
}

type tgDocument struct {
	FileID   string `json:"file_id"`
	FileName string `json:"file_name"`
}

type tgPhotoSz struct {
	FileID string `json:"file_id"`
	Width  int    `json:"width"`
}

type tgGetFileResp struct {
	OK     bool `json:"ok"`
	Result struct {
		FilePath string `json:"file_path"`
	} `json:"result"`
}

func (s *Service) startTelegram() {
	s.stopTelegram()

	ctx, cancel := context.WithCancel(context.Background())
	s.mu.Lock()
	s.tgCancel = cancel
	s.tgRun = true
	s.tgErr = ""
	s.mu.Unlock()

	go s.telegramPollLoop(ctx)
}

func (s *Service) stopTelegram() {
	s.mu.Lock()
	cancel := s.tgCancel
	s.tgCancel = nil
	s.tgRun = false
	s.mu.Unlock()

	if cancel != nil {
		cancel()
	}
}

func (s *Service) telegramPollLoop(ctx context.Context) {
	backoff := 2 * time.Second

	for {
		if ctx.Err() != nil {
			return
		}

		s.mu.RLock()
		token := s.cfg.TelegramToken
		allowedUser := s.cfg.TelegramUserID
		offset := s.cfg.TelegramLastUpdateID + 1
		s.mu.RUnlock()

		if token == "" || allowedUser == 0 {
			s.mu.Lock()
			s.tgRun = false
			s.mu.Unlock()
			return
		}

		endpoint := fmt.Sprintf("https://api.telegram.org/bot%s/getUpdates?timeout=25&offset=%d", token, offset)
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
		if err != nil {
			return
		}

		resp, err := s.tgClient.Do(req)
		if err != nil {
			if ctx.Err() != nil {
				return
			}
			s.setTelegramErr("sin conexión (reintentando...)")
			select {
			case <-ctx.Done():
				return
			case <-time.After(backoff):
			}
			if backoff < 30*time.Second {
				backoff *= 2
			}
			continue
		}

		var data tgUpdatesResp
		decErr := json.NewDecoder(resp.Body).Decode(&data)
		_ = resp.Body.Close()

		if decErr != nil || !data.OK {
			msg := "error leyendo Telegram"
			if data.Description != "" {
				msg = data.Description
			}
			s.setTelegramErr(msg)
			select {
			case <-ctx.Done():
				return
			case <-time.After(backoff):
			}
			if backoff < 30*time.Second {
				backoff *= 2
			}
			continue
		}

		backoff = 2 * time.Second
		s.setTelegramErr("")

		var maxID int64
		for _, upd := range data.Result {
			if upd.UpdateID > maxID {
				maxID = upd.UpdateID
			}
			s.processTelegramUpdate(ctx, token, allowedUser, upd)
		}

		if maxID > 0 {
			s.mu.Lock()
			if maxID > s.cfg.TelegramLastUpdateID {
				s.cfg.TelegramLastUpdateID = maxID
				cfgCopy := s.cfg
				s.mu.Unlock()
				_ = SaveConfig(s.configPath, cfgCopy)
			} else {
				s.mu.Unlock()
			}
		}
	}
}

func (s *Service) setTelegramErr(msg string) {
	s.mu.Lock()
	changed := s.tgErr != msg
	s.tgErr = msg
	s.mu.Unlock()
	if changed {
		s.notifyUI()
	}
}

func (s *Service) processTelegramUpdate(ctx context.Context, token string, allowedUser int64, upd tgUpdate) {
	msg := upd.Message
	if msg == nil || msg.From == nil || msg.Chat == nil {
		return
	}
	// Strict owner allowlist: silently ignore any message from another Telegram user.
	if msg.From.ID != allowedUser {
		return
	}

	if msg.Document != nil && msg.Document.FileID != "" {
		name := msg.Document.FileName
		if name == "" {
			name = "documento.bin"
		}
		if err := s.downloadTelegramFile(ctx, token, msg.Document.FileID, name); err == nil {
			_ = s.sendTelegramReply(ctx, token, msg.Chat.ID, "Archivo guardado en inbox/")
		} else {
			_ = s.sendTelegramReply(ctx, token, msg.Chat.ID, "Error guardando archivo: "+err.Error())
		}
	} else if len(msg.Photo) > 0 {
		best := msg.Photo[len(msg.Photo)-1]
		if err := s.downloadTelegramFile(ctx, token, best.FileID, "foto.jpg"); err == nil {
			_ = s.sendTelegramReply(ctx, token, msg.Chat.ID, "Foto guardada en inbox/")
		} else {
			_ = s.sendTelegramReply(ctx, token, msg.Chat.ID, "Error guardando foto: "+err.Error())
		}
	}

	text := strings.TrimSpace(msg.Text)
	if text == "" {
		text = strings.TrimSpace(msg.Caption)
	}
	if text != "" {
		_, savedNote, err := s.handleIncomingText("telegram", text)
		if err == nil {
			if savedNote {
				_ = s.sendTelegramReply(ctx, token, msg.Chat.ID, "Guardado en Notas")
			} else {
				_ = s.sendTelegramReply(ctx, token, msg.Chat.ID, "Recibido en PC")
			}
		}
	}
}

func (s *Service) downloadTelegramFile(ctx context.Context, token, fileID, fallbackName string) error {
	metaURL := fmt.Sprintf("https://api.telegram.org/bot%s/getFile?file_id=%s", token, fileID)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, metaURL, nil)
	if err != nil {
		return err
	}
	resp, err := s.tgClient.Do(req)
	if err != nil {
		return err
	}
	var gf tgGetFileResp
	decErr := json.NewDecoder(resp.Body).Decode(&gf)
	_ = resp.Body.Close()
	if decErr != nil || !gf.OK || gf.Result.FilePath == "" {
		return fmt.Errorf("no se pudo obtener ruta de archivo en Telegram")
	}

	name := fallbackName
	if name == "" || name == "foto.jpg" {
		if ext := filepath.Ext(gf.Result.FilePath); ext != "" {
			name = "foto" + ext
		}
	}

	dlURL := fmt.Sprintf("https://api.telegram.org/file/bot%s/%s", token, gf.Result.FilePath)
	dlReq, err := http.NewRequestWithContext(ctx, http.MethodGet, dlURL, nil)
	if err != nil {
		return err
	}
	dlResp, err := s.tgClient.Do(dlReq)
	if err != nil {
		return err
	}
	defer dlResp.Body.Close()
	if dlResp.StatusCode != http.StatusOK {
		return fmt.Errorf("descarga Telegram HTTP %d", dlResp.StatusCode)
	}

	_, err = s.saveInboxFile("telegram", name, dlResp.Body)
	return err
}

func (s *Service) sendTelegramReply(ctx context.Context, token string, chatID int64, text string) error {
	payload, _ := json.Marshal(map[string]any{
		"chat_id": chatID,
		"text":    text,
	})
	url := fmt.Sprintf("https://api.telegram.org/bot%s/sendMessage", token)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(payload))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := s.tgClient.Do(req)
	if err != nil {
		return err
	}
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("Telegram sendMessage HTTP %d", resp.StatusCode)
	}
	return nil
}

// SendToPhone sends text from PC to the configured Telegram user chat.
func (s *Service) SendToPhone(text string) (*db.BridgeItem, error) {
	text = strings.TrimSpace(text)
	if text == "" {
		return nil, fmt.Errorf("escribe un mensaje para enviar")
	}
	s.mu.RLock()
	token := s.cfg.TelegramToken
	userID := s.cfg.TelegramUserID
	s.mu.RUnlock()

	if token == "" || userID == 0 {
		return nil, fmt.Errorf("configura tu Bot Token y User ID de Telegram en Config")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	if err := s.sendTelegramReply(ctx, token, userID, text); err != nil {
		return nil, err
	}

	item, err := s.db.AddBridgeItem("pc", "text", text, "", "")
	if err != nil {
		return nil, err
	}
	s.notifyUI()
	return item, nil
}
