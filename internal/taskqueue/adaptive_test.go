package taskqueue

import (
	"testing"
	"time"
)

func TestAdaptiveRateCutsOnceForABurstAndRecovers(t *testing.T) {
	const ceiling = 420
	pacer := NewUniformPacer(time.Minute / ceiling)
	rate := NewAdaptiveRate(pacer, ceiling)
	now := time.Now()
	rate.rateLimited(now)
	rate.rateLimited(now.Add(time.Second))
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
