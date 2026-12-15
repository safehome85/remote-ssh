package hub

import (
	"sync"
	"time"
)

type ipFailState struct {
	failures    []time.Time
	bannedUntil time.Time
}

// RateLimiter tracks failed authentication attempts per IP (including CF-Connecting-IP).
type RateLimiter struct {
	mu          sync.Mutex
	entries     map[string]*ipFailState
	maxRetries  int
	window      time.Duration
	banDuration time.Duration
}

// NewRateLimiter creates an application-level IP rate limiter.
func NewRateLimiter(maxRetries int, window, banDuration time.Duration) *RateLimiter {
	return &RateLimiter{
		entries:     make(map[string]*ipFailState),
		maxRetries:  maxRetries,
		window:      window,
		banDuration: banDuration,
	}
}

// IsBanned returns true if the IP is currently banned.
func (rl *RateLimiter) IsBanned(ip string) bool {
	rl.mu.Lock()
	defer rl.mu.Unlock()
	st, ok := rl.entries[ip]
	if !ok {
		return false
	}
	if time.Now().Before(st.bannedUntil) {
		return true
	}
	if !st.bannedUntil.IsZero() && time.Now().After(st.bannedUntil) {
		delete(rl.entries, ip)
	}
	return false
}

// RecordFailure records an auth failure and returns true if this attempt triggered a ban.
func (rl *RateLimiter) RecordFailure(ip string) bool {
	rl.mu.Lock()
	defer rl.mu.Unlock()

	now := time.Now()
	st, ok := rl.entries[ip]
	if !ok {
		st = &ipFailState{}
		rl.entries[ip] = st
	}

	cutoff := now.Add(-rl.window)
	kept := st.failures[:0]
	for _, ts := range st.failures {
		if ts.After(cutoff) {
			kept = append(kept, ts)
		}
	}
	kept = append(kept, now)
	st.failures = kept

	if len(st.failures) >= rl.maxRetries {
		st.bannedUntil = now.Add(rl.banDuration)
		st.failures = nil
		return true
	}
	return false
}

// Reset clears failure history for an IP after successful auth.
func (rl *RateLimiter) Reset(ip string) {
	rl.mu.Lock()
	defer rl.mu.Unlock()
	delete(rl.entries, ip)
}
