package admin

import (
	"strconv"

	"github.com/Wei-Shaw/sub2api/internal/pkg/response"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
)

type CursorOAuthHandler struct {
	cursorOAuthService *service.CursorOAuthService
	adminService       service.AdminService
}

func NewCursorOAuthHandler(cursorOAuthService *service.CursorOAuthService, adminService service.AdminService) *CursorOAuthHandler {
	return &CursorOAuthHandler{
		cursorOAuthService: cursorOAuthService,
		adminService:       adminService,
	}
}

type CursorGenerateAuthURLRequest struct {
	ProxyID     *int64 `json:"proxy_id"`
	RedirectURI string `json:"redirect_uri"`
}

func (h *CursorOAuthHandler) GenerateAuthURL(c *gin.Context) {
	var req CursorGenerateAuthURLRequest
	_ = c.ShouldBindJSON(&req)
	result, err := h.cursorOAuthService.GenerateAuthURL(c.Request.Context(), req.ProxyID, req.RedirectURI)
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Success(c, result)
}

type CursorExchangeCodeRequest struct {
	SessionID   string  `json:"session_id" binding:"required"`
	Code        string  `json:"code"`
	State       string  `json:"state"`
	RedirectURI string  `json:"redirect_uri"`
	ProxyID     *int64  `json:"proxy_id"`
	Name        string  `json:"name"`
	Concurrency int     `json:"concurrency"`
	Priority    int     `json:"priority"`
	GroupIDs    []int64 `json:"group_ids"`
}

func (h *CursorOAuthHandler) ExchangeCode(c *gin.Context) {
	var req CursorExchangeCodeRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "Invalid request: "+err.Error())
		return
	}
	tokenInfo, err := h.cursorOAuthService.ExchangeCode(c.Request.Context(), &service.CursorExchangeCodeInput{
		SessionID:   req.SessionID,
		Code:        req.Code,
		State:       req.State,
		RedirectURI: req.RedirectURI,
		ProxyID:     req.ProxyID,
	})
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	name := req.Name
	if name == "" && tokenInfo.Email != "" {
		name = tokenInfo.Email
	}
	if name == "" {
		name = "Cursor OAuth Account"
	}
	account, err := h.adminService.CreateAccount(c.Request.Context(), &service.CreateAccountInput{
		Name:        name,
		Platform:    service.PlatformCursor,
		Type:        service.AccountTypeOAuth,
		Credentials: h.cursorOAuthService.BuildAccountCredentials(tokenInfo),
		ProxyID:     req.ProxyID,
		Concurrency: req.Concurrency,
		Priority:    req.Priority,
		GroupIDs:    req.GroupIDs,
	})
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Success(c, account)
}

type CursorExchangeCodeTokensRequest struct {
	SessionID   string `json:"session_id" binding:"required"`
	Code        string `json:"code"`
	State       string `json:"state"`
	RedirectURI string `json:"redirect_uri"`
	ProxyID     *int64 `json:"proxy_id"`
}

func (h *CursorOAuthHandler) ExchangeCodeTokens(c *gin.Context) {
	var req CursorExchangeCodeTokensRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "Invalid request: "+err.Error())
		return
	}
	tokenInfo, err := h.cursorOAuthService.ExchangeCode(c.Request.Context(), &service.CursorExchangeCodeInput{
		SessionID:   req.SessionID,
		Code:        req.Code,
		State:       req.State,
		RedirectURI: req.RedirectURI,
		ProxyID:     req.ProxyID,
	})
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Success(c, tokenInfo)
}

type CursorImportTokenRequest struct {
	AccessToken  string  `json:"access_token"`
	RefreshToken string  `json:"refresh_token"`
	ProxyID      *int64  `json:"proxy_id"`
	Name         string  `json:"name" binding:"required"`
	Concurrency  int     `json:"concurrency"`
	Priority     int     `json:"priority"`
	GroupIDs     []int64 `json:"group_ids"`
}

func (h *CursorOAuthHandler) ImportTokens(c *gin.Context) {
	var req CursorImportTokenRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "Invalid request: "+err.Error())
		return
	}
	tokenInfo, err := h.cursorOAuthService.ImportTokens(c.Request.Context(), &service.CursorImportTokenInput{
		AccessToken:  req.AccessToken,
		RefreshToken: req.RefreshToken,
		ProxyID:      req.ProxyID,
	})
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	account, err := h.adminService.CreateAccount(c.Request.Context(), &service.CreateAccountInput{
		Name:        req.Name,
		Platform:    service.PlatformCursor,
		Type:        service.AccountTypeOAuth,
		Credentials: h.cursorOAuthService.BuildAccountCredentials(tokenInfo),
		ProxyID:     req.ProxyID,
		Concurrency: req.Concurrency,
		Priority:    req.Priority,
		GroupIDs:    req.GroupIDs,
	})
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Success(c, account)
}

func (h *CursorOAuthHandler) RefreshAccountToken(c *gin.Context) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil {
		response.BadRequest(c, "Invalid account id")
		return
	}
	account, err := h.adminService.GetAccount(c.Request.Context(), id)
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	tokenInfo, err := h.cursorOAuthService.RefreshAccountToken(c.Request.Context(), account)
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	creds := h.cursorOAuthService.BuildAccountCredentials(tokenInfo)
	updated, err := h.adminService.UpdateAccount(c.Request.Context(), id, &service.UpdateAccountInput{
		Credentials: creds,
	})
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Success(c, updated)
}

func (h *CursorOAuthHandler) GetAccountQuota(c *gin.Context) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil {
		response.BadRequest(c, "Invalid account id")
		return
	}
	account, err := h.adminService.GetAccount(c.Request.Context(), id)
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	usage, plan, err := h.cursorOAuthService.GetAccountQuota(c.Request.Context(), account.GetCredential("access_token"))
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Success(c, gin.H{"usage": usage, "plan": plan})
}
