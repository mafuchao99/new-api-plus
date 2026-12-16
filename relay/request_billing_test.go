package relay

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/QuantumNous/new-api/dto"
	relaycommon "github.com/QuantumNous/new-api/relay/common"
	"github.com/QuantumNous/new-api/types"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestWaiveEmptyStreamFailure(t *testing.T) {
	gin.SetMode(gin.TestMode)

	t.Run("disabled channel switch returns nil", func(t *testing.T) {
		rec := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(rec)
		c.Request = httptest.NewRequest(http.MethodPost, "/v1/chat/completions", nil)
		info := &relaycommon.RelayInfo{
			StreamStatus: relaycommon.NewStreamStatus(),
		}
		info.StreamStatus.SetEndReason(relaycommon.StreamEndReasonEOF, nil)
		info.StreamStatus.MarkNoEvent(`{"error":{"message":"upstream overloaded"}}`, 0)
		assert.Nil(t, WaiveEmptyStreamFailure(c, info))
	})

	t.Run("enabled switch surfaces upstream JSON error and allows retry when nothing written after", func(t *testing.T) {
		rec := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(rec)
		c.Request = httptest.NewRequest(http.MethodPost, "/v1/chat/completions", nil)
		info := &relaycommon.RelayInfo{
			ChannelMeta:  &relaycommon.ChannelMeta{ChannelSetting: dto.ChannelSettings{NoChargeEmptyFailure: true}},
			StreamStatus: relaycommon.NewStreamStatus(),
		}
		info.StreamStatus.SetEndReason(relaycommon.StreamEndReasonEOF, nil)
		info.StreamStatus.MarkNoEvent(`{"error":{"message":"upstream overloaded"}}`, 0)

		apiErr := WaiveEmptyStreamFailure(c, info)
		require.NotNil(t, apiErr)
		assert.Equal(t, http.StatusBadGateway, apiErr.StatusCode)
		assert.Equal(t, types.ErrorCodeEmptyResponse, apiErr.GetErrorCode())
		assert.Contains(t, apiErr.Error(), "upstream overloaded")
		assert.False(t, types.IsSkipRetryError(apiErr))
	})

	t.Run("skips retry when handler already wrote to client after no-event end", func(t *testing.T) {
		rec := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(rec)
		c.Request = httptest.NewRequest(http.MethodPost, "/v1/chat/completions", nil)
		info := &relaycommon.RelayInfo{
			ChannelMeta:  &relaycommon.ChannelMeta{ChannelSetting: dto.ChannelSettings{NoChargeEmptyFailure: true}},
			StreamStatus: relaycommon.NewStreamStatus(),
		}
		info.StreamStatus.SetEndReason(relaycommon.StreamEndReasonEOF, nil)
		info.StreamStatus.MarkNoEvent("", 0)
		_, _ = c.Writer.WriteString("data: [DONE]\n\n")

		apiErr := WaiveEmptyStreamFailure(c, info)
		require.NotNil(t, apiErr)
		assert.True(t, types.IsSkipRetryError(apiErr))
	})

	t.Run("client_gone is excluded from empty failure waiver", func(t *testing.T) {
		rec := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(rec)
		c.Request = httptest.NewRequest(http.MethodPost, "/v1/chat/completions", nil)
		info := &relaycommon.RelayInfo{
			ChannelMeta:  &relaycommon.ChannelMeta{ChannelSetting: dto.ChannelSettings{NoChargeEmptyFailure: true}},
			StreamStatus: relaycommon.NewStreamStatus(),
		}
		info.StreamStatus.SetEndReason(relaycommon.StreamEndReasonClientGone, context.Canceled)
		info.StreamStatus.MarkNoEvent("", 0)
		assert.Nil(t, WaiveEmptyStreamFailure(c, info))
	})
}
