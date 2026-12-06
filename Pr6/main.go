package main

import (
	"context"
	"embed"
	"errors"
	"flag"
	"io/fs"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"
)

// статичні файли вебклієнта вбудовуються в бінарник
//
//go:embed web
var webFS embed.FS

func newMux(hub *Hub) (*http.ServeMux, error) {
	staticFiles, err := fs.Sub(webFS, "web")
	if err != nil {
		return nil, err
	}

	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/v1/metrics/stream", metricsStreamHandler)
	mux.HandleFunc("GET /api/v1/ws", serveWS(hub))
	mux.Handle("/", http.FileServer(http.FS(staticFiles)))
	return mux, nil
}

func main() {
	addr := flag.String("addr", ":8080", "адреса, на якій слухає сервер")
	hb := DefaultHeartbeat()
	flag.DurationVar(&hb.PingPeriod, "ping", hb.PingPeriod, "інтервал надсилання Ping")
	flag.DurationVar(&hb.PongWait, "pong", hb.PongWait, "скільки чекати Pong до закриття з'єднання")
	flag.Parse()

	if hb.PongWait <= hb.PingPeriod {
		log.Fatal("значення -pong має бути більшим за -ping")
	}

	log.SetFlags(0)
	log.Println("=== Сервіс реального часу (SSE & WebSockets Gateway) ===")

	hub := NewHub(hb)
	go hub.Run()
	log.Println("[СЕРВЕР] Диспетчер WebSocket Hub успішно запущено")

	mux, err := newMux(hub)
	if err != nil {
		log.Fatal(err)
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	srv := &http.Server{
		Addr:              *addr,
		Handler:           mux,
		ReadHeaderTimeout: 5 * time.Second,
		BaseContext:       func(net.Listener) context.Context { return ctx },
	}

	go func() {
		<-ctx.Done()
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		srv.Shutdown(shutdownCtx)
	}()

	log.Printf("[СЕРВЕР] HTTP-слухач відкрито на порту %s", *addr)
	if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
		log.Fatal(err)
	}
	log.Println("[СЕРВЕР] Сервер зупинено")
}
