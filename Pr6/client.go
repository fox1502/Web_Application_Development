package main

import (
	"log"
	"net/http"
	"regexp"
	"strings"
	"time"

	"github.com/gorilla/websocket"
)

const (
	defaultRoom    = "general"
	sendBufferSize = 256  // місткість каналу відправки клієнта
	maxMessageSize = 4096 // максимальний розмір вхідного повідомлення, байт
)

// назва кімнати: літери, цифри, "_" та "-", до 32 символів
var roomNameRe = regexp.MustCompile(`^[\p{L}\p{N}_-]{1,32}$`)

var upgrader = websocket.Upgrader{
	CheckOrigin: func(r *http.Request) bool {
		return true // дозволяємо підключення з будь-яких джерел
	},
}

// Client — один підключений WebSocket-клієнт.
type Client struct {
	hub  *Hub
	conn *websocket.Conn
	send chan []byte // буферизований канал вихідних повідомлень
	room string
	addr string
}

// readPump читає повідомлення з сокета та передає їх у hub.broadcast.
// Для кожного з'єднання працює в окремій горутині (це єдиний "читач" сокета).
func (c *Client) readPump() {
	defer func() {
		c.hub.unregister <- c
		c.conn.Close()
		log.Printf("[WS] Клієнт %s відключився від кімнати [%s]", c.addr, c.room)
	}()

	hb := c.hub.hb
	c.conn.SetReadLimit(maxMessageSize)
	c.conn.SetReadDeadline(time.Now().Add(hb.PongWait))
	c.conn.SetPongHandler(func(string) error {
		// клієнт живий — продовжуємо дедлайн читання
		c.conn.SetReadDeadline(time.Now().Add(hb.PongWait))
		log.Printf("[HEARTBEAT] Pong отримано від клієнта %s", c.addr)
		return nil
	})

	for {
		_, data, err := c.conn.ReadMessage()
		if err != nil {
			// звичайне закриття вкладки / клієнта помилкою не вважаємо
			if websocket.IsUnexpectedCloseError(err,
				websocket.CloseGoingAway,
				websocket.CloseNormalClosure,
				websocket.CloseNoStatusReceived) {
				log.Printf("[WS] Помилка читання від %s: %v", c.addr, err)
			}
			return
		}

		text := strings.TrimSpace(string(data))
		if text == "" {
			continue
		}
		c.hub.broadcast <- Message{Room: c.room, Sender: c, Text: text}
	}
}

// writePump пише повідомлення з c.send у сокет та періодично надсилає Ping.
// Тільки ця горутина пише в conn, бо *websocket.Conn не підтримує
// паралельний запис із кількох горутин.
func (c *Client) writePump() {
	hb := c.hub.hb
	ticker := time.NewTicker(hb.PingPeriod)
	defer func() {
		ticker.Stop()
		c.conn.Close()
	}()

	for {
		select {
		case msg, ok := <-c.send:
			c.conn.SetWriteDeadline(time.Now().Add(hb.WriteWait))
			if !ok {
				// hub закрив канал — коректно завершуємо з'єднання
				c.conn.WriteMessage(websocket.CloseMessage, []byte{})
				return
			}
			if err := c.conn.WriteMessage(websocket.TextMessage, msg); err != nil {
				return
			}

		case <-ticker.C:
			c.conn.SetWriteDeadline(time.Now().Add(hb.WriteWait))
			if err := c.conn.WriteMessage(websocket.PingMessage, nil); err != nil {
				return
			}
			log.Printf("[HEARTBEAT] Ping надіслано клієнту %s", c.addr)
		}
	}
}

// serveWS — обробник GET /api/v1/ws?room=<назва>.
func serveWS(hub *Hub) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		room := r.URL.Query().Get("room")
		if room == "" {
			room = defaultRoom
		}
		if !roomNameRe.MatchString(room) {
			http.Error(w, "некоректна назва кімнати", http.StatusBadRequest)
			return
		}

		conn, err := upgrader.Upgrade(w, r, nil)
		if err != nil {
			log.Printf("[WS] Upgrade не вдався: %v", err)
			return
		}

		client := &Client{
			hub:  hub,
			conn: conn,
			send: make(chan []byte, sendBufferSize),
			room: room,
			addr: conn.RemoteAddr().String(),
		}
		hub.register <- client
		log.Printf("[WS] Новий клієнт підключився до кімнати [%s]: %s", room, client.addr)

		go client.writePump()
		client.readPump() // блокує, поки з'єднання не закриється
	}
}
