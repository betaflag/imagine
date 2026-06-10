package gemini

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func testClient(t *testing.T, handler http.HandlerFunc) *Client {
	t.Helper()
	srv := httptest.NewServer(handler)
	t.Cleanup(srv.Close)
	c := NewClient("test-key")
	c.baseURL = srv.URL
	return c
}

func imageResponse(text string, img []byte) string {
	resp := map[string]any{
		"candidates": []map[string]any{{
			"content": map[string]any{
				"parts": []map[string]any{
					{"text": text},
					{"inlineData": map[string]string{
						"mimeType": "image/png",
						"data":     base64.StdEncoding.EncodeToString(img),
					}},
				},
			},
			"finishReason": "STOP",
		}},
	}
	data, _ := json.Marshal(resp)
	return string(data)
}

func TestGenerate(t *testing.T) {
	wantImage := []byte("fake-png-bytes")
	var gotPath, gotKey string
	var gotBody map[string]any

	c := testClient(t, func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		gotKey = r.Header.Get("x-goog-api-key")
		if err := json.NewDecoder(r.Body).Decode(&gotBody); err != nil {
			t.Errorf("decoding request body: %v", err)
		}
		fmt.Fprint(w, imageResponse("a note from the model", wantImage))
	})

	res, err := c.Generate(context.Background(), Request{
		Model:       "gemini-3-pro-image",
		Prompt:      "a cat",
		AspectRatio: "16:9",
		Size:        "2K",
	})
	if err != nil {
		t.Fatal(err)
	}

	if !strings.HasSuffix(gotPath, "/models/gemini-3-pro-image:generateContent") {
		t.Errorf("request path = %q", gotPath)
	}
	if gotKey != "test-key" {
		t.Errorf("api key header = %q", gotKey)
	}
	body, _ := json.Marshal(gotBody)
	for _, want := range []string{`"aspectRatio":"16:9"`, `"imageSize":"2K"`, `"a cat"`} {
		if !strings.Contains(string(body), want) {
			t.Errorf("request body missing %s: %s", want, body)
		}
	}
	if string(res.Image) != string(wantImage) {
		t.Errorf("image = %q, want %q", res.Image, wantImage)
	}
	if res.MIMEType != "image/png" || res.Text != "a note from the model" {
		t.Errorf("result = %+v", res)
	}
}

func TestGenerateOmitsImageOptionsWhenUnset(t *testing.T) {
	var rawBody map[string]any
	c := testClient(t, func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewDecoder(r.Body).Decode(&rawBody)
		fmt.Fprint(w, imageResponse("", []byte("x")))
	})
	if _, err := c.Generate(context.Background(), Request{Model: "m", Prompt: "p"}); err != nil {
		t.Fatal(err)
	}
	genCfg := rawBody["generationConfig"].(map[string]any)
	if _, present := genCfg["imageConfig"]; present {
		t.Error("imageConfig sent even though aspect and size were unset")
	}
}

func TestGenerateAPIError(t *testing.T) {
	c := testClient(t, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusBadRequest)
		fmt.Fprint(w, `{"error": {"code": 400, "message": "bad ratio", "status": "INVALID_ARGUMENT"}}`)
	})
	_, err := c.Generate(context.Background(), Request{Model: "m", Prompt: "p"})
	if err == nil || !strings.Contains(err.Error(), "bad ratio") {
		t.Fatalf("error = %v, want API message surfaced", err)
	}
	if IsAuthError(err) {
		t.Error("IsAuthError() = true for a 400")
	}
}

func TestGenerateAuthError(t *testing.T) {
	c := testClient(t, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusForbidden)
		fmt.Fprint(w, `{"error": {"code": 403, "message": "API key not valid", "status": "PERMISSION_DENIED"}}`)
	})
	_, err := c.Generate(context.Background(), Request{Model: "m", Prompt: "p"})
	if err == nil {
		t.Fatal("Generate() succeeded against a 403 response")
	}
	if !IsAuthError(err) {
		t.Errorf("IsAuthError() = false for 403: %v", err)
	}
}

func TestInvalidKeyAs400IsAuthError(t *testing.T) {
	// The live API rejects a bad key with 400 INVALID_ARGUMENT and reason
	// API_KEY_INVALID in details, not with 401/403.
	c := testClient(t, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusBadRequest)
		fmt.Fprint(w, `{"error": {"code": 400, "message": "API key not valid. Please pass a valid API key.",
			"status": "INVALID_ARGUMENT",
			"details": [{"@type": "type.googleapis.com/google.rpc.ErrorInfo", "reason": "API_KEY_INVALID"}]}}`)
	})
	_, err := c.Generate(context.Background(), Request{Model: "m", Prompt: "p"})
	if err == nil || !IsAuthError(err) {
		t.Errorf("IsAuthError() = false for 400 API_KEY_INVALID: %v", err)
	}
	if strings.Contains(err.Error(), "@type") {
		t.Errorf("error message leaks the raw details dump: %v", err)
	}
}

func TestGenerateTextOnlyResponseFails(t *testing.T) {
	c := testClient(t, func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, `{"candidates": [{"content": {"parts": [{"text": "I cannot draw that"}]}, "finishReason": "STOP"}]}`)
	})
	_, err := c.Generate(context.Background(), Request{Model: "m", Prompt: "p"})
	if err == nil || !strings.Contains(err.Error(), "I cannot draw that") {
		t.Errorf("error = %v, want text-only failure including model text", err)
	}
}

func TestGenerateBlockedPromptFails(t *testing.T) {
	c := testClient(t, func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, `{"candidates": [], "promptFeedback": {"blockReason": "SAFETY"}}`)
	})
	_, err := c.Generate(context.Background(), Request{Model: "m", Prompt: "p"})
	if err == nil || !strings.Contains(err.Error(), "SAFETY") {
		t.Errorf("error = %v, want blocked-prompt failure mentioning SAFETY", err)
	}
}

func TestVerify(t *testing.T) {
	c := testClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || !strings.HasSuffix(r.URL.Path, "/models") {
			t.Errorf("unexpected request: %s %s", r.Method, r.URL.Path)
		}
		fmt.Fprint(w, `{"models": []}`)
	})
	if err := c.Verify(context.Background()); err != nil {
		t.Errorf("Verify() = %v", err)
	}
}

func TestVerifyBadKey(t *testing.T) {
	c := testClient(t, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
		fmt.Fprint(w, `{"error": {"code": 401, "message": "invalid key", "status": "UNAUTHENTICATED"}}`)
	})
	err := c.Verify(context.Background())
	if err == nil || !IsAuthError(err) {
		t.Errorf("Verify() = %v, want auth error", err)
	}
}
