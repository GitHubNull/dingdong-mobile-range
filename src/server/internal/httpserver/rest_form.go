package httpserver

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"io"
	"net/http"
	"sort"
	"strconv"
	"strings"
)

func (a *App) handleFormPage(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_, _ = io.WriteString(w, `<!DOCTYPE html>
<html lang="zh-CN"><head><meta charset="utf-8"><title>叮咚靶场表单</title></head>
<body style="font-family:sans-serif;background:#f5f5f7;padding:24px">
<div style="max-width:520px;margin:0 auto;background:#fff;padding:24px;border-radius:8px">
<h2>叮咚移动端靶场 - 表单提交测试</h2>
<form action="/api/v1/form" method="POST">
<p>用户名: <input type="text" name="username" value="dd_tester"></p>
<p>备注: <input type="text" name="comment" value="抓包测试文本"></p>
<input type="hidden" name="channel" value="h5-form">
<p>启用选项: <input type="checkbox" name="enabled" value="yes" checked></p>
<p><button type="submit">提交 POST</button></p>
</form></div></body></html>`)
}

func (a *App) handleFormSubmit(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseForm(); err != nil {
		writeErr(w, http.StatusBadRequest, "INVALID_FORM", err.Error())
		return
	}
	form := map[string][]string(r.PostForm)
	if form == nil {
		form = map[string][]string{}
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "form": form})
}

func (a *App) handleUpload(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, 32<<20)
	if err := r.ParseMultipartForm(32 << 20); err != nil {
		writeErr(w, http.StatusBadRequest, "UPLOAD_TOO_LARGE", "multipart 解析失败或超过 32 MiB 限制: "+err.Error())
		return
	}
	type fileInfo struct {
		Field       string `json:"field"`
		Filename    string `json:"filename"`
		Size        int64  `json:"size"`
		SHA256      string `json:"sha256"`
		ContentType string `json:"content_type"`
	}
	files := make([]fileInfo, 0)
	if r.MultipartForm != nil {
		keys := make([]string, 0, len(r.MultipartForm.File))
		for k := range r.MultipartForm.File {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, field := range keys {
			for _, fh := range r.MultipartForm.File[field] {
				f, err := fh.Open()
				if err != nil {
					continue
				}
				data, _ := io.ReadAll(f)
				_ = f.Close()
				ct := fh.Header.Get("Content-Type")
				if ct == "" {
					ct = http.DetectContentType(data)
				}
				files = append(files, fileInfo{
					Field:       field,
					Filename:    fh.Filename,
					Size:        int64(len(data)),
					SHA256:      sha256Hex(data),
					ContentType: ct,
				})
			}
		}
	}
	fields := map[string][]string{}
	if r.MultipartForm != nil {
		for k, v := range r.MultipartForm.Value {
			fields[k] = append([]string(nil), v...)
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "files": files, "fields": fields})
}

func buildPNG() []byte {
	img := image.NewRGBA(image.Rect(0, 0, 320, 200))
	for y := 0; y < 200; y++ {
		for x := 0; x < 320; x++ {
			c := color.RGBA{R: uint8((x * 255) / 320), G: uint8((y * 255) / 200), B: uint8(64 + ((x + y) % 160)), A: 255}
			if x > 40 && x < 280 && y > 60 && y < 140 {
				c = color.RGBA{R: 255 - uint8((x*255)/320), G: 220, B: 80, A: 255}
			}
			img.SetRGBA(x, y, c)
		}
	}
	var buf bytes.Buffer
	_ = png.Encode(&buf, img)
	return buf.Bytes()
}

func (a *App) handleDownload(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	typ := q.Get("type")
	if typ == "" {
		typ = "bin"
	}
	sizeKB := queryInt(r, "size", 256, 1, 20480)
	var (
		data    []byte
		ct      string
		defName string
	)
	switch typ {
	case "png":
		data = buildPNG()
		ct = "image/png"
		defName = "range-image.png"
	case "text":
		n := sizeKB * 1024
		pattern := strings.Repeat("dingdong-range deterministic text payload 0123456789\n", 64)
		buf := make([]byte, 0, n)
		for len(buf) < n {
			need := n - len(buf)
			chunk := pattern
			if need < len(chunk) {
				chunk = chunk[:need]
			}
			buf = append(buf, chunk...)
		}
		data = buf
		ct = "text/plain; charset=utf-8"
		defName = "range-text.txt"
	default:
		typ = "bin"
		n := sizeKB * 1024
		buf := make([]byte, n)
		for i := range buf {
			buf[i] = byte((i*31 + i/256) % 256)
		}
		data = buf
		ct = "application/octet-stream"
		defName = "range-data.bin"
	}
	filename := q.Get("filename")
	if filename == "" {
		filename = defName
	}
	filename = strings.Map(func(r rune) rune {
		if r == '"' || r == '\\' || r < 32 || r == 127 || r > 126 {
			return '_'
		}
		return r
	}, filename)

	w.Header().Set("Content-Type", ct)
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="%s"`, filename))
	w.Header().Set("X-Content-SHA256", sha256Hex(data))
	w.Header().Set("Content-Length", strconv.Itoa(len(data)))
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(data)
}
