package service

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"strings"
)

type OCR interface {
	Ready(context.Context) error
	Recognize(context.Context, []byte) (string, error)
}

type Ollama struct {
	base, model, keepAlive string
	client                 *http.Client
}

func NewOllama(base, model, keepAlive string) (*Ollama, error) {
	u, err := url.Parse(base)
	if err != nil || u.Host == "" || (u.Scheme != "http" && u.Scheme != "https") ||
		u.User != nil || u.RawQuery != "" || u.Fragment != "" {
		return nil, errors.New("OLLAMA_URL must be an HTTP or HTTPS endpoint")
	}
	transport := http.DefaultTransport.(*http.Transport).Clone()
	transport.Proxy = nil
	return &Ollama{
		base: strings.TrimRight(base, "/"), model: model, keepAlive: keepAlive,
		client: &http.Client{Transport: transport, CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		}},
	}, nil
}

func (o *Ollama) Ready(ctx context.Context) error {
	var result struct {
		Models []struct {
			Name string `json:"name"`
		} `json:"models"`
	}
	if err := o.request(ctx, http.MethodGet, "/api/tags", nil, &result); err != nil {
		return err
	}
	want := o.model
	last := want[strings.LastIndex(want, "/")+1:]
	if !strings.Contains(last, ":") {
		want += ":latest"
	}
	for _, model := range result.Models {
		if model.Name == want {
			return nil
		}
	}
	return errors.New("configured model is unavailable")
}

func (o *Ollama) Recognize(ctx context.Context, image []byte) (string, error) {
	prompt := "Text Recognition:"
	tokenLimit := 2048
	if o.model == "qwen3-vl" || strings.HasPrefix(o.model, "qwen3-vl:") {
		prompt = "Transcribe only the visible printed text in this image in reading order. " +
			"Preserve the original language, field labels, complete dates, and leading zeros. " +
			"Write each visible line once. Keep each label and its value on the same line when possible. " +
			"Do not translate, guess unclear text, or add commentary or Markdown."
		// Bound transcription loops on cards when running on CPU.
		tokenLimit = 640
	}
	body := map[string]any{
		"model": o.model, "stream": false, "keep_alive": o.keepAlive,
		"options": map[string]any{"temperature": 0, "num_predict": tokenLimit, "num_ctx": 4096},
		"messages": []map[string]any{{
			"role": "user", "content": prompt,
			"images": []string{base64.StdEncoding.EncodeToString(image)},
		}},
	}
	var result struct {
		Message struct {
			Content string `json:"content"`
		} `json:"message"`
	}
	err := o.request(ctx, http.MethodPost, "/api/chat", body, &result)
	return result.Message.Content, err
}

func (o *Ollama) request(ctx context.Context, method, path string, body any, result any) error {
	var payload io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return err
		}
		payload = bytes.NewReader(b)
	}
	req, err := http.NewRequestWithContext(ctx, method, o.base+path, payload)
	if err != nil {
		return err
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := o.client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return errors.New("Ollama returned a non-success status")
	}
	return json.NewDecoder(io.LimitReader(resp.Body, 2<<20)).Decode(result)
}
