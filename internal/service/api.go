package service

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"log"
	"mime"
	"net/http"
	"sync/atomic"
	"time"
)

const maxUpload = 16 << 20

type API struct {
	ocr            OCR
	model          string
	timeout        time.Duration
	personalNumber bool
	stopping       atomic.Bool
	admitted       chan struct{}
	active         chan struct{}
	router         *http.ServeMux
}

func NewAPI(ocr OCR, model string, timeout time.Duration, personalNumber bool) *API {
	a := &API{ocr: ocr, model: model, timeout: timeout, personalNumber: personalNumber,
		admitted: make(chan struct{}, 3), active: make(chan struct{}, 1), router: http.NewServeMux()}
	a.router.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, 200, map[string]string{"status": "ok"})
	})
	a.router.HandleFunc("GET /readyz", a.readiness)
	a.router.HandleFunc("POST /v1/extract", a.extract)
	return a
}

func (a *API) Stop()                                            { a.stopping.Store(true) }
func (a *API) ServeHTTP(w http.ResponseWriter, r *http.Request) { a.router.ServeHTTP(w, r) }

func requestID() string {
	var b [12]byte
	rand.Read(b[:])
	return hex.EncodeToString(b[:])
}

func (a *API) readiness(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
	defer cancel()
	if a.stopping.Load() || a.ocr.Ready(ctx) != nil {
		writeError(w, requestID(), 503, "inference_unavailable", "OCR is not ready")
		return
	}
	writeJSON(w, 200, map[string]string{"status": "ok"})
}

type upload struct {
	images [][]byte
	sides  []string
	hint   string
}

type requestError struct {
	status        int
	code, message string
}

func (e *requestError) Error() string { return e.message }

func badRequest(message string) *requestError {
	return &requestError{400, "invalid_request", message}
}

func sizeError(message string) *requestError {
	return &requestError{413, "payload_too_large", message}
}

func readUpload(w http.ResponseWriter, r *http.Request) (upload, *requestError) {
	var result upload
	if r.ContentLength > maxUpload {
		return result, sizeError("Upload exceeds the total size limit")
	}
	r.Body = http.MaxBytesReader(w, r.Body, maxUpload)
	contentType, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil || contentType != "multipart/form-data" {
		return result, &requestError{415, "unsupported_media_type", "Expected multipart/form-data"}
	}
	reader, err := r.MultipartReader()
	if err != nil {
		if errors.Is(err, http.ErrNotMultipart) {
			return result, &requestError{415, "unsupported_media_type", "Expected multipart/form-data"}
		}
		return result, badRequest("Malformed multipart request")
	}
	seenSides, seenHint := false, false
	for {
		part, err := reader.NextPart()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return result, multipartError(err)
		}
		switch part.FormName() {
		case "images":
			if len(result.images) == 2 {
				return result, sizeError("At most two images can be uploaded")
			}
			data, err := io.ReadAll(part)
			if err != nil {
				return result, multipartError(err)
			}
			result.images = append(result.images, data)
		case "sides", "document_type":
			b, err := io.ReadAll(io.LimitReader(part, 257))
			if err != nil {
				return result, multipartError(err)
			}
			if len(b) > 256 {
				return result, badRequest("A hint exceeds its size limit")
			}
			if part.FormName() == "sides" {
				if seenSides || json.Unmarshal(b, &result.sides) != nil || len(result.sides) == 0 {
					return result, badRequest("Expected a single JSON sides array")
				}
				seenSides = true
			} else {
				if seenHint || (string(b) != myNumberCard && string(b) != residenceCard) {
					return result, badRequest("Invalid document type hint")
				}
				seenHint, result.hint = true, string(b)
			}
		default:
			return result, badRequest("Unknown multipart field")
		}
	}
	if len(result.images) == 0 || (seenSides && len(result.sides) != len(result.images)) {
		return result, badRequest("Provide one side hint for each uploaded image")
	}
	for _, side := range result.sides {
		if side != "front" && side != "back" && side != "unknown" {
			return result, badRequest("Invalid side hint")
		}
	}
	return result, nil
}

func multipartError(err error) *requestError {
	var size *http.MaxBytesError
	if errors.As(err, &size) {
		return sizeError("Upload exceeds the total size limit")
	}
	return badRequest("Malformed multipart request")
}

func (a *API) extract(w http.ResponseWriter, r *http.Request) {
	id := requestID()
	start := time.Now()
	status := 200
	defer func() {
		log.Printf("request_id=%s status=%d duration_ms=%d", id, status, time.Since(start).Milliseconds())
	}()
	w.Header().Set("Cache-Control", "no-store")
	fail := func(code int, name, message string) {
		status = code
		writeError(w, id, code, name, message)
	}
	if a.stopping.Load() {
		fail(503, "inference_unavailable", "OCR is shutting down")
		return
	}
	select {
	case a.admitted <- struct{}{}:
		defer func() { <-a.admitted }()
	default:
		fail(503, "queue_full", "The inference queue is full")
		return
	}
	in, uploadErr := readUpload(w, r)
	if uploadErr != nil {
		fail(uploadErr.status, uploadErr.code, uploadErr.message)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), a.timeout)
	defer cancel()
	upstreamError := func() {
		if errors.Is(ctx.Err(), context.DeadlineExceeded) {
			fail(504, "inference_timeout", "The extraction deadline was exceeded")
		} else if ctx.Err() == nil {
			fail(503, "inference_unavailable", "OCR is unavailable")
		}
	}
	select {
	case a.active <- struct{}{}:
		defer func() { <-a.active }()
	case <-ctx.Done():
		upstreamError()
		return
	}
	result, err := a.process(ctx, in)
	if err != nil {
		var invalid *requestError
		if errors.As(err, &invalid) {
			fail(invalid.status, invalid.code, invalid.message)
		} else {
			upstreamError()
		}
		return
	}
	result.Metadata.RequestID = id
	result.Metadata.Model = a.model
	result.Metadata.ProcessingTime = time.Since(start).Milliseconds()
	writeJSON(w, 200, result)
}

func writeError(w http.ResponseWriter, id string, status int, code, message string) {
	writeJSON(w, status, map[string]string{"request_id": id, "code": code, "message": message})
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}
