package middleware

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"device-registry/internal/handler"
)

func TestRecovererReturnsStandardError(t *testing.T) {
	h := Recoverer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		panic("boom")
	}))
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest("GET", "/", nil))

	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("очікували 500, отримали %d", rec.Code)
	}
	var e handler.ErrorResponse
	if err := json.NewDecoder(rec.Body).Decode(&e); err != nil || e.Status != 500 {
		t.Fatalf("некоректне тіло помилки: %+v (%v)", e, err)
	}
}

func TestCORSHeadersAndPreflight(t *testing.T) {
	called := false
	h := CORS(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { called = true }))

	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest("OPTIONS", "/api/v1/devices", nil))
	if rec.Code != http.StatusNoContent || called {
		t.Fatalf("preflight: очікували 204 без виклику next, отримали %d (called=%v)", rec.Code, called)
	}
	if rec.Header().Get("Access-Control-Allow-Origin") != "*" {
		t.Fatal("немає Access-Control-Allow-Origin: *")
	}
	if rec.Header().Get("Access-Control-Allow-Methods") != "GET, POST, PUT, DELETE, OPTIONS" {
		t.Fatal("неправильні Allow-Methods")
	}
	if rec.Header().Get("Access-Control-Allow-Headers") != "Content-Type, Authorization" {
		t.Fatal("неправильні Allow-Headers")
	}

	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest("GET", "/", nil))
	if !called {
		t.Fatal("звичайний запит має доходити до next")
	}
}
