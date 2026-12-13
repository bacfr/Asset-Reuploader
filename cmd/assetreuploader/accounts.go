package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	"github.com/kartFr/Asset-Reuploader/internal/app/config"
	"github.com/kartFr/Asset-Reuploader/internal/console"
	"github.com/kartFr/Asset-Reuploader/internal/files"
	"github.com/kartFr/Asset-Reuploader/internal/roblox"
)

const accountDir = "accounts"

var profileName = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]{0,31}$`)

type accountCredentials struct {
	UserID int64  `json:"userId"`
	Cookie string `json:"cookie"`
	APIKey string `json:"apiKey"`
}

type accountStore string

func (s accountStore) path(name string) (string, error) {
	if !profileName.MatchString(name) {
		return "", errors.New("use a name with 1–32 lowercase letters, digits, hyphens or underscores")
	}
	return filepath.Join(string(s), "profile-"+name+".json"), nil
}

func (s accountStore) names() ([]string, error) {
	items, err := os.ReadDir(string(s))
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var names []string
	for _, item := range items {
		name := strings.TrimSuffix(strings.TrimPrefix(item.Name(), "profile-"), ".json")
		if item.Type().IsRegular() && item.Name() == "profile-"+name+".json" && profileName.MatchString(name) {
			names = append(names, name)
		}
	}
	return names, nil
}

func (s accountStore) load(name string) (accountCredentials, error) {
	path, err := s.path(name)
	if err != nil {
		return accountCredentials{}, err
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return accountCredentials{}, err
	}
	var creds accountCredentials
	if err := json.Unmarshal(data, &creds); err != nil || creds.UserID <= 0 || creds.Cookie == "" || creds.APIKey == "" {
		return accountCredentials{}, fmt.Errorf("profile %q has invalid credentials", name)
	}
	return creds, nil
}

func (s accountStore) save(name string, creds accountCredentials) error {
	path, err := s.path(name)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(string(s), 0700); err != nil {
		return err
	}
	data, err := json.Marshal(creds)
	if err != nil {
		return err
	}
	return files.WritePrivate(path, data)
}

// chooseAccount selects one credential pair before any upload can start.
func chooseAccount(store accountStore) (*roblox.Client, string, error) {
	for {
		names, err := store.names()
		if err != nil {
			return nil, "", err
		}
		fmt.Println("Choose a Roblox account:")
		fmt.Println("  1. Default (existing cookie and API key files)")
		for i, name := range names {
			fmt.Printf("  %d. %s\n", i+2, name)
		}
		fmt.Println("  N. Add account")
		fmt.Println("  Q. Quit")
		choice, err := console.Input("Account [1]: ")
		if err != nil {
			return nil, "", err
		}
		switch strings.ToLower(choice) {
		case "", "1":
			client, err := openDefaultAccount()
			return client, "Default", err
		case "q":
			return nil, "", nil
		case "n":
			name, err := console.Input("New profile name: ")
			if err != nil {
				return nil, "", err
			}
			name = strings.ToLower(name)
			if _, err := store.path(name); err != nil {
				fmt.Println(err)
				continue
			}
			if _, err := store.load(name); !errors.Is(err, os.ErrNotExist) {
				fmt.Println("That profile name is already in use or unavailable.")
				continue
			}
			client, err := openSavedAccount(store, name, accountCredentials{})
			return client, name, err
		default:
			index, err := strconv.Atoi(choice)
			if err != nil || index < 2 || index-2 >= len(names) {
				fmt.Println("Choose a number from the menu.")
				continue
			}
			name := names[index-2]
			creds, err := store.load(name)
			if err != nil {
				return nil, "", err
			}
			client, err := openSavedAccount(store, name, creds)
			return client, name, err
		}
	}
}

func openDefaultAccount() (*roblox.Client, error) {
	cookiePath, keyPath := config.Get("cookie_file"), config.Get("api_key_file")
	data, err := os.ReadFile(cookiePath)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return nil, err
	}
	cookie, legacyKey := parseCookieFile(string(data))
	keyData, err := os.ReadFile(keyPath)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return nil, err
	}
	apiKey := strings.TrimSpace(string(keyData))
	if apiKey == "" {
		apiKey = strings.TrimSpace(config.Get("api_key"))
		if apiKey == "" {
			apiKey = legacyKey
		}
		apiKey, err = readAPIKey(apiKey)
		if err != nil {
			return nil, err
		}
		if err := files.WritePrivate(keyPath, []byte(apiKey+"\n")); err != nil {
			return nil, err
		}
	}
	client, err := authenticateAccount(cookie, 0)
	if err != nil {
		return nil, err
	}
	save := func(token string) error { return files.WritePrivate(cookiePath, []byte(token+"\n")) }
	if err := save(client.Cookie()); err != nil {
		return nil, err
	}
	client.ConfigureSession(apiKey, save)
	return client, nil
}

func openSavedAccount(store accountStore, name string, creds accountCredentials) (*roblox.Client, error) {
	client, err := authenticateAccount(creds.Cookie, creds.UserID)
	if err != nil {
		return nil, err
	}
	apiKey, err := readAPIKey(creds.APIKey)
	if err != nil {
		return nil, err
	}
	userID := client.UserInfo().ID
	save := func(cookie string) error {
		return store.save(name, accountCredentials{UserID: userID, Cookie: cookie, APIKey: apiKey})
	}
	if err := save(client.Cookie()); err != nil {
		return nil, err
	}
	client.ConfigureSession(apiKey, save)
	return client, nil
}

func authenticateAccount(cookie string, userID int64) (*roblox.Client, error) {
	client, err := roblox.NewClientForUser(cookie, userID)
	for err != nil {
		if cookie != "" {
			fmt.Println("Could not sign in:", err)
		}
		cookie, err = console.LongInput("ROBLOSECURITY for the selected account: ")
		if err != nil {
			return nil, err
		}
		err = client.SetCookie(cookie)
	}
	return client, nil
}

func readAPIKey(key string) (string, error) {
	for key == "" {
		fmt.Println("Use an Open Cloud key with Assets write access for this account or its group.")
		value, err := console.SecretInput("API key: ")
		if err != nil {
			return "", err
		}
		key = value
	}
	return key, nil
}

func parseCookieFile(content string) (cookie, apiKey string) {
	for _, line := range strings.Split(content, "\n") {
		line = strings.TrimSpace(line)
		if key, ok := strings.CutPrefix(line, "api-key:"); ok {
			apiKey = strings.TrimSpace(key)
		} else if line != "" {
			cookie = line
		}
	}
	return cookie, apiKey
}
