package main

import (
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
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

func getOutputFileName(reuploadType string) string {
	t := time.Now()
	return fmt.Sprintf("Output_%s_%s.json", reuploadType, t.Format("2006-01-02_15-04-05"))
}

func serve(c *roblox.Client) error {
	return http.ListenAndServe(":"+port, newRouter(c))
}

func newRouter(c *roblox.Client) http.Handler {
	var stateMu sync.Mutex
	var exportedJSONName string
	var exportJSON bool
	var busy bool
	finished := true

	respHistory := make([]response.ResponseItem, 0)
	resp := response.New(func(i response.ResponseItem) {
		stateMu.Lock()
		defer stateMu.Unlock()
		if exportJSON {
			respHistory = append(respHistory, i)

			j, err := json.Marshal(respHistory)
			if err != nil {
				log.Fatal(err)
			}

			if err := files.Write(exportedJSONName, string(j)); err != nil {
				log.Fatal(err)
			}
		}
	})

	mux := http.NewServeMux()
	mux.HandleFunc("GET /", func(w http.ResponseWriter, r *http.Request) {
		stateMu.Lock()
		defer stateMu.Unlock()
		w.WriteHeader(http.StatusOK)
		if resp.Len() == 0 && !busy {
			if !finished {
				finished = true
				busy = false
				exportJSON = false

				resp.Clear()
				respHistory = make([]response.ResponseItem, 0)

				fmt.Fprint(w, "done")
				fmt.Println("Finished reuploading. (you can rerun without restarting)")
			}

			return
		}

		// Even with two full-width int64 values per item, 8000 results fit
		// comfortably within a 512 KiB response.
		if err := resp.EncodeChunk(json.NewEncoder(w), 8000); err != nil {
			color.Error.Println(err)
		}
	})

	startReuploadRequest := func(w http.ResponseWriter, r *http.Request) {
		stateMu.Lock()
		defer stateMu.Unlock()
		if busy || !finished {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}

		var req request.RawRequest
		data, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxUploadSize))
		if err != nil {
			w.WriteHeader(http.StatusRequestEntityTooLarge)
			return
		}
		if err := json.Unmarshal(data, &req); err != nil {
			color.Error.Println(err)
			w.WriteHeader(http.StatusInternalServerError)
			return
		}

		if CompatiblePluginVersion != "" && strings.TrimSpace(req.PluginVersion) != strings.TrimSpace(CompatiblePluginVersion) {
			w.WriteHeader(http.StatusConflict)
			return
		}

		if exists := assets.DoesModuleExist(req.AssetType); !exists {
			w.WriteHeader(http.StatusNotFound)
			return
		}

		startReupload, err := assets.NewReuploadHandlerWithType(req.AssetType, c, &req, resp)
		if err != nil {
			color.Error.Println(err)
			w.WriteHeader(http.StatusInternalServerError)
			return
		}

		if exportJSON = req.ExportJSON; exportJSON {
			exportedJSONName = getOutputFileName(req.AssetType)
		}

		busy = true
		finished = false

		go func() {
			start := time.Now()
			err := startReupload()
			stateMu.Lock()
			defer stateMu.Unlock()
			busy = false
			if err != nil {
				color.Error.Println("Failed to start reuploading: ", err)
				return
			}

			duration := time.Since(start)
			fmt.Printf("Reuploading took %d hours, %d minutes, and %d seconds\n", int(duration.Hours()), int(duration.Minutes())%60, int(duration.Seconds())%60)
			fmt.Println("Waiting for client to finish changing ids...")
		}()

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
