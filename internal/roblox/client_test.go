package roblox

import (
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"
)

type authTransport func(*http.Request) (*http.Response, error)

func (f authTransport) RoundTrip(req *http.Request) (*http.Response, error) { return f(req) }

func TestCookieRefreshStaysOnSelectedAccount(t *testing.T) {
	c, _ := NewClientForUser("", 1)
	c.httpClient.Transport = authTransport(func(req *http.Request) (*http.Response, error) {
		cookie, err := req.Cookie(".ROBLOSECURITY")
		if err != nil {
			t.Fatal("missing authentication cookie")
		}
		id := 1
		if strings.HasSuffix(cookie.Value, "wrong-account") {
			id = 2
		}
		return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(fmt.Sprintf(`{"id":%d}`, id)))}, nil
	})
	var saved string
	c.ConfigureSession("profile-key", func(cookie string) error {
		saved = cookie
		return nil
	})

	first := cookieWarning + "initial"
	if err := c.SetCookie(first); err != nil {
		t.Fatal(err)
	}
	c.SetToken("old-token")
	if err := c.SetCookie(cookieWarning + "wrong-account"); err == nil {
		t.Fatal("changed accounts during credential refresh")
	}
	if c.Cookie() != first || c.UserInfo().ID != 1 || c.APIKey() != "profile-key" {
		t.Fatal("rejected refresh changed the active profile")
	}
	refreshed := cookieWarning + "refreshed"
	if err := c.SetCookie(refreshed); err != nil {
		t.Fatal(err)
	}
	if err := c.SaveCookie(); err != nil {
		t.Fatal(err)
	}
	if saved != refreshed || c.GetToken() != "" || c.APIKey() != "profile-key" {
		t.Fatal("same-account refresh did not preserve the key and save the new cookie")
	}
}
