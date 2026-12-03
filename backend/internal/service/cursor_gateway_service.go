package service

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/config"
	cursorpkg "github.com/Wei-Shaw/sub2api/internal/pkg/cursor"
	"github.com/Wei-Shaw/sub2api/internal/pkg/logger"
	"github.com/gin-gonic/gin"
	"github.com/tidwall/gjson"
)

type CursorForwardResult struct {
	Model            string
	InputTokens      int
	OutputTokens     int
	CacheReadTokens  int
	CacheCreateTokens int
	FirstTokenMs     *int
	Duration         time.Duration
	Stream           bool
}

type CursorGatewayService struct {
	cfg           *config.Config
	tokenProvider *CursorTokenProvider
	httpUpstream  HTTPUpstream
	bridgeBaseURL string
	bridgeAPIKey  string
	bridgeOnce    sync.Once
	bridgeErr     error
}

func NewCursorGatewayService(
	cfg *config.Config,
	tokenProvider *CursorTokenProvider,
	httpUpstream HTTPUpstream,
) *CursorGatewayService {
	return &CursorGatewayService{
		cfg:           cfg,
		tokenProvider: tokenProvider,
		httpUpstream:  httpUpstream,
		bridgeAPIKey:  cursorpkg.DefaultBridgeAPIKey,
	}
}

func (s *CursorGatewayService) ensureBridge() error {
	s.bridgeOnce.Do(func() {
		_, baseURL, err := cursorpkg.StartBridge(s.bridgeAPIKey)
		if err != nil {
			s.bridgeErr = err
			return
		}
		s.bridgeBaseURL = strings.TrimRight(baseURL, "/")
		logger.LegacyPrintf("service.cursor_gateway", "cursor bridge started at %s", s.bridgeBaseURL)
	})
	return s.bridgeErr
}

func (s *CursorGatewayService) ForwardMessages(ctx context.Context, c *gin.Context, account *Account, body []byte) (*CursorForwardResult, error) {
	return s.forward(ctx, c, account, body, "/v1/messages")
}

func (s *CursorGatewayService) ForwardChatCompletions(ctx context.Context, c *gin.Context, account *Account, body []byte) (*CursorForwardResult, error) {
	return s.forward(ctx, c, account, body, "/v1/chat/completions")
}

func (s *CursorGatewayService) ForwardResponses(ctx context.Context, c *gin.Context, account *Account, body []byte) (*CursorForwardResult, error) {
	chatBody, err := responsesBodyToChatCompletions(body)
	if err != nil {
		return nil, err
	}
	return s.forward(ctx, c, account, chatBody, "/v1/chat/completions")
}

func responsesBodyToChatCompletions(body []byte) ([]byte, error) {
	var payload map[string]any
	if err := json.Unmarshal(body, &payload); err != nil {
		return nil, err
	}
	if _, ok := payload["messages"]; ok {
		return body, nil
	}
	input, ok := payload["input"]
	if !ok {
		return body, nil
	}
	messages := make([]map[string]any, 0)
	switch items := input.(type) {
	case []any:
		for _, item := range items {
			m, ok := item.(map[string]any)
			if !ok {
				continue
			}
			role, _ := m["role"].(string)
			if role == "" {
				role = "user"
			}
			content := m["content"]
			if content == nil {
				if text, ok := m["text"].(string); ok {
					content = text
				}
			}
			messages = append(messages, map[string]any{"role": role, "content": content})
		}
	}
	if len(messages) > 0 {
		payload["messages"] = messages
		delete(payload, "input")
	}
	return json.Marshal(payload)
}

func (s *CursorGatewayService) ListModels(ctx context.Context, account *Account) ([]string, error) {
	if err := s.ensureBridge(); err != nil {
		return nil, err
	}
	token, err := s.tokenProvider.GetAccessToken(ctx, account)
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, s.bridgeBaseURL+"/v1/models", nil)
	if err != nil {
		return nil, err
	}
	s.setBridgeHeaders(req, token)
	resp, err := s.doUpstream(req, account)
	if err != nil {
		return nil, err
	}
	defer func() { _ = resp.Body.Close() }()
	respBody, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return nil, err
	}
	if resp.StatusCode >= 400 {
		return nil, fmt.Errorf("list models failed: %s", string(respBody))
	}
	var parsed struct {
		Data []struct {
			ID string `json:"id"`
		} `json:"data"`
	}
	if err := json.Unmarshal(respBody, &parsed); err != nil {
		return nil, err
	}
	models := make([]string, 0, len(parsed.Data))
	for _, item := range parsed.Data {
		if id := strings.TrimSpace(item.ID); id != "" {
			models = append(models, id)
		}
	}
	return models, nil
}

func (s *CursorGatewayService) forward(ctx context.Context, c *gin.Context, account *Account, body []byte, path string) (*CursorForwardResult, error) {
	start := time.Now()
	if err := s.ensureBridge(); err != nil {
		return nil, err
	}
	if account == nil {
		return nil, fmt.Errorf("account is nil")
	}

	rawModel := strings.TrimSpace(gjson.GetBytes(body, "model").String())
	originalModel := cursorpkg.NormalizeModelID(rawModel)
	mappedModel := account.GetMappedModel(originalModel)
	if mappedModel == "" {
		return nil, fmt.Errorf("model %s not in whitelist", originalModel)
	}
	if rawModel != mappedModel {
		var err error
		body, err = sjsonSetModel(body, mappedModel)
		if err != nil {
			return nil, err
		}
	}

	token, err := s.tokenProvider.GetAccessToken(ctx, account)
	if err != nil {
		return nil, err
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, s.bridgeBaseURL+path, bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	s.setBridgeHeaders(req, token)

	isStream := gjson.GetBytes(body, "stream").Bool()
	resp, err := s.doUpstream(req, account)
	if err != nil {
		return nil, err
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode >= 400 {
		respBody, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
		c.Header("Content-Type", resp.Header.Get("Content-Type"))
		c.Status(resp.StatusCode)
		_, _ = c.Writer.Write(respBody)
		return &CursorForwardResult{Model: mappedModel, Stream: isStream, Duration: time.Since(start)}, nil
	}

	result := &CursorForwardResult{
		Model:    mappedModel,
		Stream:   isStream,
		Duration: time.Since(start),
	}
	if isStream {
		c.Header("Content-Type", "text/event-stream")
		c.Header("Cache-Control", "no-cache")
		c.Header("Connection", "keep-alive")
		c.Header("X-Accel-Buffering", "no")
		c.Status(http.StatusOK)
		usage := s.copyStream(resp.Body, c.Writer)
		result.InputTokens = usage.input
		result.OutputTokens = usage.output
	} else {
		respBody, err := io.ReadAll(resp.Body)
		if err != nil {
			return nil, err
		}
		result.InputTokens = int(gjson.GetBytes(respBody, "usage.prompt_tokens").Int())
		if result.InputTokens == 0 {
			result.InputTokens = int(gjson.GetBytes(respBody, "usage.input_tokens").Int())
		}
		result.OutputTokens = int(gjson.GetBytes(respBody, "usage.completion_tokens").Int())
		if result.OutputTokens == 0 {
			result.OutputTokens = int(gjson.GetBytes(respBody, "usage.output_tokens").Int())
		}
		c.Header("Content-Type", resp.Header.Get("Content-Type"))
		c.Status(http.StatusOK)
		_, _ = c.Writer.Write(respBody)
	}
	result.Duration = time.Since(start)
	return result, nil
}

type streamUsage struct {
	input  int
	output int
}

func (s *CursorGatewayService) copyStream(src io.Reader, dst io.Writer) streamUsage {
	var usage streamUsage
	buf := make([]byte, 32*1024)
	for {
		n, err := src.Read(buf)
		if n > 0 {
			chunk := buf[:n]
			if _, werr := dst.Write(chunk); werr != nil {
				break
			}
			if flusher, ok := dst.(http.Flusher); ok {
				flusher.Flush()
			}
			in := gjson.GetBytes(chunk, "usage.prompt_tokens").Int()
			out := gjson.GetBytes(chunk, "usage.completion_tokens").Int()
			if in == 0 {
				in = gjson.GetBytes(chunk, "usage.input_tokens").Int()
			}
			if out == 0 {
				out = gjson.GetBytes(chunk, "usage.output_tokens").Int()
			}
			if in > 0 {
				usage.input = int(in)
			}
			if out > 0 {
				usage.output = int(out)
			}
		}
		if err != nil {
			break
		}
	}
	return usage
}

// ProxyChatCompletions forwards a chat completion request to the local bridge without writing to gin context.
// Caller must close the response body.
func (s *CursorGatewayService) ProxyChatCompletions(ctx context.Context, account *Account, body []byte) (*http.Response, error) {
	if err := s.ensureBridge(); err != nil {
		return nil, err
	}
	if account == nil {
		return nil, fmt.Errorf("account is nil")
	}
	rawModel := strings.TrimSpace(gjson.GetBytes(body, "model").String())
	originalModel := cursorpkg.NormalizeModelID(rawModel)
	mappedModel := account.GetMappedModel(originalModel)
	if mappedModel == "" {
		return nil, fmt.Errorf("model %s not in whitelist", originalModel)
	}
	if rawModel != mappedModel {
		var err error
		body, err = sjsonSetModel(body, mappedModel)
		if err != nil {
			return nil, err
		}
	}
	token, err := s.tokenProvider.GetAccessToken(ctx, account)
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, s.bridgeBaseURL+"/v1/chat/completions", bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	s.setBridgeHeaders(req, token)
	return s.doUpstream(req, account)
}

func (s *CursorGatewayService) setBridgeHeaders(req *http.Request, accessToken string) {
	req.Header.Set(cursorpkg.InternalBridgeAPIKey, s.bridgeAPIKey)
	req.Header.Set("Authorization", "Bearer "+s.bridgeAPIKey)
	req.Header.Set(cursorpkg.InternalTokenHeader, accessToken)
}

func (s *CursorGatewayService) doUpstream(req *http.Request, account *Account) (*http.Response, error) {
	proxyURL := ""
	if account.ProxyID != nil && account.Proxy != nil {
		proxyURL = account.Proxy.URL()
	}
	if s.httpUpstream != nil {
		return s.httpUpstream.Do(req, proxyURL, account.ID, account.Concurrency)
	}
	client := &http.Client{Timeout: cursorpkg.BridgeTimeout() + 30*time.Second}
	return client.Do(req)
}

func sjsonSetModel(body []byte, model string) ([]byte, error) {
	var payload map[string]any
	if err := json.Unmarshal(body, &payload); err != nil {
		return nil, err
	}
	payload["model"] = model
	return json.Marshal(payload)
}

func (s *CursorGatewayService) IsModelSupported(account *Account, requestedModel string) bool {
	if account == nil {
		return false
	}
	normalized := cursorpkg.NormalizeModelID(requestedModel)
	if normalized == "" {
		return false
	}
	mapping := account.GetModelMapping()
	if len(mapping) == 0 {
		return true
	}
	if mapped, matched := resolveRequestedModelInMapping(mapping, normalized); matched {
		return mapped != ""
	}
	return mappingSupportsRequestedModel(mapping, normalized)
}
