package cursor

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"strings"
	"time"
)

// AgentRunner executes Cursor agent CLI for chat completions.
type AgentRunner struct {
	agentBin string
	timeout  time.Duration
}

func NewAgentRunner() *AgentRunner {
	return &AgentRunner{
		agentBin: AgentBin(),
		timeout:  BridgeTimeout(),
	}
}

type ChatRequest struct {
	Model    string
	Messages []ChatMessage
	Stream   bool
}

type ChatMessage struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

type ChatCompletionResult struct {
	Content      string
	PromptTokens int
	OutputTokens int
}

func (r *AgentRunner) agentArgs(extra ...string) []string {
	args := []string{"--trust"}
	return append(args, extra...)
}

// ListModels returns model IDs from agent --list-models.
func (r *AgentRunner) ListModels(ctx context.Context, accessToken string) ([]string, error) {
	cmd := exec.CommandContext(ctx, r.agentBin, r.agentArgs("--list-models")...)
	cmd.Env = r.envWithToken(accessToken)
	out, err := cmd.CombinedOutput()
	if err != nil {
		return nil, fmt.Errorf("agent --list-models failed: %w: %s", err, strings.TrimSpace(string(out)))
	}
	var models []string
	seen := make(map[string]struct{})
	for _, line := range strings.Split(string(out), "\n") {
		line = NormalizeModelID(line)
		if line == "" {
			continue
		}
		if _, ok := seen[line]; ok {
			continue
		}
		seen[line] = struct{}{}
		models = append(models, line)
	}
	if len(models) == 0 {
		models = []string{"auto", "gpt-5.4", "claude-sonnet-4-6"}
	}
	return models, nil
}

// ChatCompletion runs a non-streaming ask-mode completion via agent CLI.
func (r *AgentRunner) ChatCompletion(ctx context.Context, accessToken string, req ChatRequest) (*ChatCompletionResult, error) {
	prompt := buildPrompt(req.Messages)
	if strings.TrimSpace(prompt) == "" {
		return nil, fmt.Errorf("empty prompt")
	}
	model := strings.TrimSpace(req.Model)
	if model == "" {
		model = "auto"
	}

	ctx, cancel := context.WithTimeout(ctx, r.timeout)
	defer cancel()

	args := r.agentArgs("--mode", "ask", "--model", model, "--print", prompt)
	cmd := exec.CommandContext(ctx, r.agentBin, args...)
	cmd.Env = r.envWithToken(accessToken)
	out, err := cmd.CombinedOutput()
	if err != nil {
		return nil, fmt.Errorf("agent chat failed: %w: %s", err, strings.TrimSpace(string(out)))
	}
	content := strings.TrimSpace(string(out))
	promptTokens := estimateTokens(prompt)
	outputTokens := estimateTokens(content)
	return &ChatCompletionResult{
		Content:      content,
		PromptTokens: promptTokens,
		OutputTokens: outputTokens,
	}, nil
}

// StreamChatCompletion streams agent output as OpenAI-style SSE chunks.
func (r *AgentRunner) StreamChatCompletion(ctx context.Context, accessToken string, req ChatRequest, w io.Writer, flusher http.Flusher, modelID string) (*ChatCompletionResult, error) {
	prompt := buildPrompt(req.Messages)
	if strings.TrimSpace(prompt) == "" {
		return nil, fmt.Errorf("empty prompt")
	}
	model := strings.TrimSpace(req.Model)
	if model == "" {
		model = "auto"
	}
	if modelID == "" {
		modelID = model
	}

	ctx, cancel := context.WithTimeout(ctx, r.timeout)
	defer cancel()

	args := r.agentArgs("--mode", "ask", "--model", model, "--print", prompt)
	cmd := exec.CommandContext(ctx, r.agentBin, args...)
	cmd.Env = r.envWithToken(accessToken)
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return nil, err
	}
	stderr, err := cmd.StderrPipe()
	if err != nil {
		return nil, err
	}
	if err := cmd.Start(); err != nil {
		return nil, fmt.Errorf("agent start failed: %w", err)
	}

	var contentBuilder strings.Builder
	scanner := bufio.NewScanner(stdout)
	scanner.Buffer(make([]byte, 0, 64*1024), 1024*1024)
	for scanner.Scan() {
		line := scanner.Text()
		contentBuilder.WriteString(line)
		contentBuilder.WriteByte('\n')
		chunk := openAIStreamChunk(modelID, line+"\n")
		if _, err := w.Write([]byte(chunk)); err != nil {
			_ = cmd.Process.Kill()
			return nil, err
		}
		if flusher != nil {
			flusher.Flush()
		}
	}
	if err := scanner.Err(); err != nil {
		_ = cmd.Process.Kill()
		return nil, err
	}
	errOut, _ := io.ReadAll(stderr)
	if err := cmd.Wait(); err != nil {
		msg := strings.TrimSpace(string(errOut))
		if msg == "" {
			msg = err.Error()
		}
		return nil, fmt.Errorf("agent stream failed: %s", msg)
	}

	content := strings.TrimSpace(contentBuilder.String())
	done := openAIStreamDone(modelID, content, estimateTokens(prompt), estimateTokens(content))
	if _, err := w.Write([]byte(done)); err != nil {
		return nil, err
	}
	if flusher != nil {
		flusher.Flush()
	}
	return &ChatCompletionResult{
		Content:      content,
		PromptTokens: estimateTokens(prompt),
		OutputTokens: estimateTokens(content),
	}, nil
}

func (r *AgentRunner) envWithToken(accessToken string) []string {
	env := os.Environ()
	env = append(env, "CURSOR_API_KEY="+accessToken, "CURSOR_AUTH_TOKEN="+accessToken)
	if v := os.Getenv("CURSOR_BRIDGE_CHAT_ONLY_WORKSPACE"); v != "" {
		env = append(env, "CURSOR_BRIDGE_CHAT_ONLY_WORKSPACE="+v)
	} else {
		env = append(env, "CURSOR_BRIDGE_CHAT_ONLY_WORKSPACE=true")
	}
	return env
}

func buildPrompt(messages []ChatMessage) string {
	var b strings.Builder
	for _, m := range messages {
		role := strings.TrimSpace(m.Role)
		content := strings.TrimSpace(m.Content)
		if content == "" {
			continue
		}
		switch role {
		case "system":
			fmt.Fprintf(&b, "System: %s\n\n", content)
		case "assistant":
			fmt.Fprintf(&b, "Assistant: %s\n\n", content)
		default:
			fmt.Fprintf(&b, "User: %s\n\n", content)
		}
	}
	return strings.TrimSpace(b.String())
}

func estimateTokens(s string) int {
	if s == "" {
		return 0
	}
	return (len([]rune(s)) + 3) / 4
}

func openAIStreamChunk(model, delta string) string {
	payload := map[string]any{
		"id":      "cursor-chunk",
		"object":  "chat.completion.chunk",
		"created": time.Now().Unix(),
		"model":   model,
		"choices": []map[string]any{{
			"index": 0,
			"delta": map[string]string{"content": delta},
		}},
	}
	b, _ := json.Marshal(payload)
	return "data: " + string(b) + "\n\n"
}

func openAIStreamDone(model, content string, promptTokens, outputTokens int) string {
	payload := map[string]any{
		"id":      "cursor-chunk-final",
		"object":  "chat.completion.chunk",
		"created": time.Now().Unix(),
		"model":   model,
		"choices": []map[string]any{{
			"index":         0,
			"delta":         map[string]any{},
			"finish_reason": "stop",
		}},
		"usage": map[string]int{
			"prompt_tokens":     promptTokens,
			"completion_tokens": outputTokens,
			"total_tokens":      promptTokens + outputTokens,
		},
	}
	b, _ := json.Marshal(payload)
	_ = content
	return "data: " + string(b) + "\n\n" + "data: [DONE]\n\n"
}
