package cursor

import (
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"time"
)

// StartBridge starts the internal HTTP bridge on an ephemeral port.
func StartBridge(apiKey string) (*http.Server, string, error) {
	if strings.TrimSpace(apiKey) == "" {
		apiKey = DefaultBridgeAPIKey
	}
	runner := NewAgentRunner()
	mux := http.NewServeMux()
	srv := &http.Server{
		Handler:      mux,
		ReadTimeout:  30 * time.Second,
		WriteTimeout: BridgeTimeout() + 30*time.Second,
	}

	auth := func(next http.HandlerFunc) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			if r.Header.Get(InternalBridgeAPIKey) != apiKey && r.Header.Get("Authorization") != "Bearer "+apiKey {
				http.Error(w, "unauthorized", http.StatusUnauthorized)
				return
			}
			next(w, r)
		}
	}

	mux.HandleFunc("/health", auth(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"status":"ok"}`))
	}))

	mux.HandleFunc("/v1/models", auth(func(w http.ResponseWriter, r *http.Request) {
		token := strings.TrimSpace(r.Header.Get(InternalTokenHeader))
		if token == "" {
			http.Error(w, "missing access token", http.StatusBadRequest)
			return
		}
		models, err := runner.ListModels(r.Context(), token)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadGateway)
			return
		}
		data := make([]map[string]any, 0, len(models))
		for _, m := range models {
			data = append(data, map[string]any{"id": m, "object": "model", "owned_by": "cursor"})
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{"object": "list", "data": data})
	}))

	mux.HandleFunc("/v1/chat/completions", auth(func(w http.ResponseWriter, r *http.Request) {
		handleChatCompletions(w, r, runner)
	}))

	mux.HandleFunc("/v1/messages", auth(func(w http.ResponseWriter, r *http.Request) {
		handleAnthropicMessages(w, r, runner)
	}))

	ln, err := listenTCP("tcp", DefaultBridgeHost+":0")
	if err != nil {
		return nil, "", err
	}
	go func() { _ = srv.Serve(ln) }()
	baseURL := "http://" + ln.Addr().String()
	return srv, baseURL, nil
}

func handleChatCompletions(w http.ResponseWriter, r *http.Request, runner *AgentRunner) {
	token := strings.TrimSpace(r.Header.Get(InternalTokenHeader))
	if token == "" {
		http.Error(w, "missing access token", http.StatusBadRequest)
		return
	}
	body, err := io.ReadAll(io.LimitReader(r.Body, 8<<20))
	if err != nil {
		http.Error(w, "read body failed", http.StatusBadRequest)
		return
	}
	var req struct {
		Model    string        `json:"model"`
		Messages []ChatMessage `json:"messages"`
		Stream   bool          `json:"stream"`
	}
	if err := json.Unmarshal(body, &req); err != nil {
		http.Error(w, "invalid json", http.StatusBadRequest)
		return
	}
	chatReq := ChatRequest{Model: req.Model, Messages: req.Messages, Stream: req.Stream}
	if req.Stream {
		w.Header().Set("Content-Type", "text/event-stream")
		w.Header().Set("Cache-Control", "no-cache")
		flusher, _ := w.(http.Flusher)
		_, err := runner.StreamChatCompletion(r.Context(), token, chatReq, w, flusher, req.Model)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadGateway)
		}
		return
	}
	result, err := runner.ChatCompletion(r.Context(), token, chatReq)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadGateway)
		return
	}
	resp := map[string]any{
		"id":      "cursor-completion",
		"object":  "chat.completion",
		"created": time.Now().Unix(),
		"model":   req.Model,
		"choices": []map[string]any{{
			"index": 0,
			"message": map[string]string{
				"role":    "assistant",
				"content": result.Content,
			},
			"finish_reason": "stop",
		}},
		"usage": map[string]int{
			"prompt_tokens":     result.PromptTokens,
			"completion_tokens": result.OutputTokens,
			"total_tokens":      result.PromptTokens + result.OutputTokens,
		},
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(resp)
}

func handleAnthropicMessages(w http.ResponseWriter, r *http.Request, runner *AgentRunner) {
	token := strings.TrimSpace(r.Header.Get(InternalTokenHeader))
	if token == "" {
		http.Error(w, "missing access token", http.StatusBadRequest)
		return
	}
	body, err := io.ReadAll(io.LimitReader(r.Body, 8<<20))
	if err != nil {
		http.Error(w, "read body failed", http.StatusBadRequest)
		return
	}
	var req struct {
		Model    string `json:"model"`
		Messages []struct {
			Role    string `json:"role"`
			Content any    `json:"content"`
		} `json:"messages"`
		System any  `json:"system"`
		Stream bool `json:"stream"`
	}
	if err := json.Unmarshal(body, &req); err != nil {
		http.Error(w, "invalid json", http.StatusBadRequest)
		return
	}
	var messages []ChatMessage
	if sys := extractAnthropicText(req.System); sys != "" {
		messages = append(messages, ChatMessage{Role: "system", Content: sys})
	}
	for _, m := range req.Messages {
		messages = append(messages, ChatMessage{Role: m.Role, Content: extractAnthropicText(m.Content)})
	}
	chatReq := ChatRequest{Model: req.Model, Messages: messages, Stream: req.Stream}
	if req.Stream {
		w.Header().Set("Content-Type", "text/event-stream")
		w.Header().Set("Cache-Control", "no-cache")
		flusher, _ := w.(http.Flusher)
		_, err := runner.StreamChatCompletion(r.Context(), token, chatReq, w, flusher, req.Model)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadGateway)
		}
		return
	}
	result, err := runner.ChatCompletion(r.Context(), token, chatReq)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadGateway)
		return
	}
	resp := map[string]any{
		"id":   "msg_cursor",
		"type": "message",
		"role": "assistant",
		"content": []map[string]string{{
			"type": "text",
			"text": result.Content,
		}},
		"model": req.Model,
		"usage": map[string]int{
			"input_tokens":  result.PromptTokens,
			"output_tokens": result.OutputTokens,
		},
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(resp)
}

func extractAnthropicText(v any) string {
	switch t := v.(type) {
	case string:
		return strings.TrimSpace(t)
	case []any:
		var parts []string
		for _, item := range t {
			if m, ok := item.(map[string]any); ok {
				if text, ok := m["text"].(string); ok {
					parts = append(parts, text)
				}
			}
		}
		return strings.TrimSpace(strings.Join(parts, "\n"))
	case map[string]any:
		if text, ok := t["text"].(string); ok {
			return strings.TrimSpace(text)
		}
	}
	return ""
}
