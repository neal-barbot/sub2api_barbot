package cursor

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

type OAuthClient struct {
	httpClient *http.Client
}

func NewOAuthClient() *OAuthClient {
	return &OAuthClient{
		httpClient: &http.Client{Timeout: 30 * time.Second},
	}
}

type RefreshTokenRequest struct {
	GrantType    string `json:"grant_type"`
	ClientID     string `json:"client_id"`
	RefreshToken string `json:"refresh_token"`
}

type RefreshTokenResponse struct {
	AccessToken  string `json:"access_token"`
	IDToken      string `json:"id_token"`
	RefreshToken string `json:"refresh_token"`
	ShouldLogout bool   `json:"shouldLogout"`
	ExpiresIn    int64  `json:"expires_in"`
}

type ExchangeCodeRequest struct {
	GrantType    string `json:"grant_type"`
	ClientID     string `json:"client_id"`
	Code         string `json:"code"`
	RedirectURI  string `json:"redirect_uri"`
	CodeVerifier string `json:"code_verifier"`
}

type TokenInfo struct {
	AccessToken  string
	RefreshToken string
	IDToken      string
	ExpiresAt    *time.Time
	Email        string
	ShouldLogout bool
}

func (c *OAuthClient) RefreshToken(ctx context.Context, refreshToken, proxyURL string) (*TokenInfo, error) {
	refreshToken = strings.TrimSpace(refreshToken)
	if refreshToken == "" {
		return nil, fmt.Errorf("refresh_token is required")
	}
	body, err := json.Marshal(RefreshTokenRequest{
		GrantType:    "refresh_token",
		ClientID:     OAuthClientID,
		RefreshToken: refreshToken,
	})
	if err != nil {
		return nil, err
	}
	return c.postToken(ctx, body, proxyURL)
}

type pollLoginResponse struct {
	AccessToken  string `json:"accessToken"`
	RefreshToken string `json:"refreshToken"`
}

func (c *OAuthClient) PollLogin(ctx context.Context, loginUUID, verifier, proxyURL string) (*TokenInfo, error) {
	loginUUID = strings.TrimSpace(loginUUID)
	verifier = strings.TrimSpace(verifier)
	if loginUUID == "" || verifier == "" {
		return nil, fmt.Errorf("uuid and verifier are required")
	}

	client := c.httpClient
	if proxyURL != "" {
		_ = proxyURL
	}

	const maxAttempts = 120
	baseDelay := time.Second
	maxDelay := 3 * time.Second
	failures := 0

	for attempt := 0; attempt < maxAttempts; attempt++ {
		if err := ctx.Err(); err != nil {
			return nil, err
		}

		pollURL := fmt.Sprintf("%s?uuid=%s&verifier=%s", OAuthAuthPollURL, url.QueryEscape(loginUUID), url.QueryEscape(verifier))
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, pollURL, nil)
		if err != nil {
			return nil, err
		}
		req.Header.Set("Content-Type", "application/json")

		resp, err := client.Do(req)
		if err != nil {
			failures++
			if failures >= 3 {
				return nil, err
			}
			time.Sleep(backoffDelay(attempt, baseDelay, maxDelay))
			continue
		}

		body, readErr := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
		_ = resp.Body.Close()
		if readErr != nil {
			failures++
			if failures >= 3 {
				return nil, readErr
			}
			time.Sleep(backoffDelay(attempt, baseDelay, maxDelay))
			continue
		}

		if resp.StatusCode == http.StatusNotFound {
			failures = 0
			time.Sleep(backoffDelay(attempt, baseDelay, maxDelay))
			continue
		}
		if resp.StatusCode >= 400 {
			failures++
			if failures >= 3 {
				return nil, fmt.Errorf("cursor auth poll failed: status=%d body=%s", resp.StatusCode, string(body))
			}
			time.Sleep(backoffDelay(attempt, baseDelay, maxDelay))
			continue
		}

		var parsed pollLoginResponse
		if err := json.Unmarshal(body, &parsed); err != nil {
			return nil, err
		}
		accessToken := strings.TrimSpace(parsed.AccessToken)
		refreshToken := strings.TrimSpace(parsed.RefreshToken)
		if accessToken == "" || refreshToken == "" {
			failures++
			if failures >= 3 {
				return nil, fmt.Errorf("cursor auth poll returned empty tokens")
			}
			time.Sleep(backoffDelay(attempt, baseDelay, maxDelay))
			continue
		}

		info := &TokenInfo{
			AccessToken:  accessToken,
			RefreshToken: refreshToken,
			ExpiresAt:    TokenExpiresAt(accessToken),
			Email:        TokenEmail(accessToken),
		}
		return info, nil
	}

	return nil, fmt.Errorf("cursor login timed out waiting for browser authentication")
}

func backoffDelay(attempt int, base, max time.Duration) time.Duration {
	delay := base
	for i := 0; i < attempt && delay < max; i++ {
		delay = time.Duration(float64(delay) * 1.2)
		if delay > max {
			delay = max
		}
	}
	return delay
}

func (c *OAuthClient) ExchangeCode(ctx context.Context, code, redirectURI, codeVerifier, proxyURL string) (*TokenInfo, error) {
	code = strings.TrimSpace(code)
	if code == "" {
		return nil, fmt.Errorf("code is required")
	}
	body, err := json.Marshal(ExchangeCodeRequest{
		GrantType:    "authorization_code",
		ClientID:     OAuthClientID,
		Code:         code,
		RedirectURI:  redirectURI,
		CodeVerifier: codeVerifier,
	})
	if err != nil {
		return nil, err
	}
	return c.postToken(ctx, body, proxyURL)
}

func (c *OAuthClient) postToken(ctx context.Context, body []byte, proxyURL string) (*TokenInfo, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, OAuthTokenURL, bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")

	client := c.httpClient
	if proxyURL != "" {
		// proxyURL is passed through by caller's transport when integrated with proxyutil
		_ = proxyURL
	}

	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer func() { _ = resp.Body.Close() }()

	respBody, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return nil, err
	}
	if resp.StatusCode >= 400 {
		return nil, fmt.Errorf("cursor oauth token request failed: status=%d body=%s", resp.StatusCode, string(respBody))
	}

	var parsed RefreshTokenResponse
	if err := json.Unmarshal(respBody, &parsed); err != nil {
		return nil, err
	}
	if parsed.ShouldLogout || strings.TrimSpace(parsed.AccessToken) == "" {
		return &TokenInfo{ShouldLogout: true}, fmt.Errorf("cursor refresh token invalid or expired")
	}

	info := &TokenInfo{
		AccessToken:  strings.TrimSpace(parsed.AccessToken),
		RefreshToken: strings.TrimSpace(parsed.RefreshToken),
		IDToken:      strings.TrimSpace(parsed.IDToken),
		ShouldLogout: parsed.ShouldLogout,
	}
	if parsed.ExpiresIn > 0 {
		t := time.Now().Add(time.Duration(parsed.ExpiresIn) * time.Second)
		info.ExpiresAt = &t
	} else if exp := TokenExpiresAt(info.AccessToken); exp != nil {
		info.ExpiresAt = exp
	}
	info.Email = TokenEmail(info.AccessToken)
	if info.Email == "" && info.IDToken != "" {
		info.Email = TokenEmail(info.IDToken)
	}
	return info, nil
}
