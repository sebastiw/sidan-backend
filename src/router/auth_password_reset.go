package router

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/smtp"
	"net/url"
	"strconv"
	"strings"
	"time"

	"golang.org/x/crypto/bcrypt"
	"gorm.io/gorm"

	"github.com/sebastiw/sidan-backend/src/config"
)

const (
	resetTokenLifetime = time.Hour
	minPasswordLen     = 8
	maxPasswordLen     = 72 // bcrypt ignores everything after 72 bytes
)

// parseMemberUsername accepts "#<number>" only (see PasswordLogin).
func parseMemberUsername(username string) (int64, error) {
	username = strings.TrimSpace(username)
	if !strings.HasPrefix(username, "#") {
		return 0, errors.New("username must start with #")
	}
	number, err := strconv.ParseInt(username[1:], 10, 64)
	if err != nil {
		return 0, err
	}
	if number <= 0 {
		return 0, errors.New("invalid member number")
	}
	return number, nil
}

// PasswordForgot emails a one-time reset token to the member.
// Always answers 200, so it can't be used to find out which members exist.
// POST /auth/password/forgot  {"username": "#1234"}
func (h *AuthHandler) PasswordForgot(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Username string `json:"username"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&req); err != nil {
		http.Error(w, `{"error":"username required"}`, http.StatusBadRequest)
		return
	}

	// Every request counts against the same per-IP limit as failed logins.
	ip := clientIP(r)
	if loginLocked(ip) {
		http.Error(w, `{"error":"too many attempts, try again later"}`, http.StatusTooManyRequests)
		return
	}
	loginFailed(ip)

	respond := func() {
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]string{"result": "ok"})
	}

	number, err := parseMemberUsername(req.Username)
	if err != nil {
		respond()
		return
	}
	member, err := h.db.ReadMemberByNumber(number)
	if errors.Is(err, gorm.ErrRecordNotFound) {
		respond()
		return
	}
	if err != nil {
		slog.Error("failed to read member", "error", err)
		http.Error(w, `{"error":"database error"}`, http.StatusInternalServerError)
		return
	}
	if member.Isvalid == nil || !*member.Isvalid || member.Email == nil || *member.Email == "" {
		respond()
		return
	}
	email := *member.Email

	// Hash, store and send in the background so the response time is the same
	// whether or not the member exists.
	go func() {
		raw := make([]byte, 32)
		if _, err := rand.Read(raw); err != nil {
			slog.Error("reset token generation failed", "error", err)
			return
		}
		token := hex.EncodeToString(raw) // 64 chars, under bcrypt's 72 byte limit
		hash, err := bcrypt.GenerateFromPassword([]byte(token), bcrypt.DefaultCost)
		if err != nil {
			slog.Error("reset token hashing failed", "error", err)
			return
		}
		if err := h.db.SetPasswordReset(number, string(hash), time.Now().Add(resetTokenLifetime)); err != nil {
			slog.Error("failed to store reset token", "member", number, "error", err)
			return
		}
		if err := sendResetMail(email, number, token); err != nil {
			slog.Error("failed to send reset mail", "member", number, "error", err)
			return
		}
		slog.Info("password reset requested", "member", number)
	}()

	respond()
}

// PasswordReset sets a new password using the emailed token.
// POST /auth/password/reset  {"username": "#1234", "token": "...", "password": "..."}
func (h *AuthHandler) PasswordReset(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Username string `json:"username"`
		Token    string `json:"token"`
		Password string `json:"password"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&req); err != nil || req.Token == "" {
		http.Error(w, `{"error":"username, token and password required"}`, http.StatusBadRequest)
		return
	}
	if len(req.Password) < minPasswordLen || len(req.Password) > maxPasswordLen {
		http.Error(w, fmt.Sprintf(`{"error":"password must be %d-%d bytes"}`, minPasswordLen, maxPasswordLen), http.StatusBadRequest)
		return
	}

	ip := clientIP(r)
	if loginLocked(ip) {
		http.Error(w, `{"error":"too many attempts, try again later"}`, http.StatusTooManyRequests)
		return
	}

	invalid := func() {
		loginFailed(ip)
		http.Error(w, `{"error":"invalid or expired token"}`, http.StatusBadRequest)
	}

	number, err := parseMemberUsername(req.Username)
	if err != nil {
		invalid()
		return
	}
	member, err := h.db.ReadMemberByNumber(number)
	if errors.Is(err, gorm.ErrRecordNotFound) {
		member, err = nil, nil
	}
	if err != nil {
		slog.Error("failed to read member", "error", err)
		http.Error(w, `{"error":"database error"}`, http.StatusInternalServerError)
		return
	}

	hash := dummyHash // same bcrypt cost whether or not a token exists
	valid := member != nil && member.Isvalid != nil && *member.Isvalid &&
		member.PasswordResetHash != nil && member.PasswordResetExpires != nil &&
		time.Now().Before(*member.PasswordResetExpires)
	if valid {
		hash = []byte(*member.PasswordResetHash)
	}
	if bcrypt.CompareHashAndPassword(hash, []byte(req.Token)) != nil || !valid {
		slog.Warn("password reset failed", "member", number, "ip", ip)
		invalid()
		return
	}

	newHash, err := bcrypt.GenerateFromPassword([]byte(req.Password), 12)
	if err != nil {
		http.Error(w, `{"error":"internal error"}`, http.StatusInternalServerError)
		return
	}
	if err := h.db.ResetPassword(number, string(newHash)); err != nil {
		slog.Error("failed to reset password", "member", number, "error", err)
		http.Error(w, `{"error":"database error"}`, http.StatusInternalServerError)
		return
	}

	slog.Info("password reset", "member", number, "ip", ip)
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]string{"result": "ok"})
}

func sendResetMail(to string, number int64, token string) error {
	cfg := config.GetMail()

	link := ""
	if cfg.ResetURL != "" {
		link = fmt.Sprintf("\r\n%s?username=%s&token=%s\r\n", cfg.ResetURL, url.QueryEscape("#"+strconv.FormatInt(number, 10)), token)
	}
	body := fmt.Sprintf("Någon (förhoppningsvis du) har begärt nytt lösenord för #%d.\r\n"+
		"%s\r\nÅterställningskod: %s\r\n\r\n"+
		"Koden gäller i %d minuter. Har du inte begärt detta kan du ignorera mejlet.\r\n",
		number, link, token, int(resetTokenLifetime.Minutes()))

	msg := []byte("From: " + cfg.From + "\r\n" +
		"To: " + to + "\r\n" +
		"Subject: =?UTF-8?B?Tnl0dCBsw7ZzZW5vcmQ=?=\r\n" + // "Nytt lösenord"
		"MIME-Version: 1.0\r\n" +
		"Content-Type: text/plain; charset=UTF-8\r\n" +
		"\r\n" + body)

	var auth smtp.Auth
	if cfg.User != "" {
		auth = smtp.PlainAuth("", cfg.User, cfg.Password, cfg.Host)
	}
	return smtp.SendMail(fmt.Sprintf("%s:%d", cfg.Host, cfg.Port), auth, cfg.From, []string{to}, msg)
}
