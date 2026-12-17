package assetutils

import (
	"errors"
	"iter"
	"net"
	"slices"
	"sync"
	"time"

	"github.com/kartFr/Asset-Reuploader/internal/app/assets/shared/clientutils"
	"github.com/kartFr/Asset-Reuploader/internal/app/config"
	"github.com/kartFr/Asset-Reuploader/internal/app/context"
	"github.com/kartFr/Asset-Reuploader/internal/app/request"
	"github.com/kartFr/Asset-Reuploader/internal/retry"
	"github.com/kartFr/Asset-Reuploader/internal/roblox/develop"
	"github.com/kartFr/Asset-Reuploader/internal/taskqueue"
)

const AssetsInfoChunkSize int = 50

type AssetsInfoResult = taskqueue.TaskResult[develop.GetAssetsInfoResponse]

func GetAssetsInfoInChunks(ctx *context.Context, r *request.Request) iter.Seq2[int, <-chan AssetsInfoResult] {
	queue := taskqueue.New[develop.GetAssetsInfoResponse](time.Minute, 100)

	newAssetsInfoHandler := func(ids []int64) func() (develop.GetAssetsInfoResponse, error) {
		return func() (develop.GetAssetsInfoResponse, error) {
			handler, err := develop.NewAssetsInfoHandler(ctx.Client, ids)
			if err != nil {
				return develop.GetAssetsInfoResponse{}, err
			}

			return retry.Do(
				retry.NewOptions(retry.Tries(3)),
				func(try int) (develop.GetAssetsInfoResponse, error) {
					ctx.PauseController.WaitIfPaused()
					if try > 1 {
						queue.Limiter.Wait()
					}

					assetsInfo, err := handler()
					if err == nil {
						return assetsInfo, nil
					}

					if err == develop.GetAssetsInfoErrors.ErrUnauthorized {
						clientutils.GetNewCookie(ctx, r, "cookie expired")
					} else {
						switch err.(type) {
						case *net.OpError, *net.DNSError:
							queue.Limiter.Decrement()
						}
					}

					return develop.GetAssetsInfoResponse{}, &retry.ContinueRetry{Err: err}
				},
			)
		}
	}

	return lookupChunks(r.IDs, func(ids []int64) <-chan AssetsInfoResult {
		return queue.QueueTask(newAssetsInfoHandler(ids))
	})
}

// GetAnimationInfoInChunks uses one adaptive lookup queue for the run.
func GetAnimationInfoInChunks(ctx *context.Context, r *request.Request, speed config.AnimationSpeed) iter.Seq2[int, <-chan AssetsInfoResult] {
	if ctx.AnimationInfoQueue == nil {
		ctx.AnimationInfoQueue = taskqueue.NewSmoothQueue[develop.GetAssetsInfoResponse](12, speed.InfoStart)
		ctx.AnimationInfoRate = taskqueue.NewAdaptiveRate(ctx.AnimationInfoQueue.Limiter, speed.InfoStart, speed.InfoMax)
	}
	queue, pacing := ctx.AnimationInfoQueue, ctx.AnimationInfoRate

	return lookupChunks(r.IDs, func(ids []int64) <-chan AssetsInfoResult {
		return queue.QueueTask(func() (develop.GetAssetsInfoResponse, error) {
			handler, err := develop.NewAssetsInfoHandler(ctx.Client, ids)
			if err != nil {
				return develop.GetAssetsInfoResponse{}, err
			}
			return retry.Do(retry.NewOptions(retry.Tries(5)), func(attempt int) (develop.GetAssetsInfoResponse, error) {
				ctx.PauseController.WaitIfPaused()
				if attempt > 1 {
					queue.Limiter.Wait()
				}

				result, err := handler()
				if err == nil {
					pacing.Success()
					return result, nil
				}

				var limited *develop.RateLimitError
				if errors.As(err, &limited) {
					delay := limited.RetryAfter
					if delay <= 0 {
						delay = time.Second << min(attempt-1, 3)
					}
					pacing.RateLimited(delay)
				} else if errors.Is(err, develop.GetAssetsInfoErrors.ErrUnauthorized) {
					clientutils.GetNewCookie(ctx, r, "cookie expired")
				}
				return result, &retry.ContinueRetry{Err: err}
			})
		})
	})
}

// Keep only a bounded window of metadata lookups queued, with no barrier
// between groups of IDs. The 50-ID limit is for Roblox's lookup endpoint.
func lookupChunks(ids []int64, enqueue func([]int64) <-chan AssetsInfoResult) iter.Seq2[int, <-chan AssetsInfoResult] {
	return func(yield func(int, <-chan AssetsInfoResult) bool) {
		for chunk := range slices.Chunk(ids, AssetsInfoChunkSize) {
			if !yield(len(chunk), enqueue(chunk)) {
				return
			}
		}
	}
}

// ProcessInfoChunks overlaps lookup and upload with bounded in-flight work.
func ProcessInfoChunks(tasks iter.Seq2[int, <-chan AssetsInfoResult], concurrency int, process func(AssetsInfoResult, int)) {
	var wg sync.WaitGroup
	slots := make(chan struct{}, concurrency)
	for size, result := range tasks {
		slots <- struct{}{}
		wg.Add(1)
		go func() {
			defer wg.Done()
			defer func() { <-slots }()
			process(<-result, size)
		}()
	}
	wg.Wait()
}
