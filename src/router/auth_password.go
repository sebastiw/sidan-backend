package router

import (
	"encoding/json"
	"errors"
	"log/slog"
	"net"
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

// Failed attempts per client IP, in memory (reset on restart). Keyed on the IP
// (not the member number) so strangers can't lock a real member out.
var (
	loginMu       sync.Mutex
	loginFailures = map[string][]time.Time{}
)

// recentFailures drops expired entries for ip and returns how many are left.
func recentFailures(ip string) int {
	recent := loginFailures[ip][:0]
	for _, t := range loginFailures[ip] {
		if time.Since(t) < loginLockout {
			recent = append(recent, t)
		}
	}
	if len(recent) == 0 {
		delete(loginFailures, ip)
	} else {
		loginFailures[ip] = recent
	}
	return len(recent)
}

func loginLocked(ip string) bool {
	loginMu.Lock()
	defer loginMu.Unlock()
	return recentFailures(ip) >= maxLoginFailures
}

func loginFailed(ip string) {
	loginMu.Lock()
	defer loginMu.Unlock()
	loginFailures[ip] = append(loginFailures[ip], time.Now())

	if len(loginFailures) > 10000 { // sweep so the map can't grow without bound
		for k := range loginFailures {
			recentFailures(k)
		}
	}
}

// clientIP returns the caller's address. Behind our reverse proxy (nginx
// Proxy Manager in docker, private 172.16.0.0/12 range) the TCP peer is the
// proxy, so X-Real-IP is used, but only when the peer is a private/loopback
// address. Direct callers from the internet can't spoof it.
func clientIP(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		host = r.RemoteAddr
	}
	peer := net.ParseIP(host)
	if peer != nil && (peer.IsLoopback() || peer.IsPrivate()) {
		if real := net.ParseIP(strings.TrimSpace(r.Header.Get("X-Real-IP"))); real != nil {
			return real.String()
		}
	}
	return host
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

	ip := clientIP(r)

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

	if loginLocked(ip) {
		slog.Warn("password login locked", "member", number, "ip", ip)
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
		loginFailed(ip)
		slog.Warn("password login failed", "member", number, "ip", ip)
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
