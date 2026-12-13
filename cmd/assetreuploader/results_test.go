package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/kartFr/Asset-Reuploader/internal/app/request"
	"github.com/kartFr/Asset-Reuploader/internal/app/response"
	"github.com/kartFr/Asset-Reuploader/internal/roblox"
)

func TestResultPageSurvivesRetryAndBrowserViews(t *testing.T) {
	ready := make(chan struct{})
	resume := make(chan struct{})
	mux := newMux(nil, func(_ string, _ *roblox.Client, _ *request.RawRequest, r *response.Response, onProcessed func(int)) (func() error, error) {
		return func() error {
			onProcessed(1)
			r.AddItem(response.ResponseItem{OldID: 1, NewID: 3})
			close(ready)
			<-resume
			r.AddItem(response.ResponseItem{OldID: 2, NewID: 4})
			return nil
		}, nil
	})
	do := func(method, path, body, accept string) *httptest.ResponseRecorder {
		t.Helper()
		req := httptest.NewRequest(method, path, strings.NewReader(body))
		req.Header.Set("Accept", accept)
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, req)
		return w
	}
	body := fmt.Sprintf(`{"assetType":"Animation","pluginVersion":%q,"ids":[1,2],"resultCursor":true}`, CompatiblePluginVersion)
	job := do("POST", "/reupload", body, "")
	if job.Code != 200 || job.Body.Len() != 32 {
		t.Fatalf("start: %d %q", job.Code, job.Body.String())
	}
	select {
	case <-ready:
	case <-time.After(time.Second):
		t.Fatal("upload did not run")
	}
	if got := do("GET", "/", "", "text/html"); got.Code != 302 || got.Header().Get("Location") != "/ui" {
		close(resume)
		t.Fatal("browser did not receive the dashboard")
	}
	if got := do("GET", "/status", "", ""); got.Code != 200 || (!strings.Contains(got.Body.String(), `"uploaded":1`) || !strings.Contains(got.Body.String(), `"processed":1`)) {
		close(resume)
		t.Fatal(got.Body.String())
	}

	path := "/results?job=" + job.Body.String() + "&cursor="
	first := do("GET", path+"0", "", "")
	close(resume)
	if first.Code != 200 || !strings.Contains(first.Body.String(), `"newId":3`) {
		t.Fatal(first.Body.String())
	}
	if got := do("GET", path+"0", "", ""); got.Body.String() != first.Body.String() {
		t.Fatal("retry changed page", got.Body.String())
	}
	if got := do("GET", path+"2", "", ""); got.Code != 400 {
		t.Fatal("unissued acknowledgement accepted", got.Code)
	}
	for cursor := 1; cursor <= 2; {
		var page struct {
			Cursor int
			State  string
			Items  []response.ResponseItem
		}
		deadline := time.Now().Add(time.Second)
		for {
			got := do("GET", fmt.Sprintf("%s%d", path, cursor), "", "")
			if err := json.Unmarshal(got.Body.Bytes(), &page); err != nil {
				t.Fatal(err)
			}
			if page.Cursor != cursor || page.State != "" {
				break
			}
			if time.Now().After(deadline) {
				t.Fatal("result never arrived")
			}
			time.Sleep(time.Millisecond)
		}
		if cursor == 1 {
			if len(page.Items) != 1 || page.Items[0].NewID != 4 || page.Cursor != 2 {
				t.Fatal(page)
			}
			cursor = page.Cursor
		} else {
			if page.State != "done" || len(page.Items) != 0 {
				t.Fatal(page)
			}
			break
		}
	}
	if got := do("GET", path+"2", "", ""); !strings.Contains(got.Body.String(), `"state":"done"`) {
		t.Fatal("lost terminal state on retry")
	}
}

func TestLocalOnlyRejectsRemoteHostAndBrowserWrites(t *testing.T) {
	h := localOnly(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(204) }))
	for _, tc := range []struct {
		method, host, origin string
		status               int
	}{
		{"GET", "localhost:38073", "", 204},
		{"GET", "other.example:38073", "", 403},
		{"POST", "127.0.0.1:38073", "https://other.example", 403},
		{"POST", "localhost:38073", "", 204},
	} {
		r := httptest.NewRequest(tc.method, "http://"+tc.host+"/", nil)
		r.Header.Set("Origin", tc.origin)
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != tc.status {
			t.Errorf("%+v: got %d", tc, w.Code)
		}
	}
}
