package main

import (
	"context"
	"errors"
	"log"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"syscall"
	"time"

	"github.com/PhantaSnow/japanese-id-vlm/internal/service"
)

func main() {
	timeout, err := time.ParseDuration(env("INFERENCE_TIMEOUT", "120s"))
	if err != nil || timeout <= 0 {
		log.Fatal("INFERENCE_TIMEOUT must be a positive duration")
	}
	enabled, err := strconv.ParseBool(env("MY_NUMBER_ENABLED", "false"))
	if err != nil {
		log.Fatal("MY_NUMBER_ENABLED must be a boolean")
	}
	keepAlive := env("OCR_KEEP_ALIVE", "5m")
	if _, err := time.ParseDuration(keepAlive); err != nil {
		log.Fatal("OCR_KEEP_ALIVE must be a duration")
	}
	model := env("OCR_MODEL", "glm-ocr:q8_0")
	ocr, err := service.NewOllama(env("OLLAMA_URL", "http://127.0.0.1:11434"), model, keepAlive)
	if err != nil {
		log.Fatal(err)
	}
	api := service.NewAPI(ocr, model, timeout, enabled)
	server := &http.Server{
		Addr: env("LISTEN_ADDR", ":8080"), Handler: api,
		ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 30 * time.Second,
		WriteTimeout: timeout + 35*time.Second, IdleTimeout: 60 * time.Second,
	}
	signals, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	done := make(chan error, 1)
	go func() {
		log.Printf("listening on %s", server.Addr)
		done <- server.ListenAndServe()
	}()
	select {
	case err := <-done:
		if !errors.Is(err, http.ErrServerClosed) {
			log.Fatal(err)
		}
	case <-signals.Done():
		api.Stop()
		drain, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		if err := server.Shutdown(drain); err != nil {
			_ = server.Close()
		}
	}
}

func env(key, fallback string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return fallback
}
