package main

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/go-chi/chi/v5"
	chimw "github.com/go-chi/chi/v5/middleware"

	"device-registry/internal/handler"
	"device-registry/internal/middleware"
	"device-registry/internal/repository"
)

const addr = ":8080"

func main() {
	fmt.Println("=== Мережевий реєстр пристроїв (Device Registry API) ===")

	repo := repository.NewMemoryDeviceRepository()
	fmt.Println("[СЕРВЕР] Ініціалізація сховища даних (sync.RWMutex: active)")

	deviceHandler := handler.NewDeviceHandler(repo)

	r := chi.NewRouter()

	r.Use(chimw.RealIP)
	r.Use(middleware.Logger)
	r.Use(middleware.Recoverer)
	r.Use(middleware.CORS)
	fmt.Println("[СЕРВЕР] Конвеєр Middleware підключено: RealIP, Logger, Recoverer, CORS")

	r.Route("/api/v1/devices", deviceHandler.Routes)
	r.Get("/api/v1/debug/panic", deviceHandler.Panic)
	fmt.Println("[СЕРВЕР] Маршрути Chi змонтовано на префіксі /api/v1/devices")

	r.NotFound(func(w http.ResponseWriter, r *http.Request) {
		handler.WriteError(w, http.StatusNotFound, "Resource Not Found",
			fmt.Sprintf("Route '%s' does not exist", r.URL.Path))
	})
	r.MethodNotAllowed(func(w http.ResponseWriter, r *http.Request) {
		handler.WriteError(w, http.StatusMethodNotAllowed, "Method Not Allowed",
			fmt.Sprintf("Method %s is not allowed for '%s'", r.Method, r.URL.Path))
	})

	srv := &http.Server{
		Addr:              addr,
		Handler:           r,
		ReadHeaderTimeout: 5 * time.Second,
	}

	serverErr := make(chan error, 1)
	go func() {
		fmt.Printf("[СЕРВЕР] HTTP-сервер запущено на порту %s...\n", addr)
		serverErr <- srv.ListenAndServe()
	}()

	stop := make(chan os.Signal, 1)
	signal.Notify(stop, os.Interrupt, syscall.SIGTERM)

	select {
	case err := <-serverErr:
		if !errors.Is(err, http.ErrServerClosed) {
			log.Fatalf("[ПОМИЛКА] сервер не запустився: %v", err)
		}
	case <-stop:
		fmt.Println("\n[СЕРВЕР] Отримано сигнал завершення, зупиняємо сервер...")
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if err := srv.Shutdown(ctx); err != nil {
			log.Fatalf("[ПОМИЛКА] некоректне завершення: %v", err)
		}
		fmt.Println("[СЕРВЕР] Сервер зупинено коректно.")
	}
}
