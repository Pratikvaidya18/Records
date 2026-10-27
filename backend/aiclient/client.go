// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

// Package aiclient is Records' only client for language, embedding and
// vision models. It speaks the OpenAI-compatible HTTP API that llama.cpp
// server and vLLM expose, so the same code serves a CPU deployment (GGUF
// models under llama.cpp) and a GPU one (vLLM).
//
// The endpoints must belong to the deployment itself: CheckEndpoint refuses
// public AI APIs and plain http to anything but an internal host, because
// employee and client data may not leave the owner's infrastructure (D-026).
// Errors never contain prompt or response text, so a logged error cannot
// carry payroll or identity data.
package aiclient

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// Config is one resolved model deployment. Empty URLs switch the matching
// capability off.
type Config struct {
	ChatURL     string // OpenAI-compatible base, e.g. http://ai-chat:8080/v1
	ChatModel   string
	EmbedURL    string
	EmbedModel  string
	VisionURL   string
	VisionModel string
	APIKey      string // bearer token of the chat and embedding servers ("" = none)
	VisionKey   string
	Timeout     time.Duration
}

// Client calls the configured endpoints. It is safe for concurrent use.
type Client struct {
	cfg Config
	hc  *http.Client
}

// Error kinds callers branch on; the message never includes model input.
var (
	ErrNotConfigured = errors.New("ai: capability not configured")
	ErrUnavailable   = errors.New("ai: model server unavailable")
	ErrBadResponse   = errors.New("ai: unusable model response")
)

const (
	clientMaxResponse = 4 << 20 // bytes read from a model server
	clientMaxImage    = 8 << 20 // bytes of one image sent for reading
	clientMaxBatch    = 64      // texts per embedding request
)

// New returns a client for cfg. hc may be nil; it never follows redirects,
// so a misconfigured server cannot bounce a request to another host.
func New(cfg Config, hc *http.Client) *Client {
	if cfg.Timeout <= 0 {
		cfg.Timeout = 60 * time.Second
	}
	if hc == nil {
		hc = &http.Client{
			Transport: &http.Transport{Proxy: nil, DialContext: (&net.Dialer{Timeout: 5 * time.Second}).DialContext,
				MaxIdleConnsPerHost: 4, IdleConnTimeout: 90 * time.Second, ResponseHeaderTimeout: cfg.Timeout},
			CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
		}
	}
	return &Client{cfg: cfg, hc: hc}
}

// Config returns the configuration (without keys) for status screens.
func (c *Client) Config() Config {
	out := c.cfg
	out.APIKey, out.VisionKey = "", ""
	return out
}

// HasChat, HasEmbed and HasVision report which capabilities are configured.
func (c *Client) HasChat() bool  { return c != nil && c.cfg.ChatURL != "" && c.cfg.ChatModel != "" }
func (c *Client) HasEmbed() bool { return c != nil && c.cfg.EmbedURL != "" && c.cfg.EmbedModel != "" }
func (c *Client) HasVision() bool {
	return c != nil && c.cfg.VisionURL != "" && c.cfg.VisionModel != ""
}

// ---------- endpoint policy ----------

// publicAIHosts are hosted AI APIs. Records never sends data to them, even
// over TLS: the models run on the owner's infrastructure.
var publicAIHosts = []string{
	"openai.com", "openai.azure.com", "anthropic.com", "googleapis.com", "mistral.ai", "cohere.ai", "cohere.com",
	"groq.com", "together.xyz", "together.ai", "openrouter.ai", "deepseek.com", "aliyuncs.com", "huggingface.co",
	"hf.space", "replicate.com", "fireworks.ai", "perplexity.ai", "x.ai", "deepinfra.com", "anyscale.com",
	"cerebras.ai", "sambanova.ai", "inference.ai.azure.com",
}

// CheckEndpoint returns "" when raw is an acceptable model endpoint, else
// the reason. https may name any host of the owner's; plain http only an
// internal one (a single-label service name, localhost, a private address
// or an .internal/.local/.svc name), as inside a compose or cluster network.
func CheckEndpoint(raw string) string {
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" {
		return "must be an http(s) address without credentials, query or fragment"
	}
	host := strings.ToLower(u.Hostname())
	for _, h := range publicAIHosts {
		if host == h || strings.HasSuffix(host, "."+h) || strings.HasPrefix(host, "bedrock-runtime.") {
			return "public AI services are not allowed: the model must run on your own infrastructure"
		}
	}
	switch u.Scheme {
	case "https":
		return ""
	case "http":
		if internalHost(host) {
			return ""
		}
		return "plain http is allowed only inside the deployment (a service name, localhost or a private address); use https"
	}
	return "must start with http:// or https://"
}

func internalHost(host string) bool {
	if host == "localhost" || !strings.Contains(host, ".") {
		return host != ""
	}
	for _, suf := range []string{".internal", ".local", ".svc", ".cluster.local", ".lan"} {
		if strings.HasSuffix(host, suf) {
			return true
		}
	}
	ip := net.ParseIP(host)
	return ip != nil && (ip.IsLoopback() || ip.IsPrivate())
}

// ---------- chat ----------

// Part is one item of a multimodal message (text or an image).
type Part struct {
	Type     string    `json:"type"`
	Text     string    `json:"text,omitempty"`
	ImageURL *imageRef `json:"image_url,omitempty"`
}

type imageRef struct {
	URL string `json:"url"`
}

// Message is one chat turn. Content is a string or []Part.
type Message struct {
	Role    string `json:"role"`
	Content any    `json:"content"`
}

// ChatRequest is a completion request. Schema, when set, constrains the
// output to that JSON schema (grammar-constrained decoding on llama.cpp,
// guided decoding on vLLM).
type ChatRequest struct {
	Messages    []Message
	MaxTokens   int
	Temperature float64
	Schema      json.RawMessage
	SchemaName  string
}

// ChatResult is the model's answer with usage and timing.
type ChatResult struct {
	Text             string
	Model            string
	PromptTokens     int
	CompletionTokens int
	Latency          time.Duration
	Truncated        bool
}

// Chat runs a completion on the chat model.
func (c *Client) Chat(ctx context.Context, req ChatRequest) (ChatResult, error) {
	if !c.HasChat() {
		return ChatResult{}, ErrNotConfigured
	}
	return c.complete(ctx, c.cfg.ChatURL, c.cfg.APIKey, c.cfg.ChatModel, req)
}

// Vision asks the vision model about one image (PNG or JPEG); schema, when
// given, constrains the answer to that JSON schema.
func (c *Client) Vision(ctx context.Context, prompt string, image []byte, mime string, maxTokens int, schema json.RawMessage) (ChatResult, error) {
	if !c.HasVision() {
		return ChatResult{}, ErrNotConfigured
	}
	if len(image) == 0 || len(image) > clientMaxImage || (mime != "image/png" && mime != "image/jpeg") {
		return ChatResult{}, fmt.Errorf("%w: image must be PNG or JPEG up to %d bytes", ErrBadResponse, clientMaxImage)
	}
	data := "data:" + mime + ";base64," + base64.StdEncoding.EncodeToString(image)
	msg := Message{Role: "user", Content: []Part{{Type: "image_url", ImageURL: &imageRef{URL: data}}, {Type: "text", Text: prompt}}}
	return c.complete(ctx, c.cfg.VisionURL, c.cfg.VisionKey, c.cfg.VisionModel, ChatRequest{Messages: []Message{msg}, MaxTokens: maxTokens, Schema: schema, SchemaName: "page"})
}

type chatBody struct {
	Model          string          `json:"model"`
	Messages       []Message       `json:"messages"`
	MaxTokens      int             `json:"max_tokens,omitempty"`
	Temperature    float64         `json:"temperature"`
	Stream         bool            `json:"stream"`
	ResponseFormat *responseFormat `json:"response_format,omitempty"`
}

type responseFormat struct {
	Type       string          `json:"type"`
	JSONSchema *namedSchema    `json:"json_schema,omitempty"`
	Schema     json.RawMessage `json:"schema,omitempty"` // llama.cpp's json_object form
}

type namedSchema struct {
	Name   string          `json:"name"`
	Strict bool            `json:"strict"`
	Schema json.RawMessage `json:"schema"`
}

func (c *Client) complete(ctx context.Context, base, key, model string, req ChatRequest) (ChatResult, error) {
	if msg := CheckEndpoint(base); msg != "" {
		return ChatResult{}, fmt.Errorf("%w: endpoint refused: %s", ErrNotConfigured, msg)
	}
	if req.MaxTokens <= 0 {
		req.MaxTokens = 512
	}
	body := chatBody{Model: model, Messages: req.Messages, MaxTokens: req.MaxTokens, Temperature: req.Temperature}
	if len(req.Schema) > 0 {
		name := req.SchemaName
		if name == "" {
			name = "answer"
		}
		body.ResponseFormat = &responseFormat{Type: "json_schema", JSONSchema: &namedSchema{Name: name, Strict: true, Schema: req.Schema}}
	}
	var out struct {
		Model   string `json:"model"`
		Choices []struct {
			FinishReason string `json:"finish_reason"`
			Message      struct {
				Content string `json:"content"`
			} `json:"message"`
		} `json:"choices"`
		Usage struct {
			PromptTokens     int `json:"prompt_tokens"`
			CompletionTokens int `json:"completion_tokens"`
		} `json:"usage"`
	}
	start := time.Now()
	if err := c.post(ctx, base, "/chat/completions", key, body, &out); err != nil {
		return ChatResult{}, err
	}
	if len(out.Choices) == 0 {
		return ChatResult{}, fmt.Errorf("%w: no choices", ErrBadResponse)
	}
	ch := out.Choices[0]
	if out.Model == "" {
		out.Model = model
	}
	return ChatResult{Text: strings.TrimSpace(ch.Message.Content), Model: out.Model, PromptTokens: out.Usage.PromptTokens,
		CompletionTokens: out.Usage.CompletionTokens, Latency: time.Since(start), Truncated: ch.FinishReason == "length"}, nil
}

// ---------- embeddings ----------

// Embed returns one L2-normalised vector per text, in order.
func (c *Client) Embed(ctx context.Context, texts []string) ([][]float32, error) {
	if !c.HasEmbed() {
		return nil, ErrNotConfigured
	}
	if msg := CheckEndpoint(c.cfg.EmbedURL); msg != "" {
		return nil, fmt.Errorf("%w: endpoint refused: %s", ErrNotConfigured, msg)
	}
	out := make([][]float32, 0, len(texts))
	for i := 0; i < len(texts); i += clientMaxBatch {
		j := min(i+clientMaxBatch, len(texts))
		var res struct {
			Data []struct {
				Index     int       `json:"index"`
				Embedding []float32 `json:"embedding"`
			} `json:"data"`
		}
		if err := c.post(ctx, c.cfg.EmbedURL, "/embeddings", c.cfg.APIKey, map[string]any{"model": c.cfg.EmbedModel, "input": texts[i:j]}, &res); err != nil {
			return nil, err
		}
		if len(res.Data) != j-i {
			return nil, fmt.Errorf("%w: %d embeddings for %d texts", ErrBadResponse, len(res.Data), j-i)
		}
		batch := make([][]float32, j-i)
		for _, d := range res.Data {
			if d.Index < 0 || d.Index >= len(batch) || len(d.Embedding) == 0 {
				return nil, fmt.Errorf("%w: bad embedding index", ErrBadResponse)
			}
			batch[d.Index] = Normalise(d.Embedding)
		}
		for _, v := range batch {
			if v == nil {
				return nil, fmt.Errorf("%w: missing embedding", ErrBadResponse)
			}
		}
		out = append(out, batch...)
	}
	return out, nil
}

// Normalise scales v to unit length (a zero vector stays zero).
func Normalise(v []float32) []float32 {
	var s float64
	for _, x := range v {
		s += float64(x) * float64(x)
	}
	if s == 0 {
		return v
	}
	n := float32(1 / math.Sqrt(s))
	out := make([]float32, len(v))
	for i, x := range v {
		out[i] = x * n
	}
	return out
}

// Cosine is the dot product of two normalised vectors.
func Cosine(a, b []float32) float64 {
	if len(a) != len(b) {
		return 0
	}
	var s float64
	for i := range a {
		s += float64(a[i]) * float64(b[i])
	}
	return s
}

// ---------- models ----------

// Models lists the model ids a server reports (GET /models).
func (c *Client) Models(ctx context.Context, base, key string) ([]string, error) {
	if msg := CheckEndpoint(base); msg != "" {
		return nil, fmt.Errorf("%w: endpoint refused: %s", ErrNotConfigured, msg)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, strings.TrimRight(base, "/")+"/models", nil)
	if err != nil {
		return nil, fmt.Errorf("%w: bad endpoint", ErrNotConfigured)
	}
	if key != "" {
		req.Header.Set("Authorization", "Bearer "+key)
	}
	var out struct {
		Data []struct {
			ID string `json:"id"`
		} `json:"data"`
	}
	if err := c.do(req, &out); err != nil {
		return nil, err
	}
	ids := make([]string, 0, len(out.Data))
	for _, d := range out.Data {
		ids = append(ids, d.ID)
	}
	return ids, nil
}

// ---------- transport ----------

func (c *Client) post(ctx context.Context, base, path, key string, body any, out any) error {
	b, err := json.Marshal(body)
	if err != nil {
		return fmt.Errorf("%w: cannot encode request", ErrBadResponse)
	}
	ctx, cancel := context.WithTimeout(ctx, c.cfg.Timeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, strings.TrimRight(base, "/")+path, bytes.NewReader(b))
	if err != nil {
		return fmt.Errorf("%w: bad endpoint", ErrNotConfigured)
	}
	req.Header.Set("Content-Type", "application/json")
	if key != "" {
		req.Header.Set("Authorization", "Bearer "+key)
	}
	return c.do(req, out)
}

func (c *Client) do(req *http.Request, out any) error {
	res, err := c.hc.Do(req)
	if err != nil {
		if errors.Is(err, context.DeadlineExceeded) || errors.Is(req.Context().Err(), context.DeadlineExceeded) {
			return fmt.Errorf("%w: timed out", ErrUnavailable)
		}
		return fmt.Errorf("%w: cannot reach %s", ErrUnavailable, req.URL.Host)
	}
	defer func() { _ = res.Body.Close() }()
	data, err := io.ReadAll(io.LimitReader(res.Body, clientMaxResponse+1))
	if err != nil {
		return fmt.Errorf("%w: reading the response", ErrUnavailable)
	}
	if len(data) > clientMaxResponse {
		return fmt.Errorf("%w: response too large", ErrBadResponse)
	}
	if res.StatusCode == http.StatusServiceUnavailable || res.StatusCode == http.StatusTooManyRequests || res.StatusCode >= 500 {
		return fmt.Errorf("%w: status %d", ErrUnavailable, res.StatusCode)
	}
	if res.StatusCode != http.StatusOK {
		return fmt.Errorf("%w: status %d", ErrBadResponse, res.StatusCode)
	}
	if err := json.Unmarshal(data, out); err != nil {
		return fmt.Errorf("%w: not JSON", ErrBadResponse)
	}
	return nil
}
