package assetutils

import (
	"sync"
	"testing"
	"time"
)

func TestMetadataStreamContinuesPast5000WithEarlierWorkPending(t *testing.T) {
	const concurrency = 3
	ids := make([]int64, 5101)
	for i := range ids {
		ids[i] = int64(i + 1)
	}
	first := make(chan AssetsInfoResult)
	later := make(chan struct{})
	defer close(first)
	var mu sync.Mutex
	var queued, processed, peak int
	tasks := lookupChunks(ids, func(chunk []int64) <-chan AssetsInfoResult {
		mu.Lock()
		queued++
		peak = max(peak, queued-processed)
		mu.Unlock()
		if chunk[0] == 1 {
			return first
		}
		if chunk[0] == 5051 {
			close(later)
		}
		ready := make(chan AssetsInfoResult, 1)
		ready <- AssetsInfoResult{}
		return ready
	})
	done := make(chan struct{})
	total := 0
	go func() {
		ProcessInfoChunks(tasks, concurrency, func(_ AssetsInfoResult, size int) {
			mu.Lock()
			processed++
			total += size
			mu.Unlock()
		})
		close(done)
	}()
	select {
	case <-later:
	case <-time.After(time.Second):
		t.Fatal("processing stalled behind the first lookup")
	}
	first <- AssetsInfoResult{}
	<-done
	if total != len(ids) || peak > concurrency+1 {
		t.Fatalf("processed %d IDs, peak %d buffered lookups", total, peak)
	}
}
