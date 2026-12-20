package main

import (
	_ "embed"
	"strings"
)

//go:embed web/index.html
var indexHTML string

//go:embed web/app.css
var appCSS string

//go:embed web/app.js
var appJS string

func renderIndexPage() []byte {
	page := strings.ReplaceAll(indexHTML, "/* APP_CSS */", appCSS)
	page = strings.ReplaceAll(page, "/* APP_JS */", appJS)
	return []byte(page)
}
