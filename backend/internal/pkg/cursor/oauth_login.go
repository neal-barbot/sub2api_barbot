package cursor

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"fmt"
	"strings"

	"github.com/google/uuid"
)

const CursorWebsiteURL = "https://cursor.com"

// CLILoginSession holds the Cursor CLI browser login handshake metadata.
type CLILoginSession struct {
	UUID      string
	Verifier  string
	Challenge string
	LoginURL  string
}

func NewCLILoginSession() (*CLILoginSession, error) {
	verifierBytes := make([]byte, 32)
	if _, err := rand.Read(verifierBytes); err != nil {
		return nil, err
	}
	verifier := base64URLEncodeNoPad(verifierBytes)
	sum := sha256.Sum256([]byte(verifier))
	challenge := base64URLEncodeNoPad(sum[:])
	loginUUID := uuid.NewString()
	loginURL := fmt.Sprintf(
		"%s/loginDeepControl?challenge=%s&uuid=%s&mode=login&redirectTarget=cli",
		CursorWebsiteURL,
		challenge,
		loginUUID,
	)
	return &CLILoginSession{
		UUID:      loginUUID,
		Verifier:  verifier,
		Challenge: challenge,
		LoginURL:  loginURL,
	}, nil
}

func base64URLEncodeNoPad(b []byte) string {
	return strings.TrimRight(base64.URLEncoding.EncodeToString(b), "=")
}
