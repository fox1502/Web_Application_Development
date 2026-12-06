package handler

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/go-chi/chi/v5"

	"device-registry/internal/domain"
	"device-registry/internal/repository"
)

func newTestRouter() http.Handler {
	h := NewDeviceHandler(repository.NewMemoryDeviceRepository())
	r := chi.NewRouter()
	r.Route("/api/v1/devices", h.Routes)
	return r
}

func do(t *testing.T, srv http.Handler, method, path, body string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	rec := httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	return rec
}

const sensorJSON = `{"name":"Main Thermal Sensor","ip_address":"192.168.1.50","type":"sensor","status":"online"}`

func TestCRUDLifecycle(t *testing.T) {
	srv := newTestRouter()

	rec := do(t, srv, "POST", "/api/v1/devices", sensorJSON)
	if rec.Code != http.StatusCreated {
		t.Fatalf("POST: очікували 201, отримали %d", rec.Code)
	}
	var created domain.Device
	json.NewDecoder(rec.Body).Decode(&created)
	if created.ID != "dev-001" {
		t.Fatalf("очікували ID dev-001, отримали %q", created.ID)
	}

	if rec = do(t, srv, "GET", "/api/v1/devices/dev-001", ""); rec.Code != http.StatusOK {
		t.Fatalf("GET: очікували 200, отримали %d", rec.Code)
	}

	upd := `{"name":"Main Thermal Sensor","ip_address":"192.168.1.51","type":"sensor","status":"offline"}`
	rec = do(t, srv, "PUT", "/api/v1/devices/dev-001", upd)
	if rec.Code != http.StatusOK {
		t.Fatalf("PUT: очікували 200, отримали %d", rec.Code)
	}
	var updated domain.Device
	json.NewDecoder(rec.Body).Decode(&updated)
	if updated.Status != "offline" || updated.IPAddress != "192.168.1.51" || updated.ID != "dev-001" {
		t.Fatalf("PUT: поля не оновилися: %+v", updated)
	}

	if rec = do(t, srv, "DELETE", "/api/v1/devices/dev-001", ""); rec.Code != http.StatusNoContent || rec.Body.Len() != 0 {
		t.Fatalf("DELETE: очікували 204 без тіла, отримали %d (%d байт)", rec.Code, rec.Body.Len())
	}
	if rec = do(t, srv, "GET", "/api/v1/devices/dev-001", ""); rec.Code != http.StatusNotFound {
		t.Fatalf("GET після DELETE: очікували 404, отримали %d", rec.Code)
	}
}

func TestErrors(t *testing.T) {
	srv := newTestRouter()

	cases := []struct {
		name, method, path, body string
		want                     int
	}{
		{"невалідний JSON", "POST", "/api/v1/devices", `{oops`, 400},
		{"порожнє тіло", "POST", "/api/v1/devices", ``, 400},
		{"немає обов'язкових полів", "POST", "/api/v1/devices", `{"name":"x"}`, 400},
		{"невалідний IP", "POST", "/api/v1/devices", `{"name":"x","ip_address":"abc","type":"sensor"}`, 400},
		{"невалідний статус", "POST", "/api/v1/devices", `{"name":"x","ip_address":"10.0.0.1","type":"sensor","status":"sleep"}`, 400},
		{"GET неіснуючого", "GET", "/api/v1/devices/unknown", "", 404},
		{"PUT неіснуючого", "PUT", "/api/v1/devices/unknown", sensorJSON, 404},
		{"DELETE неіснуючого", "DELETE", "/api/v1/devices/unknown", "", 404},
	}
	for _, c := range cases {
		rec := do(t, srv, c.method, c.path, c.body)
		if rec.Code != c.want {
			t.Errorf("%s: очікували %d, отримали %d", c.name, c.want, rec.Code)
			continue
		}
		var e ErrorResponse
		if err := json.NewDecoder(rec.Body).Decode(&e); err != nil || e.Status != c.want || e.Error == "" || e.Message == "" {
			t.Errorf("%s: некоректний формат помилки: %+v (%v)", c.name, e, err)
		}
		if ct := rec.Header().Get("Content-Type"); ct != "application/json" {
			t.Errorf("%s: Content-Type = %q", c.name, ct)
		}
	}
}

func TestFilter(t *testing.T) {
	srv := newTestRouter()
	do(t, srv, "POST", "/api/v1/devices", sensorJSON)
	do(t, srv, "POST", "/api/v1/devices", `{"name":"GW","ip_address":"192.168.1.1","type":"gateway","status":"offline"}`)
	do(t, srv, "POST", "/api/v1/devices", `{"name":"S2","ip_address":"192.168.1.60","type":"sensor","status":"offline"}`)

	count := func(query string) int {
		rec := do(t, srv, "GET", "/api/v1/devices"+query, "")
		var list []domain.Device
		json.NewDecoder(rec.Body).Decode(&list)
		return len(list)
	}
	checks := map[string]int{
		"":                            3,
		"?status=online":              1,
		"?type=sensor":                2,
		"?type=sensor&status=online":  1,
		"?type=gateway&status=online": 0,
	}
	for q, want := range checks {
		if got := count(q); got != want {
			t.Errorf("фільтр %q: очікували %d, отримали %d", q, want, got)
		}
	}
}

func TestConcurrentAccess(t *testing.T) {
	srv := newTestRouter()
	var wg sync.WaitGroup
	for i := 0; i < 50; i++ {
		wg.Add(3)
		go func() { defer wg.Done(); do(t, srv, "POST", "/api/v1/devices", sensorJSON) }()
		go func() { defer wg.Done(); do(t, srv, "GET", "/api/v1/devices", "") }()
		go func() { defer wg.Done(); do(t, srv, "DELETE", "/api/v1/devices/dev-001", "") }()
	}
	wg.Wait()
}
