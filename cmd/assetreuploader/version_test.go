package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
)

func versionRequest(t *testing.T, router http.Handler, version string, chunked bool) int {
	t.Helper()
	body, err := json.Marshal(map[string]string{"pluginVersion": version, "assetType": "unknown"})
	if err != nil {
		t.Fatal(err)
	}
	if !chunked {
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/reupload", bytes.NewReader(body)))
		return rec.Code
	}
	start := httptest.NewRecorder()
	router.ServeHTTP(start, httptest.NewRequest(http.MethodPost, "/reupload/chunks/start", strings.NewReader(fmt.Sprint(len(body)))))
	if start.Code != http.StatusOK {
		t.Fatalf("start: %d", start.Code)
	}
	id := start.Body.String()
	part := httptest.NewRecorder()
	router.ServeHTTP(part, httptest.NewRequest(http.MethodPost, "/reupload/chunks/part?id="+id+"&index=0", bytes.NewReader(body)))
	if part.Code != http.StatusOK {
		t.Fatalf("part: %d", part.Code)
	}
	commit := httptest.NewRecorder()
	router.ServeHTTP(commit, httptest.NewRequest(http.MethodPost, "/reupload/chunks/commit?id="+id, nil))
	return commit.Code
}

func TestVersionCompatibility(t *testing.T) {
	original := CompatiblePluginVersion
	defer func() { CompatiblePluginVersion = original }()
	for _, tc := range []struct {
		expected, plugin string
		status           int
	}{
		{"1.8", "1.8", http.StatusNotFound},
		{"1.8", "1.8\n", http.StatusNotFound},
		{"1.8\r\n", " 1.8 ", http.StatusNotFound},
		{"1.8", "1.7.4", http.StatusConflict},
		{"1.8", "", http.StatusConflict},
		{"", "1.7.4", http.StatusNotFound},
	} {
		for _, chunked := range []bool{false, true} {
			CompatiblePluginVersion = tc.expected
			if got := versionRequest(t, newRouter(nil), tc.plugin, chunked); got != tc.status {
				t.Errorf("expected version %q, plugin %q, chunked %v: got %d, want %d", tc.expected, tc.plugin, chunked, got, tc.status)
			}
		}
	}
}

// Run with the release ldflags to verify that the embedded version accepts the actual plugin file.
func TestReleaseVersionMatchesPluginFile(t *testing.T) {
	if CompatiblePluginVersion == "" {
		t.Skip("no version supplied via ldflags")
	}
	data, err := os.ReadFile("../../plugin/Version.txt")
	if err != nil {
		t.Fatal(err)
	}
	for _, chunked := range []bool{false, true} {
		if got := versionRequest(t, newRouter(nil), string(data), chunked); got != http.StatusNotFound {
			t.Errorf("plugin version from file, chunked %v: got status %d", chunked, got)
		}
	}
}
