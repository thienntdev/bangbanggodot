package handler

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"log"
	"net/http"
	"sync"
	"time"

	"bangbang-server/game"

	"github.com/google/uuid"
)

const resumeTokenTTL = 7 * 24 * time.Hour

type resumeEntry struct {
	username  string
	expiresAt time.Time
}

// AuthHandler handles POST /api/auth for HTTP-based login and resume-token reconnect.
type AuthHandler struct {
	Store *game.Store

	mu           sync.RWMutex
	resumeTokens map[string]resumeEntry
}

type authRequest struct {
	Username string `json:"username"`
	Password string `json:"password"`
	Key      string `json:"key,omitempty"`
	Resume   string `json:"resume,omitempty"`
}

type authResponse struct {
	OK          bool                   `json:"ok"`
	Error       string                 `json:"error,omitempty"`
	Code        string                 `json:"code,omitempty"`
	AuthToken   string                 `json:"authToken,omitempty"`
	Account     map[string]interface{} `json:"account,omitempty"`
	ResumeToken string                 `json:"resumeToken,omitempty"`
}

func (h *AuthHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}

	var req authRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, authResponse{
			OK:    false,
			Error: "Dữ liệu đăng nhập không hợp lệ.",
			Code:  "PARSE",
		})
		return
	}

	if req.Resume != "" {
		h.handleResume(w, req.Resume)
		return
	}

	if req.Username == "" || req.Password == "" {
		writeJSON(w, http.StatusBadRequest, authResponse{
			OK:    false,
			Error: "Tên đăng nhập và mật khẩu không được để trống.",
			Code:  "MISSING",
		})
		return
	}

	log.Printf("[auth] login attempt: user=%s", req.Username)

	// Auto-register or authenticate
	char, err := h.Store.Register(req.Username, req.Password)
	if err != nil {
		writeJSON(w, http.StatusOK, authResponse{
			OK:    false,
			Error: err.Error(),
			Code:  "AUTH",
		})
		return
	}

	authToken := uuid.New().String()
	resumeToken := h.issueResumeToken(req.Username)

	log.Printf("[auth] login success: user=%s charID=%d", char.Name, char.CharID)

	writeJSON(w, http.StatusOK, authResponse{
		OK:        true,
		AuthToken: authToken,
		Account: map[string]interface{}{
			"username": req.Username,
			"name":     char.Name,
		},
		ResumeToken: resumeToken,
	})
}

func (h *AuthHandler) handleResume(w http.ResponseWriter, ticket string) {
	username, ok := h.lookupResumeToken(ticket)
	if !ok {
		writeJSON(w, http.StatusUnauthorized, authResponse{
			OK:    false,
			Error: "Phiên đăng nhập đã hết hạn, vui lòng đăng nhập lại.",
			Code:  "RESUME",
		})
		return
	}

	user := h.Store.GetUser(username)
	if user == nil || user.Status != 0 {
		writeJSON(w, http.StatusUnauthorized, authResponse{
			OK:    false,
			Error: "Tài khoản không hợp lệ hoặc đã bị khóa.",
			Code:  "RESUME",
		})
		return
	}

	char := h.Store.GetActiveCharacterByUsername(username)
	charName := username
	if char != nil && char.Name != "" {
		charName = char.Name
	}

	authToken := uuid.New().String()
	newResume := h.issueResumeToken(username)
	log.Printf("[auth] resume success: user=%s name=%s", username, charName)

	writeJSON(w, http.StatusOK, authResponse{
		OK:        true,
		AuthToken: authToken,
		Account: map[string]interface{}{
			"username": username,
			"name":     charName,
		},
		ResumeToken: newResume,
	})
}

func (h *AuthHandler) issueResumeToken(username string) string {
	buf := make([]byte, 24) // 48 hex chars: satisfies client auth_client.gd#resume_shape (40..64)
	if _, err := rand.Read(buf); err != nil {
		return uuid.New().String() + uuid.New().String()[:12]
	}
	token := hex.EncodeToString(buf)
	now := time.Now()

	h.mu.Lock()
	if h.resumeTokens == nil {
		h.resumeTokens = make(map[string]resumeEntry)
	}
	// Prune expired tokens opportunistically when map grows.
	if len(h.resumeTokens) > 1024 {
		for k, v := range h.resumeTokens {
			if now.After(v.expiresAt) {
				delete(h.resumeTokens, k)
			}
		}
	}
	h.resumeTokens[token] = resumeEntry{
		username:  username,
		expiresAt: now.Add(resumeTokenTTL),
	}
	h.mu.Unlock()
	if h.Store != nil {
		h.Store.SaveResumeToken(token, username, now.Add(resumeTokenTTL))
	}
	return token
}

func (h *AuthHandler) lookupResumeToken(token string) (string, bool) {
	if token == "" {
		return "", false
	}
	now := time.Now()
	h.mu.RLock()
	entry, ok := h.resumeTokens[token]
	h.mu.RUnlock()
	if !ok {
		if h.Store != nil {
			if username, exp, found := h.Store.LookupResumeToken(token); found {
				h.mu.Lock()
				if h.resumeTokens == nil {
					h.resumeTokens = make(map[string]resumeEntry)
				}
				h.resumeTokens[token] = resumeEntry{username: username, expiresAt: exp}
				h.mu.Unlock()
				return username, true
			}
		}
		return "", false
	}
	if now.After(entry.expiresAt) {
		h.mu.Lock()
		delete(h.resumeTokens, token)
		h.mu.Unlock()
		return "", false
	}
	return entry.username, true
}

func writeJSON(w http.ResponseWriter, status int, v interface{}) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(v)
}
