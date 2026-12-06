package clientutils

import (
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/kartFr/Asset-Reuploader/internal/roblox"
)

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

type brokenBody struct{}

func (brokenBody) Read([]byte) (int, error) { return 0, errors.New("truncated") }
func (brokenBody) Close() error             { return nil }
func TestDownloadRetriesReadFailure(t *testing.T) {
	original := http.DefaultTransport
	defer func() { http.DefaultTransport = original }()
	attempts := 0
	http.DefaultTransport = roundTripFunc(func(r *http.Request) (*http.Response, error) {
		if r.URL.Host == "users.roblox.com" {
			return &http.Response{StatusCode: 200, Header: make(http.Header), Body: io.NopCloser(strings.NewReader(`{"id":1}`))}, nil
		}
		attempts++
		if attempts == 1 {
			return &http.Response{StatusCode: 200, Header: make(http.Header), Body: brokenBody{}}, nil
		}
		return &http.Response{StatusCode: 200, Header: make(http.Header), Body: io.NopCloser(strings.NewReader("complete"))}, nil
	})
	c, err := roblox.NewClient("WARNING:-DO-NOT-SHARE-THIS.--Sharing-this-will-allow-someone-to-log-in-as-you-and-to-steal-your-ROBUX-and-items.")
	if err != nil {
		t.Fatal(err)
	}
	body, err := GetRequest(c, "https://example.test/asset")
	if err != nil || body.String() != "complete" || attempts != 2 {
		t.Fatalf("download: %v, %v, attempts %d", body, err, attempts)
	}
}
