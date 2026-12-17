package main

import (
	_ "embed"
	"encoding/json"
	"net/http"
)

//go:embed dashboard/index.html
var dashboardHTML []byte

//go:embed dashboard/view.css
var dashboardCSS []byte

//go:embed dashboard/view.js
var dashboardJS []byte

func dashboardAsset(contentType string, data []byte) http.HandlerFunc {
	return func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", contentType)
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Content-Security-Policy", "default-src 'none'; style-src 'self'; script-src 'self'; connect-src 'self'; frame-ancestors 'self'")
		_, _ = w.Write(data)
	}
}

var dashboardPage = dashboardAsset("text/html; charset=utf-8", dashboardHTML)

func writeJSON(w http.ResponseWriter, data any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	_ = json.NewEncoder(w).Encode(data)
}
