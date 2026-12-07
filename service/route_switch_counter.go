package service

import (
	"context"
	"sync"
	"time"

	"github.com/QuantumNous/new-api/common"
)

// Keep only the newest threshold entries. Extra entries cannot change
// whether the next rolling window reaches the configured threshold.
const claimRouteSwitchWindowScript = `
local ttl = tonumber(ARGV[2])
local threshold = tonumber(ARGV[3])
local t = redis.call('TIME')
local now = tonumber(t[1]) * 1000 + math.floor(tonumber(t[2]) / 1000)
redis.call('ZREMRANGEBYSCORE', KEYS[1], '-inf', now - ttl)
if redis.call('ZADD', KEYS[1], 'NX', now, ARGV[1]) == 0 then return 0 end
redis.call('PEXPIRE', KEYS[1], ttl)
local count = redis.call('ZCARD', KEYS[1])
if count > threshold then
  redis.call('ZREMRANGEBYRANK', KEYS[1], 0, count - threshold - 1)
end
if count < threshold then return 0 end
if not redis.call('SET', KEYS[2], ARGV[1], 'NX', 'PX', ttl) then return 0 end
return count
`

const releaseRouteSwitchWindowScript = `
if redis.call('GET', KEYS[1]) == ARGV[1] then
  return redis.call('DEL', KEYS[1])
end
return 0
`

type routeSwitchSample struct {
	id string
	at time.Time
}

type routeSwitchWindow struct {
	samples    []routeSwitchSample
	expiresAt  time.Time
	claimedBy  string
	claimUntil time.Time
}

var routeSwitchWindows struct {
	sync.Mutex
	windows map[string]*routeSwitchWindow
	cleanAt time.Time
}

func claimRouteSwitchWindow(ctx context.Context, key, requestId string, now time.Time, window time.Duration, threshold int) (int, error) {
	if common.RedisEnabled {
		return common.RDB.Eval(ctx, claimRouteSwitchWindowScript, []string{key, key + ":claim"}, requestId, window.Milliseconds(), threshold).Int()
	}
	routeSwitchWindows.Lock()
	defer routeSwitchWindows.Unlock()
	if routeSwitchWindows.windows == nil {
		routeSwitchWindows.windows = make(map[string]*routeSwitchWindow)
	}
	if !now.Before(routeSwitchWindows.cleanAt) {
		for id, entry := range routeSwitchWindows.windows {
			if !now.Before(entry.expiresAt) {
				delete(routeSwitchWindows.windows, id)
			}
		}
		routeSwitchWindows.cleanAt = now.Add(time.Minute)
	}
	entry := routeSwitchWindows.windows[key]
	if entry == nil {
		entry = &routeSwitchWindow{}
		routeSwitchWindows.windows[key] = entry
	}
	if last := len(entry.samples) - 1; last >= 0 && now.Before(entry.samples[last].at) {
		now = entry.samples[last].at
	}
	cutoff := now.Add(-window)
	first := 0
	for first < len(entry.samples) && !entry.samples[first].at.After(cutoff) {
		first++
	}
	entry.samples = entry.samples[:copy(entry.samples, entry.samples[first:])]
	for _, sample := range entry.samples {
		if sample.id == requestId {
			return 0, nil
		}
	}
	entry.samples = append(entry.samples, routeSwitchSample{id: requestId, at: now})
	entry.expiresAt = now.Add(window)
	count := len(entry.samples)
	if count > threshold {
		entry.samples = entry.samples[:copy(entry.samples, entry.samples[count-threshold:])]
	}
	if count < threshold || now.Before(entry.claimUntil) {
		return 0, nil
	}
	entry.claimedBy = requestId
	entry.claimUntil = now.Add(window)
	return count, nil
}

func releaseRouteSwitchWindow(key, requestId string) error {
	if common.RedisEnabled {
		ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
		defer cancel()
		return common.RDB.Eval(ctx, releaseRouteSwitchWindowScript, []string{key + ":claim"}, requestId).Err()
	}
	routeSwitchWindows.Lock()
	defer routeSwitchWindows.Unlock()
	if entry := routeSwitchWindows.windows[key]; entry != nil && entry.claimedBy == requestId {
		entry.claimUntil = time.Time{}
		entry.claimedBy = ""
	}
	return nil
}
