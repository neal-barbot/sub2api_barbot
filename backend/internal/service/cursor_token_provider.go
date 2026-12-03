package service

import (
	"context"
	"errors"
	"log/slog"
	"strings"
	"time"
)

const cursorTokenRefreshSkew = 3 * time.Minute

type CursorTokenProvider struct {
	accountRepo        AccountRepository
	tokenCache         GeminiTokenCache
	cursorOAuthService *CursorOAuthService
	refreshAPI         *OAuthRefreshAPI
	executor           OAuthRefreshExecutor
	refreshPolicy      ProviderRefreshPolicy
}

func NewCursorTokenProvider(
	accountRepo AccountRepository,
	tokenCache GeminiTokenCache,
	cursorOAuthService *CursorOAuthService,
) *CursorTokenProvider {
	return &CursorTokenProvider{
		accountRepo:        accountRepo,
		tokenCache:         tokenCache,
		cursorOAuthService: cursorOAuthService,
		refreshPolicy:      CursorProviderRefreshPolicy(),
	}
}

func (p *CursorTokenProvider) SetRefreshAPI(api *OAuthRefreshAPI, executor OAuthRefreshExecutor) {
	p.refreshAPI = api
	p.executor = executor
}

func (p *CursorTokenProvider) SetRefreshPolicy(policy ProviderRefreshPolicy) {
	p.refreshPolicy = policy
}

func (p *CursorTokenProvider) GetAccessToken(ctx context.Context, account *Account) (string, error) {
	if account == nil {
		return "", errors.New("account is nil")
	}
	if account.Platform != PlatformCursor {
		return "", errors.New("not a cursor account")
	}
	switch account.Type {
	case AccountTypeOAuth:
		return p.getOAuthToken(ctx, account)
	case AccountTypeAPIKey:
		apiKey := strings.TrimSpace(account.GetCredential("api_key"))
		if apiKey == "" {
			return "", errors.New("api_key not found in credentials")
		}
		return apiKey, nil
	default:
		return "", errors.New("unsupported cursor account type")
	}
}

func (p *CursorTokenProvider) getOAuthToken(ctx context.Context, account *Account) (string, error) {
	cacheKey := CursorTokenCacheKey(account)
	if p.tokenCache != nil {
		if token, err := p.tokenCache.GetAccessToken(ctx, cacheKey); err == nil && strings.TrimSpace(token) != "" {
			return token, nil
		}
	}
	expiresAt := account.GetCredentialAsTime("expires_at")
	needsRefresh := expiresAt == nil || time.Until(*expiresAt) <= cursorTokenRefreshSkew
	if needsRefresh && p.refreshAPI != nil && p.executor != nil {
		result, err := p.refreshAPI.RefreshIfNeeded(ctx, account, p.executor, cursorTokenRefreshSkew)
		if err != nil {
			if p.refreshPolicy.OnRefreshError == ProviderRefreshErrorReturn {
				return "", err
			}
			slog.Warn("cursor_token_refresh_failed", "account_id", account.ID, "error", err)
		} else if result.LockHeld {
			if p.refreshPolicy.OnLockHeld == ProviderLockHeldWaitForCache && p.tokenCache != nil {
				if token, cacheErr := p.tokenCache.GetAccessToken(ctx, cacheKey); cacheErr == nil && strings.TrimSpace(token) != "" {
					return token, nil
				}
			}
		} else {
			account = result.Account
			expiresAt = account.GetCredentialAsTime("expires_at")
		}
	}
	accessToken := strings.TrimSpace(account.GetCredential("access_token"))
	if accessToken == "" {
		return "", errors.New("access_token not found in credentials")
	}
	if p.tokenCache != nil {
		ttl := 30 * time.Minute
		if expiresAt != nil {
			if until := time.Until(*expiresAt) - cursorTokenRefreshSkew; until > 0 {
				ttl = until
			}
		}
		if err := p.tokenCache.SetAccessToken(ctx, cacheKey, accessToken, ttl); err != nil {
			slog.Warn("cursor_token_cache_set_failed", "account_id", account.ID, "error", err)
		}
	}
	return accessToken, nil
}
