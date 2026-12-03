package service

import (
	"context"
	"crypto/subtle"
	"fmt"
	"net/http"
	"strings"
	"time"

	infraerrors "github.com/Wei-Shaw/sub2api/internal/pkg/errors"
	cursorpkg "github.com/Wei-Shaw/sub2api/internal/pkg/cursor"
)

type CursorOAuthService struct {
	sessionStore *cursorpkg.SessionStore
	proxyRepo    ProxyRepository
	oauthClient  *cursorpkg.OAuthClient
	dashboard    *cursorpkg.DashboardClient
}

func NewCursorOAuthService(proxyRepo ProxyRepository) *CursorOAuthService {
	return &CursorOAuthService{
		sessionStore: cursorpkg.NewSessionStore(),
		proxyRepo:    proxyRepo,
		oauthClient:  cursorpkg.NewOAuthClient(),
		dashboard:    cursorpkg.NewDashboardClient(),
	}
}

type CursorAuthURLResult struct {
	AuthURL   string `json:"auth_url"`
	SessionID string `json:"session_id"`
}

type CursorTokenInfo struct {
	AccessToken  string `json:"access_token"`
	RefreshToken string `json:"refresh_token"`
	IDToken      string `json:"id_token,omitempty"`
	ExpiresAt    int64  `json:"expires_at,omitempty"`
	Email        string `json:"email,omitempty"`
	PlanType     string `json:"plan_type,omitempty"`
}

type CursorExchangeCodeInput struct {
	SessionID   string
	Code        string
	State       string
	RedirectURI string
	ProxyID     *int64
}

type CursorImportTokenInput struct {
	AccessToken  string
	RefreshToken string
	ProxyID      *int64
}

func (s *CursorOAuthService) GenerateAuthURL(ctx context.Context, proxyID *int64, redirectURI string) (*CursorAuthURLResult, error) {
	loginSession, err := cursorpkg.NewCLILoginSession()
	if err != nil {
		return nil, infraerrors.Newf(http.StatusInternalServerError, "CURSOR_OAUTH_SESSION_FAILED", "failed to create login session: %v", err)
	}
	sessionID, err := cursorpkg.GenerateSessionID()
	if err != nil {
		return nil, infraerrors.Newf(http.StatusInternalServerError, "CURSOR_OAUTH_SESSION_FAILED", "failed to generate session id: %v", err)
	}
	proxyURL, err := s.resolveProxyURL(ctx, proxyID)
	if err != nil {
		return nil, err
	}
	s.sessionStore.Set(sessionID, &cursorpkg.OAuthSession{
		CodeVerifier: loginSession.Verifier,
		UUID:         loginSession.UUID,
		RedirectURI:  redirectURI,
		ProxyURL:     proxyURL,
		CreatedAt:    time.Now(),
	})
	return &CursorAuthURLResult{AuthURL: loginSession.LoginURL, SessionID: sessionID}, nil
}

func (s *CursorOAuthService) ExchangeCode(ctx context.Context, input *CursorExchangeCodeInput) (*CursorTokenInfo, error) {
	session, ok := s.sessionStore.Get(input.SessionID)
	if !ok {
		return nil, infraerrors.New(http.StatusBadRequest, "CURSOR_OAUTH_SESSION_NOT_FOUND", "session not found or expired")
	}
	proxyURL := session.ProxyURL
	if input.ProxyID != nil {
		var err error
		proxyURL, err = s.resolveProxyURL(ctx, input.ProxyID)
		if err != nil {
			return nil, err
		}
	}

	if strings.TrimSpace(session.UUID) != "" {
		token, err := s.oauthClient.PollLogin(ctx, session.UUID, session.CodeVerifier, proxyURL)
		if err != nil {
			return nil, infraerrors.Newf(http.StatusBadRequest, "CURSOR_OAUTH_POLL_FAILED", "login poll failed: %v", err)
		}
		return s.toTokenInfo(token), nil
	}

	if input.State == "" || subtle.ConstantTimeCompare([]byte(input.State), []byte(session.State)) != 1 {
		return nil, infraerrors.New(http.StatusBadRequest, "CURSOR_OAUTH_INVALID_STATE", "invalid oauth state")
	}
	redirectURI := strings.TrimSpace(input.RedirectURI)
	if redirectURI == "" {
		redirectURI = session.RedirectURI
	}
	token, err := s.oauthClient.ExchangeCode(ctx, input.Code, redirectURI, session.CodeVerifier, proxyURL)
	if err != nil {
		return nil, infraerrors.Newf(http.StatusBadRequest, "CURSOR_OAUTH_EXCHANGE_FAILED", "exchange code failed: %v", err)
	}
	return s.toTokenInfo(token), nil
}

func (s *CursorOAuthService) ImportTokens(ctx context.Context, input *CursorImportTokenInput) (*CursorTokenInfo, error) {
	accessToken := strings.TrimSpace(input.AccessToken)
	refreshToken := strings.TrimSpace(input.RefreshToken)
	if accessToken == "" && refreshToken == "" {
		return nil, infraerrors.New(http.StatusBadRequest, "CURSOR_IMPORT_TOKEN_REQUIRED", "access_token or refresh_token is required")
	}
	proxyURL, err := s.resolveProxyURL(ctx, input.ProxyID)
	if err != nil {
		return nil, err
	}
	if accessToken != "" && refreshToken == "" {
		return s.toTokenInfo(&cursorpkg.TokenInfo{
			AccessToken: accessToken,
			ExpiresAt:   cursorpkg.TokenExpiresAt(accessToken),
			Email:       cursorpkg.TokenEmail(accessToken),
		}), nil
	}
	token, err := s.oauthClient.RefreshToken(ctx, refreshToken, proxyURL)
	if err != nil {
		if accessToken != "" {
			return s.toTokenInfo(&cursorpkg.TokenInfo{
				AccessToken:  accessToken,
				RefreshToken: refreshToken,
				ExpiresAt:    cursorpkg.TokenExpiresAt(accessToken),
				Email:        cursorpkg.TokenEmail(accessToken),
			}), nil
		}
		return nil, infraerrors.Newf(http.StatusBadRequest, "CURSOR_IMPORT_TOKEN_FAILED", "import token failed: %v", err)
	}
	if token.RefreshToken == "" {
		token.RefreshToken = refreshToken
	}
	return s.toTokenInfo(token), nil
}

func (s *CursorOAuthService) RefreshAccountToken(ctx context.Context, account *Account) (*CursorTokenInfo, error) {
	if account == nil || account.Platform != PlatformCursor {
		return nil, fmt.Errorf("not a cursor account")
	}
	refreshToken := strings.TrimSpace(account.GetCredential("refresh_token"))
	if refreshToken == "" {
		return nil, fmt.Errorf("no refresh token available")
	}
	var proxyURL string
	if account.ProxyID != nil && s.proxyRepo != nil {
		if proxy, err := s.proxyRepo.GetByID(ctx, *account.ProxyID); err == nil && proxy != nil {
			proxyURL = proxy.URL()
		}
	}
	token, err := s.oauthClient.RefreshToken(ctx, refreshToken, proxyURL)
	if err != nil {
		return nil, err
	}
	if token.RefreshToken == "" {
		token.RefreshToken = refreshToken
	}
	info := s.toTokenInfo(token)
	if info.PlanType == "" {
		info.PlanType = strings.TrimSpace(account.GetCredential("plan_type"))
	}
	return info, nil
}

func (s *CursorOAuthService) BuildAccountCredentials(info *CursorTokenInfo) map[string]any {
	if info == nil {
		return map[string]any{}
	}
	creds := map[string]any{
		"access_token": info.AccessToken,
	}
	if info.RefreshToken != "" {
		creds["refresh_token"] = info.RefreshToken
	}
	if info.IDToken != "" {
		creds["id_token"] = info.IDToken
	}
	if info.ExpiresAt > 0 {
		creds["expires_at"] = time.Unix(info.ExpiresAt, 0).UTC().Format(time.RFC3339)
	}
	if info.Email != "" {
		creds["email"] = info.Email
	}
	if info.PlanType != "" {
		creds["plan_type"] = info.PlanType
	}
	return creds
}

func (s *CursorOAuthService) GetAccountQuota(ctx context.Context, accessToken string) (*cursorpkg.PlanUsageResponse, *cursorpkg.PlanInfoResponse, error) {
	usage, err := s.dashboard.GetCurrentPeriodUsage(ctx, accessToken)
	if err != nil {
		return nil, nil, err
	}
	plan, err := s.dashboard.GetPlanInfo(ctx, accessToken)
	if err != nil {
		return usage, nil, err
	}
	return usage, plan, nil
}

func (s *CursorOAuthService) toTokenInfo(token *cursorpkg.TokenInfo) *CursorTokenInfo {
	if token == nil {
		return &CursorTokenInfo{}
	}
	info := &CursorTokenInfo{
		AccessToken:  token.AccessToken,
		RefreshToken: token.RefreshToken,
		IDToken:      token.IDToken,
		Email:        token.Email,
	}
	if token.ExpiresAt != nil {
		info.ExpiresAt = token.ExpiresAt.Unix()
	} else if exp := cursorpkg.TokenExpiresAt(token.AccessToken); exp != nil {
		info.ExpiresAt = exp.Unix()
	}
	if info.Email == "" {
		info.Email = cursorpkg.TokenEmail(token.AccessToken)
	}
	info.PlanType = inferCursorPlanType(token.AccessToken, token.IDToken)
	return info
}

func inferCursorPlanType(tokens ...string) string {
	for _, token := range tokens {
		token = strings.TrimSpace(token)
		if token == "" {
			continue
		}
		claims, err := cursorpkg.DecodeJWTClaims(token)
		if err != nil {
			continue
		}
		sub := strings.ToLower(strings.TrimSpace(claims.Sub))
		if strings.Contains(sub, "ultra") {
			return "ultra"
		}
		if strings.Contains(sub, "pro") {
			return "pro"
		}
	}
	return ""
}

func (s *CursorOAuthService) resolveProxyURL(ctx context.Context, proxyID *int64) (string, error) {
	if proxyID == nil || s.proxyRepo == nil {
		return "", nil
	}
	proxy, err := s.proxyRepo.GetByID(ctx, *proxyID)
	if err != nil {
		return "", infraerrors.Newf(http.StatusBadRequest, "CURSOR_OAUTH_PROXY_NOT_FOUND", "proxy not found: %v", err)
	}
	if proxy == nil {
		return "", nil
	}
	return proxy.URL(), nil
}
