package roblox

import (
	"errors"
	"net/http"
	"strings"
	"sync"
	"time"
)

const cookieWarning = "WARNING:-DO-NOT-SHARE-THIS.--Sharing-this-will-allow-someone-to-log-in-as-you-and-to-steal-your-ROBUX-and-items."

var (
	ErrNoWarning = errors.New("include the .ROBLOSECURITY warning")
)

type Client struct {
	authMutex      sync.RWMutex
	cookie         string
	userInfo       UserInfo
	expectedUserID int64
	apiKey         string
	persistCookie  func(string) error

	httpClient *http.Client

	token      string
	tokenMutex sync.RWMutex
}

func NewClient(cookie string) (*Client, error) {
	return NewClientForUser(cookie, 0)
}

func NewClientForUser(cookie string, userID int64) (*Client, error) {
	c := &Client{
		expectedUserID: userID,
		httpClient: &http.Client{
			Timeout: 30 * time.Second,
			CheckRedirect: func(next *http.Request, via []*http.Request) error {
				if len(via) >= 10 {
					return errors.New("stopped after 10 redirects")
				}
				first := via[0]
				if (first.Header.Get("x-api-key") != "" || first.Header.Get("Cookie") != "" || first.Header.Get("x-csrf-token") != "") &&
					(first.URL.Scheme != next.URL.Scheme || first.URL.Host != next.URL.Host) {
					return http.ErrUseLastResponse
				}
				return nil
			},
		},
	}

	if err := c.SetCookie(cookie); err != nil {
		return c, err
	}

	return c, nil
}

func (c *Client) SetCookie(cookie string) error {
	cookie = strings.TrimSpace(cookie)

	if !strings.Contains(cookie, cookieWarning) {
		return ErrNoWarning
	}

	userInfo, err := authenticate(c, cookie)
	if err != nil {
		return err
	}

	c.authMutex.Lock()
	defer c.authMutex.Unlock()
	if c.expectedUserID != 0 && userInfo.ID != c.expectedUserID {
		return errors.New("the cookie belongs to a different Roblox account")
	}
	c.expectedUserID = userInfo.ID
	c.userInfo = userInfo
	c.cookie = cookie
	c.SetToken("")
	return nil
}

// ConfigureSession sets the selected profile's key and refresh destination before serving.
func (c *Client) ConfigureSession(apiKey string, persistCookie func(string) error) {
	c.authMutex.Lock()
	defer c.authMutex.Unlock()
	c.apiKey = apiKey
	c.persistCookie = persistCookie
}

func (c *Client) Cookie() string {
	c.authMutex.RLock()
	defer c.authMutex.RUnlock()
	return c.cookie
}

// AttachCookie replaces the session header when a request is retried.
func (c *Client) AttachCookie(req *http.Request) {
	req.Header.Del("Cookie")
	req.AddCookie(&http.Cookie{Name: ".ROBLOSECURITY", Value: c.Cookie()})
}

func (c *Client) UserInfo() UserInfo {
	c.authMutex.RLock()
	defer c.authMutex.RUnlock()
	return c.userInfo
}

func (c *Client) APIKey() string {
	c.authMutex.RLock()
	defer c.authMutex.RUnlock()
	return c.apiKey
}

func (c *Client) SaveCookie() error {
	c.authMutex.RLock()
	save, cookie := c.persistCookie, c.cookie
	c.authMutex.RUnlock()
	if save == nil {
		return nil
	}
	return save(cookie)
}

func (c *Client) GetToken() string {
	c.tokenMutex.RLock()
	defer c.tokenMutex.RUnlock()
	return c.token
}

func (c *Client) SetToken(s string) {
	c.tokenMutex.Lock()
	c.token = s
	c.tokenMutex.Unlock()
}

func (c *Client) DoRequest(req *http.Request) (*http.Response, error) {
	return c.httpClient.Do(req)
}
