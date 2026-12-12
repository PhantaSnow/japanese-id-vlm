package service

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

type testOCR struct {
	text []string
	err  error
	wait bool
}

func (s *testOCR) Ready(context.Context) error { return s.err }

func (s *testOCR) Recognize(ctx context.Context, _ []byte) (string, error) {
	if s.wait {
		<-ctx.Done()
		return "", ctx.Err()
	}
	if len(s.text) == 0 {
		return "", errors.New("unexpected OCR call")
	}
	result := s.text[0]
	s.text = s.text[1:]
	return result, nil
}

const myFrontOCR = "個人番号カード\n氏名 番号 花子\n平成元年3月31日生\n2025年3月31日まで有効"
const myBackOCR = "個人番号\n%s\n氏名 番号 花子\n平成元年3月31日生"
const legacyOCR = "在留カード\n番号 AB12345678CD\n氏名 TURNER ELIZABETH\n生年月日 1985年12月31日\n在留期間(満了日)\nPERIOD OF STAY\n(DATE OF EXPIRATION) 4年3月 (2027年02月22日)\n許可の種類 在留期間更新許可\n許可年月日 2022年10月12日 交付年月日 2022年10月12日\n2027年02月22日まで有効"
const newOCR = "在留カード\n番号 AB12345678CD\n氏名 TURNER ELIZABETH\n生年月日 1985年12月31日\n在留期間満了日 2023年07月01日\n2030年07月01日まで有効"
const residenceBackOCR = "住居地記載欄\n届出年月日 2026年6月14日\n資格外活動許可欄"

func makeUpload(t *testing.T, images [][]byte, sides []string, hint ...string) *http.Request {
	t.Helper()
	var body bytes.Buffer
	w := multipart.NewWriter(&body)
	for _, image := range images {
		p, err := w.CreateFormFile("images", "fixture.jpg")
		if err != nil {
			t.Fatal(err)
		}
		if _, err := p.Write(image); err != nil {
			t.Fatal(err)
		}
	}
	if sides != nil {
		s, err := json.Marshal(sides)
		if err != nil {
			t.Fatal(err)
		}
		if err := w.WriteField("sides", string(s)); err != nil {
			t.Fatal(err)
		}
	}
	if len(hint) > 0 {
		if err := w.WriteField("document_type", hint[0]); err != nil {
			t.Fatal(err)
		}
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest(http.MethodPost, "/v1/extract", &body)
	req.Header.Set("Content-Type", w.FormDataContentType())
	return req
}

const fixtureDirectory = "../../testdata/generated"

func fixture(t *testing.T, name string) []byte {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(fixtureDirectory, name))
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func lookup(result any, path string) (any, bool) {
	current := result
	for _, key := range strings.Split(path, ".") {
		object, ok := current.(map[string]any)
		if !ok {
			return nil, false
		}
		if key == "persons[0]" {
			people, ok := object["persons"].([]any)
			if !ok || len(people) == 0 {
				return nil, false
			}
			current = people[0]
			continue
		}
		current, ok = object[key]
		if !ok {
			return nil, false
		}
	}
	return current, true
}

func TestMilestoneFixtures(t *testing.T) {
	var manifest struct {
		Cases []struct {
			ID       string
			Images   []string
			Sides    []string
			Enabled  bool `json:"my_number_extraction"`
			Expected map[string]any
		}
	}
	if err := json.Unmarshal(fixture(t, "first-milestone.json"), &manifest); err != nil {
		t.Fatal(err)
	}
	if len(manifest.Cases) != 9 {
		t.Fatalf("expected nine milestone cases, got %d", len(manifest.Cases))
	}
	for _, c := range manifest.Cases {
		t.Run(c.ID, func(t *testing.T) {
			var text []string
			switch c.ID {
			case "residence-card-legacy":
				text = []string{legacyOCR, residenceBackOCR}
			case "residence-card-new":
				text = []string{newOCR, residenceBackOCR}
			case "my-number-front-only":
				text = []string{myFrontOCR}
			default:
				printed := "0000 0000 0000"
				switch c.ID {
				case "my-number-dim-match", "my-number-qr-and-print-conflict":
					printed = "0000 0000 0019"
				case "my-number-unsupported-qr-invalid-print":
					printed = "1234 5678 9012"
				}
				backText := fmt.Sprintf(myBackOCR, printed)
				if c.ID == "my-number-dim-match" {
					backText = strings.Replace(backText, "番号 花子", "畨号 花子", 1)
				}
				text = []string{myFrontOCR, backText}
			}
			var images [][]byte
			for _, name := range c.Images {
				images = append(images, fixture(t, name))
			}
			api := NewAPI(&testOCR{text: text}, "test", 10*time.Second, c.Enabled)
			w := httptest.NewRecorder()
			api.ServeHTTP(w, makeUpload(t, images, c.Sides))
			if w.Code != http.StatusOK || w.Header().Get("Cache-Control") != "no-store" {
				t.Fatalf("unexpected response %d: %s", w.Code, w.Body)
			}
			var result any
			if err := json.Unmarshal(w.Body.Bytes(), &result); err != nil {
				t.Fatal(err)
			}
			for path, want := range c.Expected {
				if got, ok := lookup(result, path); !ok || got != want {
					t.Errorf("%s = %v (present %v), want %v", path, got, ok, want)
				}
			}
		})
	}
}

func TestAPIErrorStatuses(t *testing.T) {
	image := fixture(t, "my-number/front-warm-desk.jpg")
	for _, c := range []struct {
		name   string
		ocr    *testOCR
		path   string
		images [][]byte
		sides  []string
		status int
		code   string
	}{
		{name: "readiness", ocr: &testOCR{err: errors.New("offline")}, path: "/readyz", status: 503, code: "inference_unavailable"},
		{name: "side count", ocr: &testOCR{}, images: [][]byte{image}, sides: []string{"front", "back"}, status: 400, code: "invalid_request"},
		{name: "image count", ocr: &testOCR{}, images: [][]byte{image, image, image}, status: 413, code: "payload_too_large"},
		{name: "format", ocr: &testOCR{}, images: [][]byte{[]byte("plain text")}, status: 415, code: "unsupported_media_type"},
		{name: "deadline", ocr: &testOCR{wait: true}, images: [][]byte{image}, status: 504, code: "inference_timeout"},
	} {
		t.Run(c.name, func(t *testing.T) {
			api := NewAPI(c.ocr, "test", 100*time.Millisecond, false)
			w := httptest.NewRecorder()
			var r *http.Request
			if c.path != "" {
				r = httptest.NewRequest(http.MethodGet, c.path, nil)
			} else {
				r = makeUpload(t, c.images, c.sides)
			}
			api.ServeHTTP(w, r)
			if w.Code != c.status || !strings.Contains(w.Body.String(), c.code) {
				t.Fatalf("unexpected response %d: %s", w.Code, w.Body)
			}
		})
	}
}

func TestMyNumberHolderRecheck(t *testing.T) {
	images := [][]byte{
		fixture(t, "my-number/front-warm-desk.jpg"),
		fixture(t, "my-number/back-warm-desk-matching-test-number.jpg"),
	}
	const differentHolder = "氏名 別人 花子\n平成元年3月31日生"
	const matchingHolder = "氏名 番号 花子\n平成元年3月31日生"
	for _, c := range []struct {
		name, back, recheck string
		sides               []string
		status, warning     string
		remaining           int
	}{
		{"detected sides take priority over conflicting hints", "個人番号 0000 0000 0000\n" + differentHolder, matchingHolder,
			[]string{"back", "front"}, "extracted", "side_hint_conflict", 0},
		{"a side hint alone does not enable recheck", differentHolder, matchingHolder,
			[]string{"front", "back"}, "uncertain", "holder_mismatch", 1},
		{"recheck requires the same name", "個人番号 0000 0000 0000\n" + differentHolder, differentHolder,
			[]string{"front", "back"}, "uncertain", "holder_mismatch", 0},
		{"recheck requires the same birth date", "個人番号 0000 0000 0000\n" + differentHolder, "氏名 番号 花子\n平成元年3月30日生",
			[]string{"front", "back"}, "uncertain", "holder_mismatch", 0},
	} {
		t.Run(c.name, func(t *testing.T) {
			ocr := &testOCR{text: []string{myFrontOCR, c.back, c.recheck}}
			api := NewAPI(ocr, "test", 10*time.Second, true)
			w := httptest.NewRecorder()
			api.ServeHTTP(w, makeUpload(t, images, c.sides))
			if w.Code != http.StatusOK {
				t.Fatalf("response status = %d, want 200", w.Code)
			}
			var result extraction
			if err := json.Unmarshal(w.Body.Bytes(), &result); err != nil {
				t.Fatal(err)
			}
			if len(ocr.text) != c.remaining || result.Document.Number.Status != c.status {
				t.Fatalf("remaining OCR responses = %d, number status = %s", len(ocr.text), result.Document.Number.Status)
			}
			if len(result.Persons) != 1 || result.Persons[0].MyNumber.Status != c.status {
				t.Fatal("holder number status differs from document number status")
			}
			if c.status == "extracted" && (result.Document.Number.Source != "back_qr" ||
				result.Document.Number.Page != 2 || result.Document.Number.Side != "back" ||
				result.Document.Number.Value == nil || result.Persons[0].MyNumber.Value == nil ||
				*result.Document.Number.Value != *result.Persons[0].MyNumber.Value) {
				t.Fatal("expected the same number from the detected back page")
			}
			if !strings.Contains(strings.Join(result.Metadata.Warnings, ","), c.warning) {
				t.Fatalf("warnings = %v, missing %q", result.Metadata.Warnings, c.warning)
			}
		})
	}
}

type blockingOCR struct {
	entered chan struct{}
	closed  chan struct{}
}

func (o *blockingOCR) Ready(context.Context) error { return nil }
func (o *blockingOCR) Recognize(ctx context.Context, _ []byte) (string, error) {
	close(o.entered)
	<-ctx.Done()
	close(o.closed)
	return "", ctx.Err()
}

func TestAPIQueueAndCancellation(t *testing.T) {
	image := fixture(t, "my-number/front-warm-desk.jpg")
	ocr := &blockingOCR{make(chan struct{}), make(chan struct{})}
	api := NewAPI(ocr, "test", 5*time.Second, false)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	finished := make(chan struct{})
	first := makeUpload(t, [][]byte{image}, nil).WithContext(ctx)
	go func() {
		defer close(finished)
		api.ServeHTTP(httptest.NewRecorder(), first)
	}()
	select {
	case <-ocr.entered:
	case <-time.After(time.Second):
		t.Fatal("OCR never started")
	}
	// Reserve both waiting slots while the first request is active.
	api.admitted <- struct{}{}
	api.admitted <- struct{}{}
	full := httptest.NewRecorder()
	api.ServeHTTP(full, makeUpload(t, [][]byte{image}, nil))
	if full.Code != 503 || !strings.Contains(full.Body.String(), "queue_full") {
		t.Fatalf("unexpected queue result: %d %s", full.Code, full.Body)
	}
	cancel()
	select {
	case <-ocr.closed:
	case <-time.After(time.Second):
		t.Fatal("client cancellation did not reach OCR")
	}
	<-finished
	<-api.admitted
	<-api.admitted
	api.Stop()
	stopped := httptest.NewRecorder()
	api.ServeHTTP(stopped, makeUpload(t, [][]byte{image}, nil))
	if stopped.Code != 503 || !strings.Contains(stopped.Body.String(), "inference_unavailable") {
		t.Fatalf("unexpected stopping result: %d %s", stopped.Code, stopped.Body)
	}
}
