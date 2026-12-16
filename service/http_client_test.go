package service

import (
	"net/http"
	"testing"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestApplyRelayHTTP2Config(t *testing.T) {
	oldIdle := common.RelayHTTP2PingIdleTimeout
	oldPing := common.RelayHTTP2PingTimeout
	t.Cleanup(func() {
		common.RelayHTTP2PingIdleTimeout = oldIdle
		common.RelayHTTP2PingTimeout = oldPing
	})

	t.Run("disabled when idle timeout is zero", func(t *testing.T) {
		common.RelayHTTP2PingIdleTimeout = 0
		common.RelayHTTP2PingTimeout = 15
		tr := &http.Transport{}
		applyRelayHTTP2Config(tr)
		assert.Nil(t, tr.HTTP2)
	})

	t.Run("applies idle and ping timeouts with bounds", func(t *testing.T) {
		common.RelayHTTP2PingIdleTimeout = 30
		common.RelayHTTP2PingTimeout = 10
		tr := &http.Transport{}
		applyRelayHTTP2Config(tr)
		require.NotNil(t, tr.HTTP2)
		assert.Equal(t, 30*time.Second, tr.HTTP2.SendPingTimeout)
		assert.Equal(t, 10*time.Second, tr.HTTP2.PingTimeout)
	})

	t.Run("clamps negative ping timeout to zero (stdlib default) and upper bounds", func(t *testing.T) {
		common.RelayHTTP2PingIdleTimeout = 200000
		common.RelayHTTP2PingTimeout = -5
		tr := &http.Transport{}
		applyRelayHTTP2Config(tr)
		require.NotNil(t, tr.HTTP2)
		assert.Equal(t, 86400*time.Second, tr.HTTP2.SendPingTimeout)
		assert.Equal(t, time.Duration(0), tr.HTTP2.PingTimeout)
	})
}
