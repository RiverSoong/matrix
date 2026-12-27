package mcp

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"strings"

	"github.com/riversoong/matrix/internal/settings"
	"github.com/riversoong/matrix/internal/store"
)

// TokenSettingKey stores the locally generated Bearer token in settings.
const TokenSettingKey = settings.KeyMCPToken

// GenerateToken returns a fresh 256-bit URL-safe token.
func GenerateToken() (string, error) {
	buf := make([]byte, 32)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(buf), nil
}

// LoadOrCreateToken restores the persisted token or generates and stores one.
func LoadOrCreateToken(repo store.Repository) (string, error) {
	token, err := repo.Setting(TokenSettingKey)
	if err != nil {
		return "", err
	}
	token = strings.TrimSpace(token)
	if token != "" {
		return token, nil
	}
	return RotateToken(repo)
}

// RotateToken replaces and persists the token with a newly generated one.
func RotateToken(repo store.Repository) (string, error) {
	token, err := GenerateToken()
	if err != nil {
		return "", err
	}
	if err := repo.SetSetting(TokenSettingKey, token); err != nil {
		return "", err
	}
	return token, nil
}

// bearerMatches compares the Authorization header with token in constant time.
func bearerMatches(header, token string) bool {
	if token == "" {
		return false
	}
	scheme, provided, ok := strings.Cut(strings.TrimSpace(header), " ")
	if !ok || !strings.EqualFold(scheme, "Bearer") {
		return false
	}
	provided = strings.TrimSpace(provided)
	return subtle.ConstantTimeCompare([]byte(provided), []byte(token)) == 1
}

// ErrTokenRequired is returned when remote access is attempted without a token.
var ErrTokenRequired = errors.New("mcp: token required for non-loopback access")
