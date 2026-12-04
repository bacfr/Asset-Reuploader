package publish

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/kartFr/Asset-Reuploader/internal/roblox"
)

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }
func testResponse(code int, body string) *http.Response {
	return &http.Response{StatusCode: code, Status: http.StatusText(code), Header: make(http.Header), Body: io.NopCloser(strings.NewReader(body))}
}

func TestAudioRetriesPreserveDataAndName(t *testing.T) {
	original := http.DefaultTransport
	defer func() { http.DefaultTransport = original }()
	attempts := 0
	http.DefaultTransport = roundTripFunc(func(r *http.Request) (*http.Response, error) {
		if r.URL.Host == "users.roblox.com" {
			return testResponse(200, `{"id":1}`), nil
		}
		attempts++
		var req uploadAudioRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			t.Fatal(err)
		}
		if req.File != base64.StdEncoding.EncodeToString([]byte("audio payload")) || req.EstimatedFileSize != 13 {
			t.Fatalf("invalid audio payload: %+v", req)
		}
		if attempts == 1 {
			return testResponse(403, `{}`), nil
		}
		if attempts == 2 {
			return testResponse(400, `{"errors":[{"message":"Audio name or description is moderated."}]}`), nil
		}
		if req.Name != "[Censored]" {
			t.Fatalf("name = %q", req.Name)
		}
		return testResponse(200, `{"id":42}`), nil
	})
	c, err := roblox.NewClient("WARNING:-DO-NOT-SHARE-THIS.--Sharing-this-will-allow-someone-to-log-in-as-you-and-to-steal-your-ROBUX-and-items.")
	if err != nil {
		t.Fatal(err)
	}
	data := bytes.NewBufferString("audio payload")
	handler, err := NewUploadAudioHandler(c, "name", data)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = handler(); err != UploadAudioErrors.ErrTokenInvalid {
		t.Fatalf("first attempt: %v", err)
	}
	if _, err = handler(); err != UploadAudioErrors.ErrModerated {
		t.Fatalf("second attempt: %v", err)
	}
	result, err := handler()
	if err != nil || result.ID != 42 {
		t.Fatalf("third attempt: %v, %v", result, err)
	}
	if data.String() != "audio payload" {
		t.Fatal("input was consumed")
	}
}
