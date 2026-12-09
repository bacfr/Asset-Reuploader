package assets

import (
	"slices"

	"github.com/kartFr/Asset-Reuploader/internal/app/context"
	"github.com/kartFr/Asset-Reuploader/internal/app/request"
)

// BatchSize bounds work queued by each asset handler while keeping its API pacing.
const BatchSize = 5000

func runBatches(ctx *context.Context, req *request.Request, upload func(*context.Context, *request.Request), onBatch func(index, size int)) {
	index := 0
	for ids := range slices.Chunk(req.IDs, BatchSize) {
		index++
		batch := *req
		batch.IDs = ids
		onBatch(index, len(ids))
		upload(ctx, &batch)
	}
}
