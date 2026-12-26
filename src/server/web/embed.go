// Package web embeds the static H5 test panel files into the Go binary.
package web

import "embed"

//go:embed index.html assets/app.js assets/style.css
var FS embed.FS
