package httpserver

import (
	"bytes"
	"compress/gzip"
	"compress/zlib"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"
)

func compressedPayload(sizeKB int) []byte {
	target := sizeKB * 1024
	prefix := `{"ok":true,"size_kb":` + strconv.Itoa(sizeKB) + `,"data":"`
	suffix := `"}`
	fill := target - len(prefix) - len(suffix)
	if fill < 0 {
		fill = 0
	}
	return []byte(prefix + strings.Repeat("A", fill) + suffix)
}

func (a *App) handleGzip(w http.ResponseWriter, r *http.Request) {
	sizeKB := queryInt(r, "size", 64, 1, 20480)
	raw := compressedPayload(sizeKB)
	var buf bytes.Buffer
	gz := gzip.NewWriter(&buf)
	_, _ = gz.Write(raw)
	_ = gz.Close()

	w.Header().Set("Content-Encoding", "gzip")
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Content-Length", strconv.Itoa(buf.Len()))
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(buf.Bytes())
}

func (a *App) handleDeflate(w http.ResponseWriter, r *http.Request) {
	sizeKB := queryInt(r, "size", 64, 1, 20480)
	raw := compressedPayload(sizeKB)
	var buf bytes.Buffer
	zw := zlib.NewWriter(&buf)
	_, _ = zw.Write(raw)
	_ = zw.Close()

	w.Header().Set("Content-Encoding", "deflate")
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Content-Length", strconv.Itoa(buf.Len()))
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(buf.Bytes())
}

func (a *App) handleChunked(w http.ResponseWriter, r *http.Request) {
	chunks := queryInt(r, "chunks", 8, 1, 100)
	intervalMs := queryInt(r, "interval_ms", 200, 0, 2000)
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-cache")
	flusher, _ := w.(http.Flusher)
	for i := 1; i <= chunks; i++ {
		if i > 1 && intervalMs > 0 {
			select {
			case <-r.Context().Done():
				return
			case <-time.After(time.Duration(intervalMs) * time.Millisecond):
			}
		}
		line, _ := json.Marshal(map[string]any{"seq": i, "ts": time.Now().UTC().Format(time.RFC3339Nano)})
		if _, err := w.Write(append(line, '\n')); err != nil {
			return
		}
		if flusher != nil {
			flusher.Flush()
		}
	}
}

func (a *App) handleLarge(w http.ResponseWriter, r *http.Request) {
	mb := queryInt(r, "mb", 2, 1, 50)
	total := mb * 1024 * 1024
	w.Header().Set("Content-Type", "application/octet-stream")
	w.Header().Set("Content-Length", strconv.Itoa(total))
	w.WriteHeader(http.StatusOK)
	block := make([]byte, 256*1024)
	for i := range block {
		block[i] = byte((i*17 + i/1024) & 0xff)
	}
	remaining := total
	for remaining > 0 {
		n := len(block)
		if remaining < n {
			n = remaining
		}
		if _, err := w.Write(block[:n]); err != nil {
			return
		}
		remaining -= n
	}
}

func (a *App) handleSlow(w http.ResponseWriter, r *http.Request) {
	ms := queryInt(r, "ms", 3000, 0, 30000)
	start := time.Now()
	if ms > 0 {
		timer := time.NewTimer(time.Duration(ms) * time.Millisecond)
		defer timer.Stop()
		select {
		case <-r.Context().Done():
			return
		case <-timer.C:
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "elapsed_ms": time.Since(start).Milliseconds()})
}

func (a *App) handleSSE(w http.ResponseWriter, r *http.Request) {
	count := queryInt(r, "count", 10, 0, 10000)
	intervalMs := queryInt(r, "interval_ms", 500, 0, 60000)
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")
	w.Header().Set("X-Accel-Buffering", "no")
	w.WriteHeader(http.StatusOK)
	flusher, _ := w.(http.Flusher)
	for i := 1; ; i++ {
		if count > 0 && i > count {
			return
		}
		if i > 1 && intervalMs > 0 {
			select {
			case <-r.Context().Done():
				return
			case <-time.After(time.Duration(intervalMs) * time.Millisecond):
			}
		} else if r.Context().Err() != nil {
			return
		}
		payload, _ := json.Marshal(map[string]any{"seq": i, "ts": time.Now().UTC().Format(time.RFC3339Nano)})
		frame := fmt.Sprintf("id: %d\nevent: tick\ndata: %s\n\n", i, payload)
		if _, err := io.WriteString(w, frame); err != nil {
			return
		}
		if flusher != nil {
			flusher.Flush()
		}
	}
}

func (a *App) handleHTTP2(w http.ResponseWriter, r *http.Request) {
	alpn := ""
	if r.TLS != nil {
		alpn = r.TLS.NegotiatedProtocol
	} else if r.ProtoMajor == 2 {
		alpn = "h2c"
	} else {
		alpn = "http/1.1"
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":          true,
		"proto":       r.Proto,
		"proto_major": r.ProtoMajor,
		"tls":         r.TLS != nil,
		"alpn":        alpn,
	})
}

func (a *App) handleCORSRestricted(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":     true,
		"cors":   "restricted",
		"origin": "https://allowed.example",
	})
}
