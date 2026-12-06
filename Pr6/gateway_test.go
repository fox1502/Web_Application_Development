package main

import (
	"bufio"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gorilla/websocket"
)

func startServer(t *testing.T, hb Heartbeat) *httptest.Server {
	t.Helper()
	hub := NewHub(hb)
	go hub.Run()

	mux, err := newMux(hub)
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	return srv
}

func dial(t *testing.T, srv *httptest.Server, query string) *websocket.Conn {
	t.Helper()
	url := "ws" + strings.TrimPrefix(srv.URL, "http") + "/api/v1/ws" + query
	conn, _, err := websocket.DefaultDialer.Dial(url, nil)
	if err != nil {
		t.Fatalf("не вдалося підключитися до %s: %v", url, err)
	}
	t.Cleanup(func() { conn.Close() })
	return conn
}

func readText(t *testing.T, c *websocket.Conn, wait time.Duration) (string, error) {
	t.Helper()
	c.SetReadDeadline(time.Now().Add(wait))
	_, data, err := c.ReadMessage()
	return string(data), err
}

func TestRoomIsolation(t *testing.T) {
	srv := startServer(t, DefaultHeartbeat())

	a1 := dial(t, srv, "?room=alerts")
	a2 := dial(t, srv, "?room=alerts")
	g := dial(t, srv, "?room=general")
	time.Sleep(100 * time.Millisecond)

	if err := a1.WriteMessage(websocket.TextMessage, []byte("Увага! Перегрів вузла node-03")); err != nil {
		t.Fatal(err)
	}

	want := "[alerts] Увага! Перегрів вузла node-03"
	for i, c := range []*websocket.Conn{a1, a2} {
		got, err := readText(t, c, 2*time.Second)
		if err != nil || got != want {
			t.Errorf("клієнт alerts #%d: отримано %q, err=%v; очікувалось %q", i+1, got, err, want)
		}
	}

	if got, err := readText(t, g, 300*time.Millisecond); err == nil {
		t.Errorf("клієнт з кімнати general не мав отримати повідомлення, а отримав %q", got)
	}
}

func TestDefaultRoom(t *testing.T) {
	srv := startServer(t, DefaultHeartbeat())

	c1 := dial(t, srv, "")
	c2 := dial(t, srv, "?room=general")
	time.Sleep(100 * time.Millisecond)

	c1.WriteMessage(websocket.TextMessage, []byte("привіт"))

	for i, c := range []*websocket.Conn{c1, c2} {
		got, err := readText(t, c, 2*time.Second)
		if err != nil || got != "[general] привіт" {
			t.Errorf("клієнт #%d: отримано %q, err=%v", i+1, got, err)
		}
	}
}

func TestInvalidRoomName(t *testing.T) {
	srv := startServer(t, DefaultHeartbeat())

	resp, err := http.Get(srv.URL + "/api/v1/ws?room=" + "a%20b%3Cscript%3E")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusBadRequest {
		t.Errorf("очікувався статус 400, отримано %d", resp.StatusCode)
	}
}

func TestHeartbeat(t *testing.T) {
	hb := Heartbeat{WriteWait: time.Second, PingPeriod: 50 * time.Millisecond, PongWait: 200 * time.Millisecond}
	srv := startServer(t, hb)

	dead := dial(t, srv, "?room=alerts")
	live := dial(t, srv, "?room=alerts")
	sender := dial(t, srv, "?room=alerts")

	received := make(chan string, 8)
	for _, c := range []*websocket.Conn{live, sender} {
		go func(c *websocket.Conn) {
			for {
				_, data, err := c.ReadMessage()
				if err != nil {
					return
				}
				received <- string(data)
			}
		}(c)
	}

	time.Sleep(700 * time.Millisecond)

	dead.SetReadDeadline(time.Now().Add(time.Second))
	if _, _, err := dead.ReadMessage(); err == nil {
		t.Error("зависший клієнт мав бути відключений за таймаутом Pong")
	}

	if err := sender.WriteMessage(websocket.TextMessage, []byte("ping-test")); err != nil {
		t.Fatalf("живий клієнт неочікувано відключився: %v", err)
	}
	for i := 0; i < 2; i++ {
		select {
		case got := <-received:
			if got != "[alerts] ping-test" {
				t.Errorf("отримано %q", got)
			}
		case <-time.After(2 * time.Second):
			t.Fatal("живий клієнт не отримав повідомлення")
		}
	}
}

func TestSSEStream(t *testing.T) {
	srv := startServer(t, DefaultHeartbeat())

	resp, err := http.Get(srv.URL + "/api/v1/metrics/stream")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()

	if ct := resp.Header.Get("Content-Type"); ct != "text/event-stream" {
		t.Errorf("Content-Type = %q", ct)
	}
	if cc := resp.Header.Get("Cache-Control"); cc != "no-cache" {
		t.Errorf("Cache-Control = %q", cc)
	}

	events := make(chan Metrics, 4)
	go func() {
		sc := bufio.NewScanner(resp.Body)
		for sc.Scan() {
			line := sc.Text()
			if !strings.HasPrefix(line, "data: ") {
				continue
			}
			var m Metrics
			if json.Unmarshal([]byte(strings.TrimPrefix(line, "data: ")), &m) == nil {
				events <- m
			}
		}
	}()

	for i := 0; i < 2; i++ {
		select {
		case m := <-events:
			if m.Goroutines <= 0 || m.AllocMB <= 0 {
				t.Errorf("некоректні метрики: %+v", m)
			}
			if _, err := time.Parse(time.RFC3339, m.Time); err != nil {
				t.Errorf("час не в форматі RFC3339: %q", m.Time)
			}
		case <-time.After(3 * time.Second):
			t.Fatalf("подію №%d не отримано вчасно", i+1)
		}
	}
}

func TestStaticIndex(t *testing.T) {
	srv := startServer(t, DefaultHeartbeat())

	resp, err := http.Get(srv.URL + "/")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("статус %d", resp.StatusCode)
	}
}
