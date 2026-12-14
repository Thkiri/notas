package tests

import (
	"bytes"
	"encoding/json"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"secondbrain/internal/bridge"
	"secondbrain/internal/db"
	"secondbrain/internal/platform"
)

func TestDPAPIRoundTrip(t *testing.T) {
	secret := "123456:ABC-DEF_super_secret_token"
	enc, err := platform.ProtectSecret(secret)
	if err != nil {
		t.Fatalf("ProtectSecret failed: %v", err)
	}
	if enc == "" || strings.Contains(enc, secret) {
		t.Fatalf("expected encrypted opaque output, got %q", enc)
	}
	dec, err := platform.UnprotectSecret(enc)
	if err != nil {
		t.Fatalf("UnprotectSecret failed: %v", err)
	}
	if dec != secret {
		t.Fatalf("got %q, want %q", dec, secret)
	}
}

func TestBridgeHTTPAuthUploadAndNota(t *testing.T) {
	dir := t.TempDir()
	notesDB, err := db.OpenNotesDB(filepath.Join(dir, "notes.db"))
	if err != nil {
		t.Fatalf("OpenNotesDB failed: %v", err)
	}
	defer notesDB.Close()

	svc, err := bridge.NewService(dir, notesDB, nil)
	if err != nil {
		t.Fatalf("bridge.NewService failed: %v", err)
	}

	st, err := svc.GetState()
	if err != nil {
		t.Fatalf("GetState failed: %v", err)
	}
	token := st.Config.HTTPToken
	if len(token) != 64 {
		t.Fatalf("expected 64-char hex token, got len=%d", len(token))
	}

	// Verify bridge.json does NOT store the plaintext token
	rawCfg, err := os.ReadFile(filepath.Join(dir, "bridge.json"))
	if err != nil {
		t.Fatalf("bridge.json missing: %v", err)
	}
	if strings.Contains(string(rawCfg), token) {
		t.Fatalf("bridge.json should store DPAPI-encrypted token, not plaintext")
	}

	handler := svc.HTTPHandler()

	// 1. Health check
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/health", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("/health expected 200, got %d", rec.Code)
	}

	// 2. Unauthorized without token or with wrong token
	rec = httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/send", strings.NewReader("hola"))
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 without token, got %d", rec.Code)
	}

	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodPost, "/send", strings.NewReader("hola"))
	req.Header.Set("X-Bridge-Token", "wrong-token")
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 with wrong token, got %d", rec.Code)
	}

	// 3. Valid JSON text + /nota auto-creates a note in SQLite
	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodPost, "/send", strings.NewReader(`{"text":"/nota # Desde Android\nPrueba #puente"}`))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Bridge-Token", token)
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 for JSON /nota, got %d: %s", rec.Code, rec.Body.String())
	}
	var resp map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil || resp["saved_as_note"] != true {
		t.Fatalf("expected saved_as_note=true, got %s", rec.Body.String())
	}
	notes, err := notesDB.ListNotes("Android", "")
	if err != nil || len(notes) != 1 {
		t.Fatalf("expected note auto-created in SQLite, got %d (err=%v)", len(notes), err)
	}

	// 4. Multipart file upload with path-traversal filename sanitized inside inbox/
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	fw, err := mw.CreateFormFile("file", `..\..\evil_photo.txt`)
	if err != nil {
		t.Fatalf("CreateFormFile failed: %v", err)
	}
	_, _ = fw.Write([]byte("contenido de prueba"))
	_ = mw.Close()

	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodPost, "/send", &buf)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	req.Header.Set("X-Bridge-Token", token)
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 for file upload, got %d: %s", rec.Code, rec.Body.String())
	}

	items, err := notesDB.ListBridgeItems(10)
	if err != nil || len(items) != 2 {
		t.Fatalf("expected 2 bridge items, got %d (err=%v)", len(items), err)
	}
	fileItem := items[0]
	if fileItem.Kind != "file" || !strings.HasPrefix(fileItem.FilePath, svc.InboxDir()) {
		t.Fatalf("expected file safely stored inside inboxDir, got %+v", fileItem)
	}

	// 5. RegenerateToken invalidates old token
	newTok, err := svc.RegenerateToken()
	if err != nil || newTok == token || len(newTok) != 64 {
		t.Fatalf("RegenerateToken failed: %v", err)
	}
	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodPost, "/send", strings.NewReader("viejo"))
	req.Header.Set("X-Bridge-Token", token)
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("expected old token to be rejected after regeneration, got %d", rec.Code)
	}

	// 6. DeleteBridgeItem
	ok, err := notesDB.DeleteBridgeItem(fileItem.ID)
	if err != nil || !ok {
		t.Fatalf("DeleteBridgeItem failed: ok=%v err=%v", ok, err)
	}
}
