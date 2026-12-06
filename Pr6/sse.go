package main

import (
	"encoding/json"
	"fmt"
	"log"
	"math"
	"net/http"
	"runtime"
	"time"
)

type Metrics struct {
	Time       string  `json:"time"`
	Goroutines int     `json:"goroutines"`
	AllocMB    float64 `json:"alloc_mb"`
}

func collectMetrics() Metrics {
	var m runtime.MemStats
	runtime.ReadMemStats(&m)
	return Metrics{
		Time:       time.Now().Format(time.RFC3339),
		Goroutines: runtime.NumGoroutine(),
		AllocMB:    math.Round(float64(m.Alloc)/1024/1024*100) / 100,
	}
}

func metricsStreamHandler(w http.ResponseWriter, r *http.Request) {
	flusher, ok := w.(http.Flusher)
	if !ok {
		http.Error(w, "Streaming unsupported", http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")

	log.Printf("[SSE] Нове підключення клієнта телеметрії: %s", r.RemoteAddr)

	flusher.Flush()

	ticker := time.NewTicker(1 * time.Second)
	defer ticker.Stop()

	for {
		select {
		case <-r.Context().Done():
			log.Printf("[SSE] Клієнт %s розірвав з'єднання. Очищення ресурсів виконано.", r.RemoteAddr)
			return

		case <-ticker.C:
			payload, err := json.Marshal(collectMetrics())
			if err != nil {
				log.Printf("[SSE] Помилка серіалізації метрик: %v", err)
				return
			}
			if _, err := fmt.Fprintf(w, "data: %s\n\n", payload); err != nil {
				return
			}
			flusher.Flush()
		}
	}
}
