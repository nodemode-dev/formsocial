package elevenlabs

import (
	"context"
	"sync"
)

type kind int

const (
	kindSpeech kind = iota
	kindMusic
	kindSFX
	kindCount
)

type gate struct {
	limit  int
	inUse  int
	notify chan struct{}
}

type limiter struct {
	mu    sync.Mutex
	gates [kindCount]*gate
}

func newLimiter() *limiter {
	l := &limiter{}
	for i := range l.gates {
		l.gates[i] = &gate{limit: 1, notify: make(chan struct{})}
	}
	return l
}

func (l *limiter) resize(k kind, n int) {
	if n < 1 {
		n = 1
	}
	l.mu.Lock()
	g := l.gates[k]
	g.limit = n
	l.wake(g)
	l.mu.Unlock()
}

func (l *limiter) wake(g *gate) {
	close(g.notify)
	g.notify = make(chan struct{})
}

func (l *limiter) acquire(ctx context.Context, k kind) (func(), error) {
	for {
		l.mu.Lock()
		g := l.gates[k]
		if g.inUse < g.limit {
			g.inUse++
			l.mu.Unlock()
			var once sync.Once
			return func() {
				once.Do(func() {
					l.mu.Lock()
					g.inUse--
					l.wake(g)
					l.mu.Unlock()
				})
			}, nil
		}
		ch := g.notify
		l.mu.Unlock()
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-ch:
		}
	}
}

func (l *limiter) sizes() (speech, music, sfx int) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.gates[kindSpeech].limit, l.gates[kindMusic].limit, l.gates[kindSFX].limit
}
