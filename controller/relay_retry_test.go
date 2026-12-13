package controller

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
	"github.com/QuantumNous/new-api/types"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
)

func TestRelayRetryAfterInvalidOverrideOrForwardedStreamError(t *testing.T) {
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	invalid := types.NewErrorWithStatusCode(errors.New("invalid model"), types.ErrorCodeChannelParamOverrideInvalid, http.StatusBadRequest, types.ErrOptionWithSkipRetry())
	assert.False(t, shouldRetry(c, invalid, 2))

	channelErr := types.NewError(errors.New("channel unavailable"), types.ErrorCodeChannelInvalidKey)
	assert.True(t, shouldRetry(c, channelErr, 2))
	common.SetContextKey(c, constant.ContextKeyStreamErrorSent, true)
	assert.False(t, shouldRetry(c, channelErr, 2))
}
