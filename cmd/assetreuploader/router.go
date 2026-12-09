package main

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/kartFr/Asset-Reuploader/internal/app/assets"
	"github.com/kartFr/Asset-Reuploader/internal/app/request"
	"github.com/kartFr/Asset-Reuploader/internal/app/response"
	"github.com/kartFr/Asset-Reuploader/internal/color"
	"github.com/kartFr/Asset-Reuploader/internal/files"
	"github.com/kartFr/Asset-Reuploader/internal/roblox"
)

var CompatiblePluginVersion = ""

const resultPageSize = 8000

type handlerFactory func(string, *roblox.Client, *request.RawRequest, *response.Response, func(int, int)) (func() error, error)

type progressStatus struct {
	State      string   `json:"state"`
	AssetType  string   `json:"assetType"`
	Total      int      `json:"total"`
	Processed  int      `json:"processed"`
	Uploaded   int      `json:"uploaded"`
	Batch      int      `json:"batch"`
	BatchCount int      `json:"batchCount"`
	ElapsedMs  int64    `json:"elapsedMs"`
	Events     []string `json:"events"`
}

type uploadRun struct {
	token          string
	cursorMode     bool
	cursor         int
	pageSize       int
	finished       bool
	busy           bool
	failed         bool
	started, ended time.Time
	status         progressStatus
	lastBatchSize  int
}

func (run *uploadRun) event(message string) {
	run.status.Events = append(run.status.Events, message)
	if len(run.status.Events) > 30 {
		run.status.Events = run.status.Events[1:]
	}
}

func getOutputFileName(reuploadType string) string {
	return fmt.Sprintf("Output_%s_%s.json", reuploadType, time.Now().Format("2006-01-02_15-04-05.000000000"))
}

func serve(c *roblox.Client) error {
	fmt.Printf("Upload dashboard: http://localhost:%s/ui\n", port)
	return http.ListenAndServe(net.JoinHostPort("127.0.0.1", port), localOnly(newRouter(c)))
}

// The plugin and dashboard only use localhost. Reject other hostnames and
// browser-initiated cross-origin writes before they reach the companion.
func localOnly(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		host := r.Host
		if name, _, err := net.SplitHostPort(host); err == nil {
			host = name
		}
		switch host {
		case "localhost", "127.0.0.1", "::1", "[::1]":
		default:
			w.WriteHeader(http.StatusForbidden)
			return
		}
		if r.Method == http.MethodPost && (r.Header.Get("Origin") != "" || r.Header.Get("Sec-Fetch-Site") != "") {
			w.WriteHeader(http.StatusForbidden)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func newRouter(c *roblox.Client) http.Handler {
	return newMux(c, assets.NewReuploadHandlerWithType)
}

func newMux(c *roblox.Client, handler handlerFactory) http.Handler {
	var mu sync.Mutex
	run := uploadRun{finished: true, status: progressStatus{State: "idle"}}
	var exportName string
	var history []response.ResponseItem

	resp := response.New(func(item response.ResponseItem) {
		mu.Lock()
		defer mu.Unlock()
		run.status.Uploaded++
		if exportName != "" {
			history = append(history, item)
		}
	})
	mux := http.NewServeMux()
	mux.HandleFunc("GET /ui", dashboardPage)
	mux.HandleFunc("GET /ui/view.css", dashboardAsset("text/css; charset=utf-8", dashboardCSS))
	mux.HandleFunc("GET /ui/view.js", dashboardAsset("text/javascript; charset=utf-8", dashboardJS))
	mux.HandleFunc("GET /status", func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		status := run.status
		if !run.started.IsZero() {
			end := run.ended
			if end.IsZero() {
				end = time.Now()
			}
			status.ElapsedMs = end.Sub(run.started).Milliseconds()
		}
		writeJSON(w, status)
	})
	finish := func() string {
		run.finished = true
		if run.failed {
			return "failed"
		}
		run.status.State = "finished"
		return "done"
	}
	mux.HandleFunc("GET /{$}", func(w http.ResponseWriter, r *http.Request) {
		if strings.Contains(r.Header.Get("Accept"), "text/html") {
			http.Redirect(w, r, "/ui", http.StatusFound)
			return
		}
		if r.Method != http.MethodGet {
			w.WriteHeader(http.StatusMethodNotAllowed)
			return
		}
		mu.Lock()
		defer mu.Unlock()
		if run.cursorMode || run.finished {
			return
		}
		if resp.Len() == 0 && !run.busy {
			finish()
			fmt.Fprint(w, "done") // Legacy plugins recognize only "done".
			return
		}
		if err := resp.EncodeChunk(json.NewEncoder(w), resultPageSize); err != nil {
			color.Error.Println(err)
		}
	})
	mux.HandleFunc("GET /results", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			w.WriteHeader(http.StatusMethodNotAllowed)
			return
		}
		mu.Lock()
		defer mu.Unlock()
		if !run.cursorMode || r.URL.Query().Get("job") != run.token {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		cursor, err := strconv.Atoi(r.URL.Query().Get("cursor"))
		if err != nil || (cursor != run.cursor && cursor != run.cursor+run.pageSize) {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		if cursor != run.cursor {
			resp.Discard(run.pageSize)
			run.cursor, run.pageSize = cursor, 0
		}
		items := resp.PeekChunk(resultPageSize)
		if run.pageSize == 0 {
			run.pageSize = len(items)
		}
		state := ""
		if run.pageSize == 0 && !run.busy {
			state = finish()
		}
		writeJSON(w, struct {
			Items  []response.ResponseItem `json:"items"`
			Cursor int                     `json:"cursor"`
			State  string                  `json:"state"`
		}{items[:run.pageSize], run.cursor + run.pageSize, state})
	})
	startReuploadRequest := func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		// Once work is complete, a fresh request may supersede unread results from
		// a disconnected client. An active job is never replaced.
		if run.busy || (!run.finished && (!run.cursorMode || time.Since(run.ended) < 2*time.Minute)) {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		var req request.RawRequest
		data, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxUploadSize))
		if err != nil {
			w.WriteHeader(http.StatusRequestEntityTooLarge)
			return
		}
		if err = json.Unmarshal(data, &req); err != nil {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		if CompatiblePluginVersion != "" && strings.TrimSpace(req.PluginVersion) != strings.TrimSpace(CompatiblePluginVersion) {
			w.WriteHeader(http.StatusConflict)
			return
		}
		if !assets.DoesModuleExist(req.AssetType) {
			w.WriteHeader(http.StatusNotFound)
			return
		}

		start, err := handler(req.AssetType, c, &req, resp, func(index, size int) {
			mu.Lock()
			defer mu.Unlock()
			run.status.Processed += run.lastBatchSize
			run.status.Batch = index
			run.lastBatchSize = size
			run.event(fmt.Sprintf("Processing batch %d of %d (%d IDs).", index, run.status.BatchCount, size))
		})
		if err != nil {
			color.Error.Println(err)
			w.WriteHeader(http.StatusInternalServerError)
			return
		}
		token := make([]byte, 16)
		if _, err := rand.Read(token); err != nil {
			w.WriteHeader(http.StatusInternalServerError)
			return
		}
		run = uploadRun{
			token: hex.EncodeToString(token), cursorMode: req.ResultCursor, busy: true, started: time.Now(),
			status: progressStatus{State: "uploading", AssetType: req.AssetType, Total: len(req.IDs), BatchCount: (len(req.IDs) + assets.BatchSize - 1) / assets.BatchSize},
		}
		run.event("Request accepted.")
		resp.Clear()
		history, exportName = nil, ""
		if req.ExportJSON {
			exportName = getOutputFileName(req.AssetType)
		}

		go func() {
			err := start()
			mu.Lock()
			defer mu.Unlock()
			if exportName != "" && len(history) > 0 {
				if data, marshalErr := json.Marshal(history); marshalErr == nil {
					if writeErr := files.Write(exportName, string(data)); writeErr != nil {
						color.Error.Println(writeErr)
						run.event("Could not write the JSON export.")
					}
				}
			}
			history = nil
			run.busy, run.ended = false, time.Now()
			if err != nil {
				run.failed = true
				run.status.State = "failed"
				run.event("The upload could not start. See the companion console for details.")
				color.Error.Println("Failed to start reuploading: ", err)
				return
			}
			run.status.Processed = run.status.Total
			run.status.State = "delivering"
			run.event(fmt.Sprintf("Upload finished: %d of %d IDs produced replacements.", run.status.Uploaded, run.status.Total))
		}()

		if req.ResultCursor {
			fmt.Fprint(w, run.token)
			return
		}
		w.WriteHeader(http.StatusOK)
	}
	mux.HandleFunc("POST /reupload", startReuploadRequest)
	uploads := &chunkUploads{startReupload: startReuploadRequest}
	mux.HandleFunc("POST /reupload/chunks/start", uploads.start)
	mux.HandleFunc("POST /reupload/chunks/part", uploads.part)
	mux.HandleFunc("POST /reupload/chunks/commit", uploads.commit)
	mux.HandleFunc("POST /reupload/chunks/abort", uploads.abort)

	return mux
}
