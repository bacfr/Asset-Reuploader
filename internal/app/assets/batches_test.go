package assets

import (
	"testing"

	"github.com/kartFr/Asset-Reuploader/internal/app/context"
	"github.com/kartFr/Asset-Reuploader/internal/app/request"
)

func TestBatchesShareContextAndPreserveOrder(t *testing.T) {
	ids := make([]int64, 2*BatchSize+1)
	for i := range ids {
		ids[i] = int64(i + 1)
	}
	req := &request.Request{IDs: ids, UniverseID: 42, IsGroup: true}
	ctx := &context.Context{}
	processed, announced := 0, 0
	runBatches(ctx, req, func(gotCtx *context.Context, batch *request.Request) {
		if gotCtx != ctx || batch.UniverseID != 42 || !batch.IsGroup {
			t.Fatal("lost destination across batches")
		}
		if len(batch.IDs) > BatchSize || announced != processed/BatchSize+1 {
			t.Fatal("wrong batch size or order")
		}
		for _, id := range batch.IDs {
			processed++
			if id != int64(processed) {
				t.Fatalf("incorrect ID sequence at %d", processed)
			}
		}
	}, func(index, size int) {
		if size != min(BatchSize, len(ids)-processed) {
			t.Fatal("wrong progress size")
		}
		announced = index
	})
	if processed != len(ids) || announced != 3 {
		t.Fatalf("processed %d IDs across %d batches", processed, announced)
	}
}
