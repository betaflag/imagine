// Package gemini generates images through the official Gen AI SDK.
package gemini

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"slices"

	"google.golang.org/genai"
)

// Client calls the Gemini API with an API key.
type Client struct {
	apiKey  string
	baseURL string // overridden in tests
}

// NewClient returns a client authenticated with the given API key.
func NewClient(apiKey string) *Client {
	return &Client{apiKey: apiKey}
}

// Request describes one image generation call.
type Request struct {
	Model       string
	Prompt      string
	AspectRatio string
	Size        string
}

// Result is a generated image plus any text the model returned alongside it.
type Result struct {
	Image    []byte
	MIMEType string
	Text     string
}

// APIError is a non-2xx response from the Gemini API, converted from the
// SDK's error type so its verbose details dump never reaches users.
type APIError struct {
	Code    int
	Status  string
	Message string
	reasons []string
}

func (e *APIError) Error() string {
	if e.Message != "" {
		return fmt.Sprintf("gemini api: %s (HTTP %d)", e.Message, e.Code)
	}
	return fmt.Sprintf("gemini api: HTTP %d %s", e.Code, e.Status)
}

// IsAuth reports whether the error indicates a bad or missing API key. The
// API signals an invalid key as 400 INVALID_ARGUMENT with reason
// API_KEY_INVALID, not as 401/403.
func (e *APIError) IsAuth() bool {
	return e.Code == http.StatusUnauthorized ||
		e.Code == http.StatusForbidden ||
		slices.Contains(e.reasons, "API_KEY_INVALID")
}

// IsAuthError reports whether err is an API rejection of the key.
func IsAuthError(err error) bool {
	var apiErr *APIError
	return errors.As(err, &apiErr) && apiErr.IsAuth()
}

func wrapErr(err error) error {
	var sdkErr genai.APIError
	if !errors.As(err, &sdkErr) {
		return err
	}
	e := &APIError{Code: sdkErr.Code, Status: sdkErr.Status, Message: sdkErr.Message}
	for _, d := range sdkErr.Details {
		if reason, ok := d["reason"].(string); ok {
			e.reasons = append(e.reasons, reason)
		}
	}
	return e
}

func (c *Client) sdk(ctx context.Context) (*genai.Client, error) {
	cfg := &genai.ClientConfig{
		APIKey:  c.apiKey,
		Backend: genai.BackendGeminiAPI,
	}
	if c.baseURL != "" {
		cfg.HTTPOptions = genai.HTTPOptions{BaseURL: c.baseURL}
	}
	client, err := genai.NewClient(ctx, cfg)
	if err != nil {
		return nil, fmt.Errorf("creating gemini client: %w", err)
	}
	return client, nil
}

// Generate produces one image. The caller is expected to have validated
// Model, AspectRatio, and Size against the Models registry.
func (c *Client) Generate(ctx context.Context, req Request) (*Result, error) {
	client, err := c.sdk(ctx)
	if err != nil {
		return nil, err
	}

	cfg := &genai.GenerateContentConfig{
		ResponseModalities: []string{"TEXT", "IMAGE"},
	}
	if req.AspectRatio != "" || req.Size != "" {
		cfg.ImageConfig = &genai.ImageConfig{
			AspectRatio: req.AspectRatio,
			ImageSize:   req.Size,
		}
	}

	resp, err := client.Models.GenerateContent(ctx, req.Model, genai.Text(req.Prompt), cfg)
	if err != nil {
		return nil, wrapErr(err)
	}

	if len(resp.Candidates) == 0 {
		if resp.PromptFeedback != nil && resp.PromptFeedback.BlockReason != "" {
			return nil, fmt.Errorf("prompt blocked by the API: %s", resp.PromptFeedback.BlockReason)
		}
		return nil, errors.New("the API returned no candidates")
	}

	var out Result
	candidate := resp.Candidates[0]
	if candidate.Content != nil {
		for _, p := range candidate.Content.Parts {
			switch {
			case p.Text != "":
				out.Text += p.Text
			case p.InlineData != nil:
				out.Image = p.InlineData.Data
				out.MIMEType = p.InlineData.MIMEType
			}
		}
	}
	if len(out.Image) == 0 {
		if out.Text != "" {
			return nil, fmt.Errorf("the model returned text but no image: %s", out.Text)
		}
		return nil, fmt.Errorf("the model returned no image (finish reason: %s)", candidate.FinishReason)
	}
	return &out, nil
}

// Verify checks that the API key is accepted by listing models.
func (c *Client) Verify(ctx context.Context) error {
	client, err := c.sdk(ctx)
	if err != nil {
		return err
	}
	if _, err := client.Models.List(ctx, &genai.ListModelsConfig{PageSize: 1}); err != nil {
		return wrapErr(err)
	}
	return nil
}
