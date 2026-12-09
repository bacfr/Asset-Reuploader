package context

import (
	"github.com/kartFr/Asset-Reuploader/internal/app/response"
	"github.com/kartFr/Asset-Reuploader/internal/roblox"
	"github.com/kartFr/Asset-Reuploader/internal/roblox/develop"
	"github.com/kartFr/Asset-Reuploader/internal/taskqueue"
)

type Context struct {
	Client             *roblox.Client
	Logger             *logger
	PauseController    *pauseController
	Response           *response.Response
	Animations         AnimationUploads
	AnimationQueue     *taskqueue.SmoothQueue[int64]
	AnimationRate      *taskqueue.AdaptiveRate
	AnimationInfoQueue *taskqueue.SmoothQueue[develop.GetAssetsInfoResponse]
	AnimationInfoRate  *taskqueue.AdaptiveRate
}

func New(c *roblox.Client, resp *response.Response) *Context {
	return &Context{
		Client:          c,
		Logger:          newLogger(),
		PauseController: newPauseController(),
		Response:        resp,
	}
}
