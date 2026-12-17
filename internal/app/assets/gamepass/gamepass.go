package gamepass

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/kartFr/Asset-Reuploader/internal/app/context"
	"github.com/kartFr/Asset-Reuploader/internal/app/request"
	"github.com/kartFr/Asset-Reuploader/internal/app/response"
	"github.com/kartFr/Asset-Reuploader/internal/roblox"
)

const apiBase = "https://apis.roblox.com"
const thumbsBase = "https://thumbnails.roblox.com"
const maxImageBytes = 5 << 20

type client interface {
	DoRequest(*http.Request) (*http.Response, error)
	GetToken() string
	SetToken(string)
}
type product struct {
	TargetID    int64  `json:"TargetId"`
	ProductType string `json:"ProductType"`
	Name        string `json:"Name"`
	Description string `json:"Description"`
	IconID      int64  `json:"IconImageAssetId"`
}
type thumbnailResponse struct {
	Data []struct {
		TargetID int64  `json:"targetId"`
		State    string `json:"state"`
		ImageURL string `json:"imageUrl"`
	} `json:"data"`
}

func get(c client, address string, target any) error {
	req, err := http.NewRequest(http.MethodGet, address, nil)
	if err != nil {
		return err
	}
	res, err := c.DoRequest(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return fmt.Errorf("GET returned %s", res.Status)
	}
	return json.NewDecoder(io.LimitReader(res.Body, 1<<20)).Decode(target)
}

func create(c client, cookie string, base string, universeID int64, source product, image []byte) (int64, error) {
	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	for _, field := range [][2]string{{"name", source.Name}, {"description", source.Description}, {"isForSale", "false"}} {
		if err := writer.WriteField(field[0], field[1]); err != nil {
			return 0, err
		}
	}
	if len(image) > 0 {
		part, err := writer.CreateFormFile("imageFile", "pass.png")
		if err != nil {
			return 0, err
		}
		if _, err = part.Write(image); err != nil {
			return 0, err
		}
	}
	if err := writer.Close(); err != nil {
		return 0, err
	}
	endpoint := fmt.Sprintf("%s/game-passes/v1/universes/%d/game-passes", base, universeID)
	for attempt := 0; attempt < 2; attempt++ {
		req, err := http.NewRequest(http.MethodPost, endpoint, bytes.NewReader(body.Bytes()))
		if err != nil {
			return 0, err
		}
		req.Header.Set("Content-Type", writer.FormDataContentType())
		req.Header.Set("x-csrf-token", c.GetToken())
		req.AddCookie(&http.Cookie{Name: ".ROBLOSECURITY", Value: cookie})
		res, err := c.DoRequest(req)
		if err != nil {
			return 0, fmt.Errorf("creation outcome unknown; check Creator Hub before retrying: %w", err)
		}
		if res.StatusCode == http.StatusForbidden && attempt == 0 && res.Header.Get("x-csrf-token") != "" {
			c.SetToken(res.Header.Get("x-csrf-token"))
			res.Body.Close()
			continue
		}
		if res.StatusCode >= 500 {
			res.Body.Close()
			return 0, fmt.Errorf("creation returned %s; outcome unknown, check Creator Hub before retrying", res.Status)
		}
		if res.StatusCode != http.StatusOK {
			res.Body.Close()
			return 0, fmt.Errorf("creation returned %s", res.Status)
		}
		var result struct {
			ID int64 `json:"gamePassId"`
		}
		err = json.NewDecoder(io.LimitReader(res.Body, 1<<20)).Decode(&result)
		res.Body.Close()
		if err != nil || result.ID <= 0 {
			return 0, fmt.Errorf("creation response invalid; check Creator Hub before retrying")
		}
		return result.ID, nil
	}
	return 0, fmt.Errorf("creation rejected")
}

func getIcon(c client, thumbBase string, passID int64) ([]byte, error) {
	var thumbs thumbnailResponse
	address := fmt.Sprintf("%s/v1/game-passes?gamePassIds=%d&size=150x150&format=Png&isCircular=false", thumbBase, passID)
	if err := get(c, address, &thumbs); err != nil {
		return nil, err
	}
	if len(thumbs.Data) != 1 || thumbs.Data[0].TargetID != passID || thumbs.Data[0].State != "Completed" {
		return nil, fmt.Errorf("thumbnail is not ready")
	}
	u, err := url.Parse(thumbs.Data[0].ImageURL)
	if err != nil || u.Scheme != "https" || !(u.Hostname() == "rbxcdn.com" || strings.HasSuffix(u.Hostname(), ".rbxcdn.com")) {
		return nil, fmt.Errorf("invalid thumbnail URL")
	}
	req, err := http.NewRequest(http.MethodGet, u.String(), nil)
	if err != nil {
		return nil, err
	}
	res, err := c.DoRequest(req)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("thumbnail returned %s", res.Status)
	}
	data, err := io.ReadAll(io.LimitReader(res.Body, maxImageBytes+1))
	if err != nil {
		return nil, err
	}
	if len(data) == 0 || len(data) > maxImageBytes {
		return nil, fmt.Errorf("invalid thumbnail size")
	}
	return data, nil
}

func reuploadOne(c client, cookie, base, thumbBase string, universeID, oldID int64) (int64, error) {
	var info product
	if err := get(c, fmt.Sprintf("%s/game-passes/v1/game-passes/%d/product-info", base, oldID), &info); err != nil {
		return 0, err
	}
	if info.TargetID != oldID || info.ProductType != "Game Pass" || strings.TrimSpace(info.Name) == "" {
		return 0, fmt.Errorf("invalid game pass details")
	}
	var image []byte
	if info.IconID != 0 {
		var err error
		image, err = getIcon(c, thumbBase, oldID)
		if err != nil {
			return 0, err
		}
	}
	return create(c, cookie, base, universeID, info, image)
}

func Reupload(ctx *context.Context, r *request.Request) {
	seen := make(map[int64]bool)
	ctx.Logger.Println("Creating game passes off sale. Previous purchases are not transferred.")
	for _, id := range r.IDs {
		if id <= 0 || seen[id] {
			ctx.AddProcessed(1)
			continue
		}
		seen[id] = true
		ctx.PauseController.WaitIfPaused()
		newID, err := reuploadOne(ctx.Client, ctx.Client.Cookie(), apiBase, thumbsBase, r.UniverseID, id)
		ctx.AddProcessed(1)
		if err != nil {
			ctx.Logger.Error("Game pass", id, "failed:", err)
			continue
		}
		ctx.Response.AddItem(response.ResponseItem{OldID: id, NewID: newID})
		ctx.Logger.Success("Game pass", id, "created as", newID)
		time.Sleep(250 * time.Millisecond)
	}
}

var _ client = (*roblox.Client)(nil)
