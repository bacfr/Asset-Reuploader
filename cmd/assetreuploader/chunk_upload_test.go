package main

import (
	"bytes"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func callChunk(t *testing.T, handler http.HandlerFunc, path string, body []byte) *httptest.ResponseRecorder {
	t.Helper()
	rec := httptest.NewRecorder()
	handler(rec, httptest.NewRequest(http.MethodPost, path, bytes.NewReader(body)))
	return rec
}

func TestChunkUploadBoundaries(t *testing.T) {
	for _, size := range []int{uploadChunkSize + 1, maxUploadSize} {
		t.Run(fmt.Sprint(size), func(t *testing.T) {
			expected := bytes.Repeat([]byte("a"), size)
			var got []byte
			uploads := &chunkUploads{startReupload: func(w http.ResponseWriter, r *http.Request) { got, _ = io.ReadAll(r.Body) }}
			started := callChunk(t, uploads.start, "/start", []byte(fmt.Sprint(size)))
			if started.Code != 200 {
				t.Fatal(started.Code, started.Body)
			}
			id := started.Body.String()
			for offset, i := 0, 0; offset < size; offset, i = offset+uploadChunkSize, i+1 {
				part := callChunk(t, uploads.part, fmt.Sprintf("/part?id=%s&index=%d", id, i), expected[offset:min(offset+uploadChunkSize, size)])
				if part.Code != 200 {
					t.Fatalf("part %d: %d %s", i, part.Code, part.Body)
				}
			}
			committed := callChunk(t, uploads.commit, "/commit?id="+id, nil)
			if committed.Code != 200 || !bytes.Equal(got, expected) {
				t.Fatalf("commit: %d, size %d", committed.Code, len(got))
			}
			if again := callChunk(t, uploads.commit, "/commit?id="+id, nil); again.Code != 404 {
				t.Fatal(again.Code)
			}
		})
	}
}

func TestChunkUploadRejectsInvalidSequencesAndExpires(t *testing.T) {
	called := false
	uploads := &chunkUploads{startReupload: func(http.ResponseWriter, *http.Request) { called = true }}
	if got := callChunk(t, uploads.start, "/start", []byte(fmt.Sprint(maxUploadSize+1))); got.Code != 413 {
		t.Fatal(got.Code)
	}
	start := callChunk(t, uploads.start, "/start", []byte(fmt.Sprint(uploadChunkSize+1)))
	id := start.Body.String()
	if other := callChunk(t, uploads.start, "/start", []byte("1")); other.Code != 503 {
		t.Fatal(other.Code)
	}
	if wrong := callChunk(t, uploads.part, "/part?id=wrong&index=0", []byte("a")); wrong.Code != 404 {
		t.Fatal(wrong.Code)
	}
	if early := callChunk(t, uploads.commit, "/commit?id="+id, nil); early.Code != 409 {
		t.Fatal(early.Code)
	}
	if wrong := callChunk(t, uploads.part, "/part?id="+id+"&index=1", []byte("a")); wrong.Code != 409 {
		t.Fatal(wrong.Code)
	}
	if big := callChunk(t, uploads.part, "/part?id="+id+"&index=0", bytes.Repeat([]byte("a"), uploadChunkSize+1)); big.Code != 413 {
		t.Fatal(big.Code)
	}
	if short := callChunk(t, uploads.part, "/part?id="+id+"&index=0", []byte("a")); short.Code != 409 {
		t.Fatal(short.Code)
	}
	if called {
		t.Fatal("started incomplete upload")
	}
	if abort := callChunk(t, uploads.abort, "/abort?id="+id, nil); abort.Code != 200 {
		t.Fatal(abort.Code)
	}
	start = callChunk(t, uploads.start, "/start", []byte("1"))
	p := uploads.pending
	p.lastActivity = time.Now().Add(-uploadIdleTimeout)
	uploads.expire(p)
	if got := callChunk(t, uploads.part, "/part?id="+start.Body.String()+"&index=0", []byte("a")); got.Code != 404 {
		t.Fatal(got.Code)
	}
	p.timer.Stop()
}

func TestLegacyRequestAndSizeLimit(t *testing.T) {
	router := newRouter(nil)
	for _, tc := range []struct {
		body   string
		status int
	}{
		{`{"assetType":"not-a-type"}`, 404},
		{strings.Repeat(" ", maxUploadSize+1), 413},
	} {
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/reupload", strings.NewReader(tc.body)))
		if rec.Code != tc.status {
			t.Fatalf("status %d, want %d", rec.Code, tc.status)
		}
	}
}
