package wssrv

import (
	"encoding/json"
	"fmt"
	"math/rand/v2"
	"net/http"
	"sync"
	"time"

	"github.com/gorilla/websocket"
)

type chatClient struct {
	conn *websocket.Conn
	send chan []byte
	name string
	room string
}

type chatHub struct {
	mu    sync.Mutex
	rooms map[string]map[*chatClient]struct{}
}

func newChatHub() *chatHub {
	return &chatHub{rooms: make(map[string]map[*chatClient]struct{})}
}

func (h *chatHub) broadcast(room string, msg map[string]any, except *chatClient) {
	msg["room"] = room
	b, err := json.Marshal(msg)
	if err != nil {
		return
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	for c := range h.rooms[room] {
		if c == except {
			continue
		}
		select {
		case c.send <- b:
		default:
		}
	}
}

func (h *chatHub) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	room := r.URL.Query().Get("room")
	if room == "" {
		room = "lobby"
	}
	name := r.URL.Query().Get("name")
	if name == "" {
		name = fmt.Sprintf("guest-%04d", rand.IntN(10000))
	}
	conn, err := upgrader.Upgrade(w, r, nil)
	if err != nil {
		return
	}
	c := &chatClient{conn: conn, send: make(chan []byte, 64), name: name, room: room}

	h.mu.Lock()
	if h.rooms[room] == nil {
		h.rooms[room] = make(map[*chatClient]struct{})
	}
	h.rooms[room][c] = struct{}{}
	h.mu.Unlock()

	go c.writeLoop()
	h.broadcast(room, map[string]any{"type": "join", "name": name, "ts": time.Now().UnixMilli()}, nil)

	defer func() {
		h.mu.Lock()
		if clients, ok := h.rooms[room]; ok {
			delete(clients, c)
			if len(clients) == 0 {
				delete(h.rooms, room)
			}
		}
		h.mu.Unlock()
		close(c.send)
		conn.Close()
		h.broadcast(room, map[string]any{"type": "leave", "name": name, "ts": time.Now().UnixMilli()}, nil)
	}()

	for {
		_, data, err := conn.ReadMessage()
		if err != nil {
			return
		}
		text := string(data)
		var parsed map[string]any
		if err := json.Unmarshal(data, &parsed); err == nil {
			if t, ok := parsed["text"].(string); ok {
				text = t
			}
		}
		h.broadcast(room, map[string]any{
			"type": "msg",
			"name": name,
			"text": text,
			"ts":   time.Now().UnixMilli(),
		}, nil)
	}
}

func (c *chatClient) writeLoop() {
	for b := range c.send {
		_ = c.conn.SetWriteDeadline(time.Now().Add(10 * time.Second))
		if err := c.conn.WriteMessage(websocket.TextMessage, b); err != nil {
			return
		}
	}
	_ = c.conn.WriteControl(websocket.CloseMessage, websocket.FormatCloseMessage(websocket.CloseNormalClosure, ""), time.Now().Add(time.Second))
}
