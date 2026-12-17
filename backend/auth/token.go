// Package auth issues and verifies the JWTs that every MangaHub server
// accepts, and hashes passwords with bcrypt.
package auth

import (
	"errors"
	"strconv"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

const (
	RoleUser  = "user"
	RoleAdmin = "admin"
	// RoleService is carried by the token the backend mints for itself when
	// it calls a catalog method that changes data (UpdateChapters).
	RoleService = "service"

	TokenTTL = 24 * time.Hour
)

var ErrInvalidToken = errors.New("invalid or expired token")

// Claims is the payload of a MangaHub token.
type Claims struct {
	UserID   int64  `json:"uid"`
	Username string `json:"username"`
	Role     string `json:"role"`
	jwt.RegisteredClaims
}

// Expired reports whether the token's expiry time has passed. A long-lived
// TCP session keeps the claims it authenticated with, so per-user calls
// check this again instead of trusting them forever.
func (c *Claims) Expired(now time.Time) bool {
	return c.ExpiresAt != nil && !now.Before(c.ExpiresAt.Time)
}

// TokenManager signs and checks HS256 tokens. The backend and the catalog
// share the secret, so the catalog accepts the service token the backend
// issues, and the HTTP, TCP, UDP and WebSocket servers accept user tokens.
type TokenManager struct {
	secret []byte
	ttl    time.Duration
}

func NewTokenManager(secret string, ttl time.Duration) *TokenManager {
	return &TokenManager{secret: []byte(secret), ttl: ttl}
}

func (m *TokenManager) Issue(userID int64, username, role string) (string, error) {
	token, _, err := m.IssueWithExpiry(userID, username, role)
	return token, err
}

// IssueWithExpiry signs a token and also returns when it expires, so callers
// can report the expiry without parsing the token they just signed.
func (m *TokenManager) IssueWithExpiry(userID int64, username, role string) (string, time.Time, error) {
	now := time.Now()
	expires := now.Add(m.ttl)
	claims := Claims{
		UserID:   userID,
		Username: username,
		Role:     role,
		RegisteredClaims: jwt.RegisteredClaims{
			Issuer:    "mangahub",
			Subject:   strconv.FormatInt(userID, 10),
			IssuedAt:  jwt.NewNumericDate(now),
			ExpiresAt: jwt.NewNumericDate(expires),
		},
	}
	token, err := jwt.NewWithClaims(jwt.SigningMethodHS256, claims).SignedString(m.secret)
	return token, expires, err
}

func (m *TokenManager) Verify(token string) (*Claims, error) {
	claims := &Claims{}
	parsed, err := jwt.ParseWithClaims(token, claims,
		func(*jwt.Token) (any, error) { return m.secret, nil },
		jwt.WithValidMethods([]string{jwt.SigningMethodHS256.Alg()}),
	)
	if err != nil || !parsed.Valid {
		return nil, ErrInvalidToken
	}
	return claims, nil
}
