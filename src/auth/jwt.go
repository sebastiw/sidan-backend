package auth

import (
	"errors"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

var (
	ErrInvalidToken = errors.New("invalid token")
	ErrExpiredToken = errors.New("token expired")
)

// JWTClaims represents the claims stored in JWT
type JWTClaims struct {
	MemberNumber int64    `json:"member_number"`
	Email        string   `json:"email"`
	Scopes       []string `json:"scopes"`
	Provider     string   `json:"provider"`
	jwt.RegisteredClaims
}

// Token lifetimes. Password logins are shorter than OAuth2 ones: they can't
// lean on the provider's own session/re-auth, and passwords are the weaker factor.
const PasswordProvider = "password"

func AccessTokenLifetime(provider string) time.Duration {
	if provider == PasswordProvider {
		return time.Hour
	}
	return 8 * time.Hour
}

// RefreshTokenLifetime is how long a refresh token lasts (and is extended by on each rotation).
func RefreshTokenLifetime(provider string) time.Duration {
	if provider == PasswordProvider {
		return 7 * 24 * time.Hour
	}
	return 30 * 24 * time.Hour
}

// MaxSessionLifetime is the hard cap, counted from the original login, after which
// refreshing stops and the member must log in again. 0 means no cap.
func MaxSessionLifetime(provider string) time.Duration {
	if provider == PasswordProvider {
		return 30 * 24 * time.Hour
	}
	return 0
}

// GenerateJWT creates a signed JWT token
func GenerateJWT(memberNumber int64, email string, scopes []string, provider string, secret []byte) (string, error) {
	now := time.Now()

	claims := &JWTClaims{
		MemberNumber: memberNumber,
		Email:        email,
		Scopes:       scopes,
		Provider:     provider,
		RegisteredClaims: jwt.RegisteredClaims{
			ExpiresAt: jwt.NewNumericDate(now.Add(AccessTokenLifetime(provider))),
			IssuedAt:  jwt.NewNumericDate(now),
			NotBefore: jwt.NewNumericDate(now),
			Issuer:    "sidan-backend",
			Subject:   email,
		},
	}

	token := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	return token.SignedString(secret)
}

// ValidateJWT validates and parses a JWT token
func ValidateJWT(tokenString string, secret []byte) (*JWTClaims, error) {
	token, err := jwt.ParseWithClaims(tokenString, &JWTClaims{}, func(token *jwt.Token) (interface{}, error) {
		// Verify signing method
		if _, ok := token.Method.(*jwt.SigningMethodHMAC); !ok {
			return nil, errors.New("unexpected signing method")
		}
		return secret, nil
	})
	
	if err != nil {
		if errors.Is(err, jwt.ErrTokenExpired) {
			return nil, ErrExpiredToken
		}
		return nil, ErrInvalidToken
	}
	
	if claims, ok := token.Claims.(*JWTClaims); ok && token.Valid {
		return claims, nil
	}
	
	return nil, ErrInvalidToken
}

// ExtractBearer extracts token from "Bearer <token>" format
func ExtractBearer(authHeader string) string {
	const prefix = "Bearer "
	if len(authHeader) > len(prefix) && authHeader[:len(prefix)] == prefix {
		return authHeader[len(prefix):]
	}
	return ""
}
