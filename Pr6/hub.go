package main

import (
	"log"
	"time"
)

type Heartbeat struct {
	WriteWait  time.Duration // максимальний час запису одного фрейму
	PongWait   time.Duration // скільки чекаємо Pong, перш ніж закрити з'єднання
	PingPeriod time.Duration // як часто сервер надсилає Ping (має бути менше за PongWait)
}

func DefaultHeartbeat() Heartbeat {
	return Heartbeat{
		WriteWait:  10 * time.Second,
		PongWait:   40 * time.Second,
		PingPeriod: 30 * time.Second,
	}
}

type Message struct {
	Room   string  // цільова кімната
	Sender *Client // відправник (потрібен для логів)
	Text   string  // текст повідомлення
}

type Hub struct {
	clients    map[*Client]bool
	broadcast  chan Message
	register   chan *Client
	unregister chan *Client
	hb         Heartbeat
}

func NewHub(hb Heartbeat) *Hub {
	return &Hub{
		clients:    make(map[*Client]bool),
		broadcast:  make(chan Message),
		register:   make(chan *Client),
		unregister: make(chan *Client),
		hb:         hb,
	}
}

func (h *Hub) Run() {
	for {
		select {
		case c := <-h.register:
			h.clients[c] = true

		case c := <-h.unregister:
			if _, ok := h.clients[c]; ok {
				delete(h.clients, c)
				close(c.send)
			}

		case msg := <-h.broadcast:
			h.deliver(msg)
		}
	}
}

func (h *Hub) deliver(msg Message) {
	log.Printf("[HUB BROADCAST] [Кімната: %s] Отримано повідомлення: %q", msg.Room, msg.Text)

	data := []byte("[" + msg.Room + "] " + msg.Text)
	delivered := 0

	for c := range h.clients {
		if c.room != msg.Room {
			continue
		}
		select {
		case c.send <- data:
			delivered++
		default:
			log.Printf("[HUB] Буфер клієнта %s переповнений, з'єднання закривається", c.addr)
			delete(h.clients, c)
			close(c.send)
		}
	}

	log.Printf("[HUB BROADCAST] Сповіщено клієнтів у кімнаті [%s]: %d", msg.Room, delivered)
}
