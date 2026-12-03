package cursor

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"fmt"
	"net/url"
	"strings"
	"sync"
	"time"
)

const (
	DefaultRedirectURI = "http://localhost:1455/auth/callback"
	DefaultScopes      = "openid profile email offline_access"
	SessionTTL         = 30 * time.Minute
)

type OAuthSession struct {
	State        string
	CodeVerifier string
	UUID         string
	RedirectURI  string
	ProxyURL     string
	CreatedAt    time.Time
}

type SessionStore struct {
	mu       sync.RWMutex
	sessions map[string]*OAuthSession
}

func NewSessionStore() *SessionStore {
	store := &SessionStore{sessions: make(map[string]*OAuthSession)}
	go store.cleanupLoop()
	return store
}

func (s *SessionStore) Set(id string, session *OAuthSession) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.sessions[id] = session
}

func (s *SessionStore) Get(id string) (*OAuthSession, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	session, ok := s.sessions[id]
	if !ok || time.Since(session.CreatedAt) > SessionTTL {
		return nil, false
	}
	return session, ok
}

func (s *SessionStore) cleanupLoop() {
	ticker := time.NewTicker(5 * time.Minute)
	defer ticker.Stop()
	for range ticker.C {
		s.mu.Lock()
		for id, session := range s.sessions {
			if time.Since(session.CreatedAt) > SessionTTL {
				delete(s.sessions, id)
			}
		}
		s.mu.Unlock()
	}
}

func GenerateState() (string, error) {
	return randomURLSafe(32)
}

func GenerateSessionID() (string, error) {
	return randomURLSafe(16)
}

func GenerateCodeVerifier() (string, error) {
	return randomURLSafe(64)
}

func GenerateCodeChallenge(verifier string) string {
	sum := sha256.Sum256([]byte(verifier))
	return base64.RawURLEncoding.EncodeToString(sum[:])
}

func randomURLSafe(n int) (string, error) {
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(b)[:n], nil
}

func ValidateRedirectURI(redirectURI string) (string, error) {
	redirectURI = strings.TrimSpace(redirectURI)
	if redirectURI == "" {
		return DefaultRedirectURI, nil
	}
	u, err := url.Parse(redirectURI)
	if err != nil {
		return "", err
	}
	if u.Scheme != "http" && u.Scheme != "https" {
		return "", fmt.Errorf("invalid redirect_uri scheme")
	}
	return redirectURI, nil
}
