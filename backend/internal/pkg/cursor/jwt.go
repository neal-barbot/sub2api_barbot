package cursor

import (
	"encoding/base64"
	"encoding/json"
	"strings"
	"time"
)

type jwtClaims struct {
	Exp   int64  `json:"exp"`
	Email string `json:"email"`
	Sub   string `json:"sub"`
}

// DecodeJWTClaims decodes JWT payload without signature verification.
func DecodeJWTClaims(token string) (*jwtClaims, error) {
	token = strings.TrimSpace(token)
	parts := strings.Split(token, ".")
	if len(parts) < 2 {
		return nil, errInvalidJWT
	}
	payload, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		return nil, err
	}
	var claims jwtClaims
	if err := json.Unmarshal(payload, &claims); err != nil {
		return nil, err
	}
	return &claims, nil
}

// TokenExpiresAt returns expiry time from JWT exp claim.
func TokenExpiresAt(token string) *time.Time {
	claims, err := DecodeJWTClaims(token)
	if err != nil || claims.Exp <= 0 {
		return nil
	}
	t := time.Unix(claims.Exp, 0)
	return &t
}

// TokenEmail extracts email from JWT when present.
func TokenEmail(token string) string {
	claims, err := DecodeJWTClaims(token)
	if err != nil {
		return ""
	}
	return strings.TrimSpace(claims.Email)
}

var errInvalidJWT = &jwtError{"invalid jwt"}

type jwtError struct{ msg string }

func (e *jwtError) Error() string { return e.msg }
