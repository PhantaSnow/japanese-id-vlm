package service

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"
)

func TestOllamaReadinessAndChat(t *testing.T) {
	var installed atomic.Bool
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.Method + " " + r.URL.Path {
		case "GET /api/tags":
			if installed.Load() {
				_, _ = w.Write([]byte(`{"models":[{"name":"glm-ocr:q8_0"}]}`))
			} else {
				_, _ = w.Write([]byte(`{"models":[]}`))
			}
		case "POST /api/chat":
			var req struct {
				Model     string `json:"model"`
				KeepAlive string `json:"keep_alive"`
				Stream    *bool  `json:"stream"`
				Messages  []struct {
					Content string   `json:"content"`
					Images  []string `json:"images"`
				}
			}
			if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
				t.Error(err)
				w.WriteHeader(400)
				return
			}
			if req.Model != "glm-ocr:q8_0" || req.KeepAlive != "5m" || req.Stream == nil || *req.Stream ||
				len(req.Messages) != 1 || req.Messages[0].Content != "Text Recognition:" ||
				len(req.Messages[0].Images) != 1 || req.Messages[0].Images[0] != "AQID" {
				t.Error("unexpected Ollama request")
			}
			_, _ = w.Write([]byte(`{"message":{"content":"在留カード"}}`))
		default:
			w.WriteHeader(404)
		}
	}))
	defer server.Close()
	ocr, err := NewOllama(server.URL, "glm-ocr:q8_0", "5m")
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	if ocr.Ready(ctx) == nil {
		t.Fatal("missing model marked ready")
	}
	installed.Store(true)
	if err := ocr.Ready(ctx); err != nil {
		t.Fatal(err)
	}
	if got, err := ocr.Recognize(ctx, []byte{1, 2, 3}); got != "在留カード" || err != nil {
		t.Fatalf("unexpected OCR result: %q, %v", got, err)
	}
}
