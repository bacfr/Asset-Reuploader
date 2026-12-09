package taskqueue

import (
	"testing"
	"time"
)

func TestAdaptiveRateCutsOnceForABurstAndRecovers(t *testing.T) {
	const ceiling = 420
	pacer := NewUniformPacer(time.Minute / ceiling)
	rate := NewAdaptiveRate(pacer, ceiling, ceiling)
	now := time.Now()
	rate.rateLimited(now, 3*time.Second)
	rate.rateLimited(now.Add(time.Second), time.Second)
	if !pacer.resume.Equal(now.Add(3 * time.Second)) {
		t.Fatal("cooldown should be the longest deadline, not the sum")
	}
	if rate.rate != 210 || pacer.gap != time.Minute/210 {
		t.Fatalf("rate %d, gap %s", rate.rate, pacer.gap)
	}
	for range 30 {
		rate.success(now.Add(5 * time.Second))
	}
	if rate.rate != 210 {
		t.Fatal("recovered during cooldown")
	}
	for range 20 {
		rate.success(now.Add(10 * time.Second))
	}
	if rate.rate <= 210 || rate.rate >= ceiling {
		t.Fatalf("expected gradual recovery, got %d", rate.rate)
	}
	for range 200 {
		rate.success(now.Add(11 * time.Second))
	}
	if rate.rate != ceiling {
		t.Fatalf("expected recovery capped at %d, got %d", ceiling, rate.rate)
	}
}

func TestAdaptiveRateStartsBelowCeilingAndExtendsCooldown(t *testing.T) {
	pacer := NewUniformPacer(time.Minute / 200)
	rate := NewAdaptiveRate(pacer, 200, 300)
	now := time.Now()
	if rate.rate != 200 || pacer.gap != time.Minute/200 {
		t.Fatal("queue skipped its starting pace")
	}
	for range 20 {
		rate.success(now)
	}
	if rate.rate <= 200 || rate.rate >= 300 {
		t.Fatalf("expected a measured increase, got %d", rate.rate)
	}
	rate.rateLimited(now, time.Second)
	rate.rateLimited(now.Add(time.Second), 8*time.Second)
	if !pacer.resume.Equal(now.Add(9 * time.Second)) {
		t.Fatalf("longer Retry-After was ignored: %s", pacer.resume)
	}
}

func TestCompletedTaskDoesNotHoldWorkerWhileResultWaits(t *testing.T) {
	queue := NewSmoothQueue[int](1, 60000)
	first := queue.QueueTask(func() (int, error) { return 1, nil })
	second := queue.QueueTask(func() (int, error) { return 2, nil })
	select {
	case result := <-second:
		if result.Result != 2 {
			t.Fatalf("got %d", result.Result)
		}
	case <-time.After(time.Second):
		t.Fatal("unread metadata response held a worker")
	}
	if result := <-first; result.Result != 1 {
		t.Fatalf("got %d", result.Result)
	}
}
