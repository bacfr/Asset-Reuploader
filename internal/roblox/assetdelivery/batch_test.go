package assetdelivery

import (
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/kartFr/Asset-Reuploader/internal/roblox"
)

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }
func response(code int, body string) *http.Response {
	return &http.Response{StatusCode: code, Status: http.StatusText(code), Header: make(http.Header), Body: io.NopCloser(strings.NewReader(body))}
}

func TestBatchRetriesAndRejectsIncompleteResponses(t *testing.T) {
	original := http.DefaultTransport
	defer func() { http.DefaultTransport = original }()
	attempts := 0
	http.DefaultTransport = roundTripFunc(func(r *http.Request) (*http.Response, error) {
		if r.URL.Host == "users.roblox.com" {
			return response(200, `{"id":1}`), nil
		}
		attempts++
		var items []AssetRequestItem
		if err := json.NewDecoder(r.Body).Decode(&items); err != nil || len(items) != 1 || items[0].AssetID != 123 {
			t.Fatalf("invalid request: %v, %v", items, err)
		}
		switch attempts {
		case 1:
			return response(500, "failed"), nil
		case 2:
			return response(200, `[]`), nil
		case 3:
			return response(200, `[null]`), nil
		default:
			return response(200, `[{"locations":[{"location":"test"}]}]`), nil
		}
	})
	c, err := roblox.NewClient("WARNING:-DO-NOT-SHARE-THIS.--Sharing-this-will-allow-someone-to-log-in-as-you-and-to-steal-your-ROBUX-and-items.")
	if err != nil {
		t.Fatal(err)
	}
	handler, err := NewBatchHandler(c, []*AssetRequestItem{{AssetID: 123}})
	if err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 3; i++ {
		if _, err := handler(); err == nil {
			t.Fatal("expected failure")
		}
	}
	locations, err := handler()
	if err != nil || len(locations) != 1 || locations[0].Locations[0].Location != "test" {
		t.Fatalf("last attempt: %v, %v", locations, err)
	}
}
