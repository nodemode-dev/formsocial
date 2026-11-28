package hook

import (
	"sync"
	"time"
)

type limiter struct {
	mu     sync.Mutex
	window int64
	total  int
	counts map[string]int
}

func newLimiter() *limiter { return &limiter{counts: map[string]int{}} }

func (l *limiter) allow(key string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	w := time.Now().Unix() / 60
	if w != l.window {
		l.window, l.total, l.counts = w, 0, map[string]int{}
	}
	if l.total >= globalPerMinute || l.counts[key] >= perHookPerMinute {
		return false
	}
	l.total++
	l.counts[key]++
	return true
}
