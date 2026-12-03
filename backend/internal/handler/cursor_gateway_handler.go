package handler

import (
	"context"
	"net/http"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/config"
	cursorpkg "github.com/Wei-Shaw/sub2api/internal/pkg/cursor"
	pkghttputil "github.com/Wei-Shaw/sub2api/internal/pkg/httputil"
	"github.com/Wei-Shaw/sub2api/internal/pkg/ip"
	"github.com/Wei-Shaw/sub2api/internal/pkg/logger"
	middleware2 "github.com/Wei-Shaw/sub2api/internal/server/middleware"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
	"github.com/tidwall/gjson"
	"go.uber.org/zap"
)

type CursorGatewayHandler struct {
	gatewayService       *service.GatewayService
	cursorGatewayService *service.CursorGatewayService
	billingCacheService  *service.BillingCacheService
	apiKeyService        service.APIKeyQuotaUpdater
	concurrencyHelper    *ConcurrencyHelper
	usageRecordWorkerPool *service.UsageRecordWorkerPool
	maxAccountSwitches   int
}

func NewCursorGatewayHandler(
	gatewayService *service.GatewayService,
	cursorGatewayService *service.CursorGatewayService,
	concurrencyService *service.ConcurrencyService,
	billingCacheService *service.BillingCacheService,
	apiKeyService service.APIKeyQuotaUpdater,
	usageRecordWorkerPool *service.UsageRecordWorkerPool,
	cfg *config.Config,
) *CursorGatewayHandler {
	pingInterval := time.Duration(0)
	maxAccountSwitches := 3
	if cfg != nil {
		pingInterval = time.Duration(cfg.Concurrency.PingInterval) * time.Second
		if cfg.Gateway.MaxAccountSwitches > 0 {
			maxAccountSwitches = cfg.Gateway.MaxAccountSwitches
		}
	}
	return &CursorGatewayHandler{
		gatewayService:        gatewayService,
		cursorGatewayService:  cursorGatewayService,
		billingCacheService:   billingCacheService,
		apiKeyService:         apiKeyService,
		concurrencyHelper:     NewConcurrencyHelper(concurrencyService, SSEPingFormatComment, pingInterval),
		usageRecordWorkerPool: usageRecordWorkerPool,
		maxAccountSwitches:    maxAccountSwitches,
	}
}

func (h *CursorGatewayHandler) Messages(c *gin.Context) {
	h.handle(c, func(ctx context.Context, ginCtx *gin.Context, account *service.Account, body []byte) (*service.CursorForwardResult, error) {
		return h.cursorGatewayService.ForwardMessages(ctx, ginCtx, account, body)
	})
}

func (h *CursorGatewayHandler) ChatCompletions(c *gin.Context) {
	h.handle(c, func(ctx context.Context, ginCtx *gin.Context, account *service.Account, body []byte) (*service.CursorForwardResult, error) {
		return h.cursorGatewayService.ForwardChatCompletions(ctx, ginCtx, account, body)
	})
}

func (h *CursorGatewayHandler) Responses(c *gin.Context) {
	h.handle(c, func(ctx context.Context, ginCtx *gin.Context, account *service.Account, body []byte) (*service.CursorForwardResult, error) {
		return h.cursorGatewayService.ForwardResponses(ctx, ginCtx, account, body)
	})
}

func (h *CursorGatewayHandler) Models(c *gin.Context) {
	apiKey, ok := middleware2.GetAPIKeyFromContext(c)
	if !ok {
		c.JSON(http.StatusUnauthorized, gin.H{"error": gin.H{"message": "Invalid API key", "type": "authentication_error"}})
		return
	}
	selection, err := h.gatewayService.SelectAccountWithLoadAwareness(c.Request.Context(), apiKey.GroupID, "", "", nil, "", 0)
	if err != nil || selection == nil || selection.Account == nil {
		c.JSON(http.StatusServiceUnavailable, gin.H{"error": gin.H{"message": "No available account", "type": "api_error"}})
		return
	}
	models, err := h.cursorGatewayService.ListModels(c.Request.Context(), selection.Account)
	if err != nil {
		c.JSON(http.StatusBadGateway, gin.H{"error": gin.H{"message": err.Error(), "type": "api_error"}})
		return
	}
	data := make([]gin.H, 0, len(models))
	for _, model := range models {
		data = append(data, gin.H{"id": model, "object": "model", "owned_by": "cursor"})
	}
	c.JSON(http.StatusOK, gin.H{"object": "list", "data": data})
}

type cursorForwardFunc func(ctx context.Context, c *gin.Context, account *service.Account, body []byte) (*service.CursorForwardResult, error)

func (h *CursorGatewayHandler) handle(c *gin.Context, forward cursorForwardFunc) {
	streamStarted := false
	apiKey, ok := middleware2.GetAPIKeyFromContext(c)
	if !ok {
		h.writeError(c, http.StatusUnauthorized, "authentication_error", "Invalid API key", false)
		return
	}
	subject, ok := middleware2.GetAuthSubjectFromContext(c)
	if !ok {
		h.writeError(c, http.StatusInternalServerError, "api_error", "User context not found", false)
		return
	}
	body, err := pkghttputil.ReadRequestBodyWithPrealloc(c.Request)
	if err != nil {
		h.writeError(c, http.StatusBadRequest, "invalid_request_error", "Failed to read request body", false)
		return
	}
	reqModel := cursorpkg.NormalizeModelID(gjson.GetBytes(body, "model").String())
	if reqModel == "" {
		h.writeError(c, http.StatusBadRequest, "invalid_request_error", "model is required", false)
		return
	}
	reqStream := gjson.GetBytes(body, "stream").Bool()
	setOpsRequestContext(c, reqModel, reqStream)

	subscription, _ := middleware2.GetSubscriptionFromContext(c)
	if err := h.billingCacheService.CheckBillingEligibility(c.Request.Context(), apiKey.User, apiKey, apiKey.Group, subscription, service.QuotaPlatform(c.Request.Context(), apiKey)); err != nil {
		status, code, message, _ := billingErrorDetails(err)
		h.writeError(c, status, code, message, streamStarted)
		return
	}

	userRelease, acquired, err := h.concurrencyHelper.TryAcquireUserSlot(c.Request.Context(), subject.UserID, subject.Concurrency)
	if err != nil {
		h.writeError(c, http.StatusTooManyRequests, "rate_limit_error", err.Error(), streamStarted)
		return
	}
	if !acquired {
		userRelease, err = h.concurrencyHelper.AcquireUserSlotWithWait(c, subject.UserID, subject.Concurrency, reqStream, &streamStarted)
		if err != nil {
			h.writeError(c, http.StatusTooManyRequests, "rate_limit_error", err.Error(), streamStarted)
			return
		}
	}
	if userRelease != nil {
		defer userRelease()
	}

	sessionHash := ""
	if userID := gjson.GetBytes(body, "metadata.user_id").String(); userID != "" {
		sessionHash = service.DeriveSessionHashFromSeed(reqModel + "-" + userID)
	}
	failed := make(map[int64]struct{})
	for switchCount := 0; switchCount <= h.maxAccountSwitches; switchCount++ {
		selection, err := h.gatewayService.SelectAccountWithLoadAwareness(
			c.Request.Context(), apiKey.GroupID, sessionHash, reqModel, failed, "", subject.UserID,
		)
		if err != nil || selection == nil || selection.Account == nil {
			h.writeError(c, http.StatusServiceUnavailable, "api_error", "No available account", streamStarted)
			return
		}
		account := selection.Account
		if !h.cursorGatewayService.IsModelSupported(account, reqModel) {
			failed[account.ID] = struct{}{}
			continue
		}
		accountRelease, acquired, err := h.concurrencyHelper.TryAcquireAccountSlot(c.Request.Context(), account.ID, account.Concurrency)
		if err != nil {
			failed[account.ID] = struct{}{}
			continue
		}
		if !acquired {
			accountRelease, err = h.concurrencyHelper.AcquireAccountSlotWithWait(c, account.ID, account.Concurrency, reqStream, &streamStarted)
			if err != nil {
				failed[account.ID] = struct{}{}
				continue
			}
		}
		result, fwdErr := forward(c.Request.Context(), c, account, body)
		if accountRelease != nil {
			accountRelease()
		}
		if fwdErr != nil {
			if _, ok := fwdErr.(*service.UpstreamFailoverError); ok {
				failed[account.ID] = struct{}{}
				continue
			}
			h.writeError(c, http.StatusBadGateway, "api_error", fwdErr.Error(), streamStarted)
			return
		}

		userAgent := c.GetHeader("User-Agent")
		clientIP := ip.GetClientIP(c)
		requestPayloadHash := service.HashUsageRequestPayload(body)
		inboundEndpoint := GetInboundEndpoint(c)
		upstreamEndpoint := GetUpstreamEndpoint(c, account.Platform)
		forwardResult := cursorForwardResultToRecord(result, reqModel)

		h.submitUsageRecordTask(func(ctx context.Context) {
			if err := h.gatewayService.RecordUsage(ctx, &service.RecordUsageInput{
				Result:             forwardResult,
				APIKey:             apiKey,
				User:               apiKey.User,
				Account:            account,
				Subscription:       subscription,
				InboundEndpoint:    inboundEndpoint,
				UpstreamEndpoint:   upstreamEndpoint,
				UserAgent:          userAgent,
				IPAddress:          clientIP,
				RequestPayloadHash: requestPayloadHash,
				APIKeyService:      h.apiKeyService,
			}); err != nil {
				logger.L().With(
					zap.String("component", "handler.cursor_gateway"),
					zap.Int64("user_id", subject.UserID),
					zap.Int64("api_key_id", apiKey.ID),
					zap.Any("group_id", apiKey.GroupID),
					zap.String("model", reqModel),
					zap.Int64("account_id", account.ID),
				).Error("cursor.record_usage_failed", zap.Error(err))
			}
		})
		return
	}
	h.writeError(c, http.StatusServiceUnavailable, "api_error", "All accounts failed", streamStarted)
}

func cursorForwardResultToRecord(result *service.CursorForwardResult, reqModel string) *service.ForwardResult {
	if result == nil {
		return &service.ForwardResult{Model: reqModel}
	}
	return &service.ForwardResult{
		Model: reqModel,
		Usage: service.ClaudeUsage{
			InputTokens:              result.InputTokens,
			OutputTokens:             result.OutputTokens,
			CacheReadInputTokens:     result.CacheReadTokens,
			CacheCreationInputTokens: result.CacheCreateTokens,
		},
		Stream:       result.Stream,
		Duration:     result.Duration,
		FirstTokenMs: result.FirstTokenMs,
	}
}

func (h *CursorGatewayHandler) submitUsageRecordTask(task service.UsageRecordTask) {
	if task == nil {
		return
	}
	if h.usageRecordWorkerPool != nil {
		h.usageRecordWorkerPool.Submit(task)
		return
	}
	go task(context.Background())
}

func (h *CursorGatewayHandler) writeError(c *gin.Context, status int, errType, message string, streamStarted bool) {
	if streamStarted {
		c.Header("Content-Type", "text/event-stream")
	}
	if c.FullPath() == "/v1/messages" || c.Request.URL.Path == "/v1/messages" {
		c.JSON(status, gin.H{
			"type": "error",
			"error": gin.H{
				"type":    errType,
				"message": message,
			},
		})
		return
	}
	c.JSON(status, gin.H{"error": gin.H{"type": errType, "message": message}})
}
