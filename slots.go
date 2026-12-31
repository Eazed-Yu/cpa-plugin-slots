package main

import "sync"

// The host invokes after-auth again on serial failover and on duplex turns.
// Count one logical execution until its terminal callback, never elapsed time.
type limiter struct {
	mu                                   sync.Mutex
	limit                                int
	held                                 map[string]string // host execution ID -> credential ID
	used                                 map[string]int
	admitted, skipped, missing, released uint64
	peak                                 int
}

func newLimiter(n int) *limiter {
	return &limiter{limit: n, held: make(map[string]string), used: make(map[string]int)}
}

func (l *limiter) resize(n int) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.limit = n // existing streams drain naturally
}

func (l *limiter) acquire(request, credential string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	if request == "" || credential == "" {
		// Plugin executors without a selected CPA credential are outside this pool.
		l.missing++
		return true
	}
	if l.held[request] == credential {
		return true
	}
	// A new selection supersedes the previous attempt even if it too is full.
	l.drop(request)
	if l.used[credential] >= l.limit {
		l.skipped++
		return false
	}
	l.held[request] = credential
	l.used[credential]++
	l.peak = max(l.peak, l.used[credential])
	l.admitted++
	return true
}

func (l *limiter) drop(request string) {
	credential, ok := l.held[request]
	if !ok {
		return
	}
	delete(l.held, request)
	l.used[credential]--
	if l.used[credential] == 0 {
		delete(l.used, credential)
	}
	l.released++
}

func (l *limiter) release(request string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.drop(request)
}

func (l *limiter) stats() map[string]any {
	l.mu.Lock()
	defer l.mu.Unlock()
	full := 0
	for _, n := range l.used {
		if n >= l.limit {
			full++
		}
	}
	return map[string]any{"limit": l.limit, "in_flight": len(l.held), "active_credentials": len(l.used), "full_credentials": full, "peak_per_credential": l.peak, "admitted": l.admitted, "skipped": l.skipped, "missing_identity": l.missing, "released": l.released}
}
