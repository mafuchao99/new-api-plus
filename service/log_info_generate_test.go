package service

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/dto"
	relaycommon "github.com/QuantumNous/new-api/relay/common"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestGenerateTextOtherInfoRecordsRequestBodyBytes(t *testing.T) {
	gin.SetMode(gin.TestMode)

	payload := bytes.Repeat([]byte("x"), 2048)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodPost, "/v1/responses", bytes.NewReader(payload))
	defer common.CleanupBodyStorage(c)

	_, err := common.GetBodyStorage(c)
	require.NoError(t, err)

	info := relaycommon.GenRelayInfoResponses(c, &dto.OpenAIResponsesRequest{Model: "gpt-6.3-astra"})
	info.ChannelMeta = &relaycommon.ChannelMeta{}
	assert.Equal(t, int64(2048), info.RequestBodyBytes)

	// Even after BodyStorage is cleaned up, RelayInfo retains RequestBodyBytes.
	common.CleanupBodyStorage(c)
	other := GenerateTextOtherInfo(c, info, 1, 1, 1, 0, 0, 0, 1)
	assert.Equal(t, int64(2048), other["request_body_bytes"])
}

func TestGenerateTextOtherInfoOmitsZeroRequestBodyBytes(t *testing.T) {
	gin.SetMode(gin.TestMode)

	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodGet, "/v1/models", nil)

	info := &relaycommon.RelayInfo{ChannelMeta: &relaycommon.ChannelMeta{}}
	other := GenerateTextOtherInfo(c, info, 1, 1, 1, 0, 0, 0, 1)
	_, exists := other["request_body_bytes"]
	assert.False(t, exists)
}
