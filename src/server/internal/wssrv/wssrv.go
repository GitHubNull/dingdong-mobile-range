// Package wssrv implements the WebSocket endpoints (/ws/echo, /ws/chat, /ws/heartbeat, /ws/subprotocol).
package wssrv

import (
	"encoding/json"
	"net/http"
	"strconv"
	"time"

	"github.com/gorilla/websocket"
)

// Register attaches all WebSocket handlers onto mux.
func Register(mux *http.ServeMux) {
	hub := newChatHub()
	mux.HandleFunc("GET /ws/echo", handleEcho)
	mux.Handle("GET /ws/chat", hub)
	mux.HandleFunc("GET /ws/heartbeat", handleHeartbeat)
	mux.HandleFunc("GET /ws/subprotocol", handleSubprotocol)
}

var upgrader = websocket.Upgrader{
	CheckOrigin: func(r *http.Request) bool { return true },
}

func handleEcho(w http.ResponseWriter, r *http.Request) {
	conn, err := upgrader.Upgrade(w, r, nil)
	if err != nil {
		return
	}
	defer conn.Close()
	for {
		mt, data, err := conn.ReadMessage()
		if err != nil {
			return
		}
		if mt == websocket.TextMessage && string(data) == `{"op":"info"}` {
			info := map[string]any{
				"type":        "info",
				"remote_addr": r.RemoteAddr,
				"subprotocol": conn.Subprotocol(),
				"time":        time.Now().UTC().Format(time.RFC3339Nano),
				"proto":       r.Proto,
			}
			b, _ := json.Marshal(info)
			if err := conn.WriteMessage(websocket.TextMessage, b); err != nil {
				return
			}
			continue
		}
		if err := conn.WriteMessage(mt, data); err != nil {
			return
		}
	}
}

func handleSubprotocol(w http.ResponseWriter, r *http.Request) {
	up := upgrader
	up.Subprotocols = []string{"dd.proto.v1", "dd.proto.v2"}
	conn, err := up.Upgrade(w, r, nil)
	if err != nil {
		return
	}
	defer conn.Close()
	if len(websocket.Subprotocols(r)) > 0 {
		msg, _ := json.Marshal(map[string]any{"selected_subprotocol": conn.Subprotocol()})
		if err := conn.WriteMessage(websocket.TextMessage, msg); err != nil {
			return
		}
	}
	for {
		mt, data, err := conn.ReadMessage()
		if err != nil {
			return
		}
		if err := conn.WriteMessage(mt, data); err != nil {
			return
		}
	}
}

type outbound struct {
	typ  int
	data []byte
}

func handleHeartbeat(w http.ResponseWriter, r *http.Request) {
	intervalMs := 1000
	if v, err := strconv.Atoi(r.URL.Query().Get("interval_ms")); err == nil && v > 0 {
		if v < 20 {
			v = 20
		}
		if v > 60000 {
			v = 60000
		}
		intervalMs = v
	}
	conn, err := upgrader.Upgrade(w, r, nil)
	if err != nil {
		return
	}
	defer conn.Close()

	out := make(chan outbound, 64)
	done := make(chan struct{})
	go func() {
		defer close(done)
		conn.SetPongHandler(func(appData string) error {
			sent, err := strconv.ParseInt(appData, 10, 64)
			rtt := float64(0)
			if err == nil {
				rtt = float64(time.Now().UnixNano()-sent) / 1e6
			}
			msg, _ := json.Marshal(map[string]any{"type": "pong_rtt", "rtt_ms": rtt})
			select {
			case out <- outbound{typ: websocket.TextMessage, data: msg}:
			default:
			}
			return nil
		})
		for {
			if _, _, err := conn.ReadMessage(); err != nil {
				return
			}
		}
	}()

	pingTicker := time.NewTicker(time.Duration(intervalMs) * time.Millisecond)
	appTicker := time.NewTicker(5 * time.Second)
	defer pingTicker.Stop()
	defer appTicker.Stop()

	for {
		select {
		case <-done:
			return
		case o := <-out:
			_ = conn.SetWriteDeadline(time.Now().Add(5 * time.Second))
			if err := conn.WriteMessage(o.typ, o.data); err != nil {
				return
			}
		case <-pingTicker.C:
			_ = conn.SetWriteDeadline(time.Now().Add(5 * time.Second))
			payload := strconv.FormatInt(time.Now().UnixNano(), 10)
			if err := conn.WriteControl(websocket.PingMessage, []byte(payload), time.Now().Add(5*time.Second)); err != nil {
				return
			}
		case <-appTicker.C:
			msg, _ := json.Marshal(map[string]any{"type": "heartbeat", "ts": time.Now().UTC().Format(time.RFC3339Nano)})
			_ = conn.SetWriteDeadline(time.Now().Add(5 * time.Second))
			if err := conn.WriteMessage(websocket.TextMessage, msg); err != nil {
				return
			}
		}
	}
}
