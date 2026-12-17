package gamepass

import (
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"
)

type fakeClient struct {
	do    func(*http.Request) (*http.Response, error)
	token string
}

func (c *fakeClient) DoRequest(r *http.Request) (*http.Response, error) { return c.do(r) }
func (c *fakeClient) GetToken() string                                  { return c.token }
func (c *fakeClient) SetToken(token string)                             { c.token = token }
func reply(status int, body string) *http.Response {
	return &http.Response{StatusCode: status, Status: http.StatusText(status), Header: make(http.Header), Body: io.NopCloser(strings.NewReader(body))}
}

func TestReuploadOne(t *testing.T) {
	posts := 0
	c := &fakeClient{}
	c.do = func(r *http.Request) (*http.Response, error) {
		switch {
		case strings.Contains(r.URL.Path, "product-info"):
			return reply(200, `{"TargetId":123,"ProductType":"Game Pass","Name":"VIP","Description":"extra","IconImageAssetId":1}`), nil
		case r.URL.Host == "thumb.test":
			return reply(200, `{"data":[{"targetId":123,"state":"Completed","imageUrl":"https://tr.rbxcdn.com/icon"}]}`), nil
		case r.URL.Host == "tr.rbxcdn.com":
			return reply(200, "PNG content"), nil
		case r.Method == "POST":
			posts++
			if r.URL.Path != "/game-passes/v1/universes/42/game-passes" {
				t.Fatal(r.URL.Path)
			}
			if err := r.ParseMultipartForm(6 << 20); err != nil {
				t.Fatal(err)
			}
			if r.FormValue("name") != "VIP" || r.FormValue("description") != "extra" || r.FormValue("isForSale") != "false" {
				t.Fatal(r.Form)
			}
			file, _, err := r.FormFile("imageFile")
			if err != nil {
				t.Fatal(err)
			}
			data, _ := io.ReadAll(file)
			file.Close()
			if string(data) != "PNG content" {
				t.Fatalf("image: %q", data)
			}
			if posts == 1 {
				response := reply(403, "")
				response.Header.Set("x-csrf-token", "token")
				return response, nil
			}
			if r.Header.Get("x-csrf-token") != "token" {
				t.Fatal("missing refreshed token")
			}
			return reply(200, `{"gamePassId":456}`), nil
		}
		t.Fatalf("unexpected request %s", r.URL)
		return nil, nil
	}
	id, err := reuploadOne(c, "synthetic", "https://api.test", "https://thumb.test", 42, 123)
	if err != nil || id != 456 || posts != 2 {
		t.Fatalf("id %d, posts %d, error %v", id, posts, err)
	}
}

func TestFailureDoesNotRetryAmbiguousCreation(t *testing.T) {
	posts := 0
	c := &fakeClient{do: func(r *http.Request) (*http.Response, error) {
		if r.Method == "GET" {
			return reply(200, `{"TargetId":123,"ProductType":"Game Pass","Name":"VIP"}`), nil
		}
		posts++
		return nil, errors.New("connection lost")
	}}
	id, err := reuploadOne(c, "synthetic", "https://api.test", "https://thumb.test", 42, 123)
	if id != 0 || err == nil || !strings.Contains(err.Error(), "outcome unknown") || posts != 1 {
		t.Fatalf("id %d, posts %d, error %v", id, posts, err)
	}
}

func TestInvalidOrPendingPassDoesNotCreate(t *testing.T) {
	for _, metadata := range []string{`{"TargetId":234,"ProductType":"Game Pass","Name":"VIP"}`, `{"TargetId":123,"ProductType":"Game Pass","Name":"VIP","IconImageAssetId":1}`} {
		c := &fakeClient{do: func(r *http.Request) (*http.Response, error) {
			if r.Method == "POST" {
				t.Fatal("created invalid pass")
			}
			if r.URL.Host == "thumb.test" {
				return reply(200, `{"data":[{"targetId":123,"state":"Pending"}]}`), nil
			}
			return reply(200, metadata), nil
		}}
		if id, err := reuploadOne(c, "synthetic", "https://api.test", "https://thumb.test", 42, 123); id != 0 || err == nil {
			t.Fatalf("id %d, error %v", id, err)
		}
	}
}
