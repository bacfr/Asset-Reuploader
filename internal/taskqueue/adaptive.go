package taskqueue

import (
	"sync"
	"time"
)

// AdaptiveRate slows a queue on provider throttling and recovers gradually to
// the original ceiling. A group of simultaneous 429s counts as one signal.
type AdaptiveRate struct {
	mu        sync.Mutex
	pacer     *UniformPacer
	rate      int
	ceiling   int
	streak    int
	lastLimit time.Time
	lastCut   time.Time
}

func NewAdaptiveRate(pacer *UniformPacer, ceiling int) *AdaptiveRate {
	return &AdaptiveRate{pacer: pacer, rate: ceiling, ceiling: ceiling}
}

func (a *AdaptiveRate) rateLimited(now time.Time) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.lastLimit = now
	a.streak = 0
	if !a.lastCut.IsZero() && now.Sub(a.lastCut) < 3*time.Second {
		return
	}
	a.lastCut = now
	a.rate = max(a.ceiling/8, a.rate/2, 1)
	a.pacer.setGap(time.Minute / time.Duration(a.rate))
}

func (a *AdaptiveRate) success(now time.Time) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.rate == a.ceiling || now.Sub(a.lastLimit) < 8*time.Second {
		return
	}
	a.streak++
	if a.streak >= 20 {
		a.streak = 0
		a.rate = min(a.ceiling, a.rate+max(1, a.rate/8))
		a.pacer.setGap(time.Minute / time.Duration(a.rate))
	}
}

func (a *AdaptiveRate) RateLimited() { a.rateLimited(time.Now()) }
func (a *AdaptiveRate) Success()     { a.success(time.Now()) }
