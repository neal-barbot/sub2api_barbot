package cursor

import (
	"os"
	"strings"
	"time"
)

const (
	OAuthClientID     = "KbZUR41cY7W6zRSdpSUJ7I7mLYBKOCmB"
	OAuthTokenURL     = "https://api2.cursor.sh/oauth/token"
	OAuthAuthPollURL  = "https://api2.cursor.sh/auth/poll"
	APIBaseURL        = "https://api2.cursor.sh"

	DefaultAgentBin          = "agent"
	DefaultBridgeHost        = "127.0.0.1"
	DefaultBridgePort        = 18765
	DefaultBridgeTimeout     = 5 * time.Minute
	DefaultBridgeAPIKey      = "cursor-bridge-internal"
	InternalTokenHeader      = "X-Cursor-Access-Token"
	InternalBridgeAPIKey     = "X-Cursor-Bridge-Key"
)

// AgentBin returns the Cursor agent CLI binary path.
func AgentBin() string {
	for _, key := range []string{"CURSOR_AGENT_BIN", "CURSOR_CLI_BIN", "CURSOR_CLI_PATH"} {
		if v := strings.TrimSpace(os.Getenv(key)); v != "" {
			return v
		}
	}
	return DefaultAgentBin
}

// BridgeTimeout returns per-request timeout for agent completions.
func BridgeTimeout() time.Duration {
	raw := strings.TrimSpace(os.Getenv("CURSOR_BRIDGE_TIMEOUT_MS"))
	if raw == "" {
		return DefaultBridgeTimeout
	}
	if ms, err := parsePositiveInt(raw); err == nil && ms > 0 {
		return time.Duration(ms) * time.Millisecond
	}
	return DefaultBridgeTimeout
}

func parsePositiveInt(s string) (int64, error) {
	var n int64
	for _, c := range s {
		if c < '0' || c > '9' {
			return 0, os.ErrInvalid
		}
		n = n*10 + int64(c-'0')
	}
	return n, nil
}

// NormalizeModelID strips Cursor agent display suffixes like "composer-2 - Composer 2".
func NormalizeModelID(model string) string {
	trimmed := strings.TrimSpace(model)
	if trimmed == "" {
		return ""
	}
	if idx := strings.Index(trimmed, " - "); idx > 0 {
		return strings.TrimSpace(trimmed[:idx])
	}
	return trimmed
}
