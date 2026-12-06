package main

import (
	"bytes"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"sync"
	"time"
)

const (
	uploadChunkSize   = 512 * 1024
	maxUploadSize     = 64 * 1024 * 1024
	uploadIdleTimeout = 2 * time.Minute
)

type pendingUpload struct {
	id           string
	size         int
	data         []byte
	next         int
	lastActivity time.Time
	timer        *time.Timer
}

type chunkUploads struct {
	mu            sync.Mutex
	pending       *pendingUpload
	startReupload http.HandlerFunc
}

func (u *chunkUploads) expire(p *pendingUpload) {
	u.mu.Lock()
	defer u.mu.Unlock()
	if u.pending == p && time.Since(p.lastActivity) >= uploadIdleTimeout {
		u.pending = nil
	}
}
func (u *chunkUploads) touch(p *pendingUpload) {
	p.lastActivity = time.Now()
	if p.timer == nil {
		p.timer = time.AfterFunc(uploadIdleTimeout, func() { u.expire(p) })
	} else {
		p.timer.Reset(uploadIdleTimeout)
	}
}
func (u *chunkUploads) clear() {
	if u.pending != nil {
		u.pending.timer.Stop()
		u.pending = nil
	}
}

func (u *chunkUploads) start(w http.ResponseWriter, r *http.Request) {
	data, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 32))
	if err != nil {
		http.Error(w, "invalid upload size", http.StatusBadRequest)
		return
	}
	size, err := strconv.Atoi(string(data))
	if err != nil || size <= 0 || size > maxUploadSize {
		http.Error(w, "upload must be at most 64 MiB", http.StatusRequestEntityTooLarge)
		return
	}
	id := make([]byte, 16)
	if _, err = rand.Read(id); err != nil {
		http.Error(w, "unable to start upload", http.StatusInternalServerError)
		return
	}
	u.mu.Lock()
	defer u.mu.Unlock()
	if u.pending != nil {
		http.Error(w, "upload already in progress", http.StatusServiceUnavailable)
		return
	}
	p := &pendingUpload{id: hex.EncodeToString(id), size: size}
	u.pending = p
	u.touch(p)
	fmt.Fprint(w, p.id)
}

func (u *chunkUploads) part(w http.ResponseWriter, r *http.Request) {
	index, err := strconv.Atoi(r.URL.Query().Get("index"))
	if err != nil {
		http.Error(w, "invalid chunk index", http.StatusBadRequest)
		return
	}
	data, err := io.ReadAll(http.MaxBytesReader(w, r.Body, uploadChunkSize))
	if err != nil {
		http.Error(w, "chunk exceeds 512 KiB", http.StatusRequestEntityTooLarge)
		return
	}
	u.mu.Lock()
	defer u.mu.Unlock()
	p := u.pending
	if p == nil || p.id != r.URL.Query().Get("id") {
		http.Error(w, "upload not found", http.StatusNotFound)
		return
	}
	expected := min(uploadChunkSize, p.size-len(p.data))
	if index != p.next || expected <= 0 || len(data) != expected {
		http.Error(w, "unexpected chunk", http.StatusConflict)
		return
	}
	p.data = append(p.data, data...)
	p.next++
	u.touch(p)
}

func (u *chunkUploads) commit(w http.ResponseWriter, r *http.Request) {
	u.mu.Lock()
	p := u.pending
	if p == nil || p.id != r.URL.Query().Get("id") {
		u.mu.Unlock()
		http.Error(w, "upload not found", http.StatusNotFound)
		return
	}
	if len(p.data) != p.size {
		u.mu.Unlock()
		http.Error(w, "upload incomplete", http.StatusConflict)
		return
	}
	u.clear()
	u.mu.Unlock()
	request := r.Clone(r.Context())
	request.Body = io.NopCloser(bytes.NewReader(p.data))
	request.ContentLength = int64(len(p.data))
	u.startReupload(w, request)
}

func (u *chunkUploads) abort(w http.ResponseWriter, r *http.Request) {
	u.mu.Lock()
	defer u.mu.Unlock()
	if u.pending == nil || u.pending.id != r.URL.Query().Get("id") {
		http.Error(w, "upload not found", http.StatusNotFound)
		return
	}
	u.clear()
}
