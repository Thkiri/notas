package bridge

import (
	"context"
	"crypto/subtle"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"strings"
	"time"
)

func (s *Service) HTTPHandler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/health", s.handleHealth)
	mux.HandleFunc("/send", s.handleSend)
	return mux
}

func (s *Service) startHTTP() {
	s.mu.Lock()
	port := s.cfg.Port
	s.httpErr = ""
	s.mu.Unlock()

	addr := fmt.Sprintf("0.0.0.0:%d", port)
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		s.mu.Lock()
		s.httpRun = false
		s.httpErr = fmt.Sprintf("puerto %d ocupado o bloqueado: %v", port, err)
		s.mu.Unlock()
		return
	}

	srv := &http.Server{
		Handler:           s.HTTPHandler(),
		ReadHeaderTimeout: 10 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       60 * time.Second,
	}

	s.mu.Lock()
	s.httpServer = srv
	s.httpRun = true
	s.httpErr = ""
	s.mu.Unlock()

	go func() {
		if err := srv.Serve(ln); err != nil && err != http.ErrServerClosed {
			s.mu.Lock()
			s.httpRun = false
			s.httpErr = err.Error()
			s.mu.Unlock()
			s.notifyUI()
		}
	}()
}

func (s *Service) stopHTTP() {
	s.mu.Lock()
	srv := s.httpServer
	s.httpServer = nil
	s.httpRun = false
	s.mu.Unlock()

	if srv != nil {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		_ = srv.Shutdown(ctx)
	}
}

func (s *Service) validateToken(provided string) bool {
	s.mu.RLock()
	expected := s.cfg.HTTPToken
	s.mu.RUnlock()
	if expected == "" || provided == "" {
		return false
	}
	return subtle.ConstantTimeCompare([]byte(expected), []byte(provided)) == 1
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}

func (s *Service) handleHealth(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]any{"ok": false, "error": "method not allowed"})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Service) handleSend(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]any{"ok": false, "error": "usa POST"})
		return
	}

	token := strings.TrimSpace(r.Header.Get("X-Bridge-Token"))
	if !s.validateToken(token) {
		writeJSON(w, http.StatusUnauthorized, map[string]any{"ok": false, "error": "token inválido o faltante"})
		return
	}

	r.Body = http.MaxBytesReader(w, r.Body, MaxUploadBytes)
	ct := strings.ToLower(strings.TrimSpace(r.Header.Get("Content-Type")))

	// 1. Multipart upload (file and/or text field)
	if strings.HasPrefix(ct, "multipart/form-data") {
		if err := r.ParseMultipartForm(16 << 20); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": "multipart inválido: " + err.Error()})
			return
		}
		if file, header, err := r.FormFile("file"); err == nil {
			defer file.Close()
			item, err := s.saveInboxFile("wifi", header.Filename, file)
			if err != nil {
				writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": err.Error()})
				return
			}
			writeJSON(w, http.StatusOK, map[string]any{"ok": true, "id": item.ID, "kind": "file", "file_name": item.FileName})
			return
		}
		text := strings.TrimSpace(r.FormValue("text"))
		if text == "" {
			text = strings.TrimSpace(r.FormValue("content"))
		}
		if text == "" {
			writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": "envía un campo 'file' o 'text'"})
			return
		}
		item, savedNote, err := s.handleIncomingText("wifi", text)
		if err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": err.Error()})
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "id": item.ID, "kind": "text", "saved_as_note": savedNote})
		return
	}

	// 2. JSON payload {"text": "..."} or {"content": "..."}
	if strings.HasPrefix(ct, "application/json") {
		var body struct {
			Text    string `json:"text"`
			Content string `json:"content"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": "JSON inválido"})
			return
		}
		text := strings.TrimSpace(body.Text)
		if text == "" {
			text = strings.TrimSpace(body.Content)
		}
		item, savedNote, err := s.handleIncomingText("wifi", text)
		if err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": err.Error()})
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "id": item.ID, "kind": "text", "saved_as_note": savedNote})
		return
	}

	// 3. Form URL-encoded or plain text
	if strings.HasPrefix(ct, "application/x-www-form-urlencoded") {
		if err := r.ParseForm(); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": "form inválido"})
			return
		}
		text := strings.TrimSpace(r.FormValue("text"))
		if text == "" {
			text = strings.TrimSpace(r.FormValue("content"))
		}
		item, savedNote, err := s.handleIncomingText("wifi", text)
		if err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": err.Error()})
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "id": item.ID, "kind": "text", "saved_as_note": savedNote})
		return
	}

	raw, err := io.ReadAll(r.Body)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": "no se pudo leer el cuerpo"})
		return
	}
	item, savedNote, err := s.handleIncomingText("wifi", string(raw))
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "id": item.ID, "kind": "text", "saved_as_note": savedNote})
}
