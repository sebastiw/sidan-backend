package router

import (
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"golang.org/x/crypto/bcrypt"
	"gorm.io/gorm"

	"github.com/sebastiw/sidan-backend/src/auth"
	"github.com/sebastiw/sidan-backend/src/config"
	"github.com/sebastiw/sidan-backend/src/models"
)

const (
	maxLoginFailures = 5
	loginLockout     = 15 * time.Minute
)

// Failed attempts per member number, in memory (reset on restart).
var (
	loginMu       sync.Mutex
	loginFailures = map[int64][]time.Time{}
)

func loginLocked(number int64) bool {
	loginMu.Lock()
	defer loginMu.Unlock()
	recent := loginFailures[number][:0]
	for _, t := range loginFailures[number] {
		if time.Since(t) < loginLockout {
			recent = append(recent, t)
		}
	}
	loginFailures[number] = recent
	return len(recent) >= maxLoginFailures
}

func loginFailed(number int64) {
	loginMu.Lock()
	defer loginMu.Unlock()
	loginFailures[number] = append(loginFailures[number], time.Now())
}

// dummyHash makes unknown members cost the same bcrypt time as wrong passwords.
var dummyHash, _ = bcrypt.GenerateFromPassword([]byte("dummy"), 12)

// PasswordLogin authenticates a member with number + password and issues the
// same access/refresh tokens as the OAuth2 callback.
// POST /auth/password/login  {"username": "#1234", "password": "..."}
func (h *AuthHandler) PasswordLogin(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Username string `json:"username"`
		Password string `json:"password"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&req); err != nil || req.Password == "" {
		http.Error(w, `{"error":"username and password required"}`, http.StatusBadRequest)
		return
	}

	// Username is "#<number>". P/S (prospect/suspect) are not supported yet,
	// but the prefix is required so they can be added without ambiguity.
	username := strings.TrimSpace(req.Username)
	if !strings.HasPrefix(username, "#") {
		http.Error(w, `{"error":"invalid credentials"}`, http.StatusUnauthorized)
		return
	}
	number, err := strconv.ParseInt(username[1:], 10, 64)
	if err != nil || number <= 0 {
		http.Error(w, `{"error":"invalid credentials"}`, http.StatusUnauthorized)
		return
	}

	if loginLocked(number) {
		slog.Warn("password login locked", "member", number)
		http.Error(w, `{"error":"too many attempts, try again later"}`, http.StatusTooManyRequests)
		return
	}

	member, err := h.db.ReadMemberByNumber(number)
	if errors.Is(err, gorm.ErrRecordNotFound) {
		member, err = nil, nil // unknown member: handled below like a wrong password
	}
	if err != nil {
		slog.Error("failed to read member", "error", err)
		http.Error(w, `{"error":"database error"}`, http.StatusInternalServerError)
		return
	}

	hash := dummyHash
	valid := member != nil && member.Isvalid != nil && *member.Isvalid
	if valid && member.Password != nil && *member.Password != "" {
		hash = []byte(*member.Password)
	} else {
		valid = false
	}
	if bcrypt.CompareHashAndPassword(hash, []byte(req.Password)) != nil || !valid {
		loginFailed(number)
		slog.Warn("password login failed", "member", number)
		http.Error(w, `{"error":"invalid credentials"}`, http.StatusUnauthorized)
		return
	}

	email := ""
	if member.Email != nil {
		email = *member.Email
	}
	scopes := getScopesForMemberType(member)
	jwtToken, err := auth.GenerateJWT(member.Number, email, scopes, auth.PasswordProvider, config.GetJWTSecret())
	if err != nil {
		slog.Error("JWT generation failed", "error", err)
		http.Error(w, `{"error":"token generation failed"}`, http.StatusInternalServerError)
		return
	}

	refreshToken := auth.GenerateState()
	now := time.Now()
	session := &models.Session{
		Token:        refreshToken,
		MemberNumber: member.Number,
		Email:        email,
		Provider:     auth.PasswordProvider,
		ExpiresAt:    now.Add(auth.RefreshTokenLifetime(auth.PasswordProvider)),
		LoginAt:      now,
	}
	if err := h.db.CreateSession(session); err != nil {
		slog.Error("failed to store session", "error", err)
		http.Error(w, `{"error":"storage error"}`, http.StatusInternalServerError)
		return
	}

	slog.Info("login successful", "provider", "password", "member", member.Number)

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]interface{}{
		"access_token":  jwtToken,
		"refresh_token": refreshToken,
		"token_type":    "Bearer",
		"expires_in":    int(auth.AccessTokenLifetime(auth.PasswordProvider).Seconds()),
		"member":        map[string]interface{}{"number": member.Number, "email": email},
		"scopes":        scopes,
	})
}
