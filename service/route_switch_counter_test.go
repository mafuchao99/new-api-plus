package service

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestRouteSwitchWindowDropsOldRequestsAndRetriesAFailedClaim(t *testing.T) {
	ctx := context.Background()
	now := time.Unix(4000, 0)
	key := t.Name()
	window := time.Minute
	claim := func(requestId string, offset time.Duration) int {
		t.Helper()
		count, err := claimRouteSwitchWindow(ctx, key, requestId, now.Add(offset), window, 2)
		require.NoError(t, err)
		return count
	}
	assert.Zero(t, claim("expired", 0))
	assert.Zero(t, claim("first", window))
	assert.Equal(t, 2, claim("second", window+time.Second))
	assert.Zero(t, claim("third", window+2*time.Second))
	require.NoError(t, releaseRouteSwitchWindow(key, "second"))
	assert.GreaterOrEqual(t, claim("fourth", window+3*time.Second), 2)
}
