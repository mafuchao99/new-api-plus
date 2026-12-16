package service

import (
	"errors"
	"net/http"
	"testing"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/setting/operation_setting"
	"github.com/QuantumNous/new-api/types"
	"github.com/stretchr/testify/assert"
)

func TestShouldDisableChannelSkipsLocalErrors(t *testing.T) {
	prevEnabled := common.AutomaticDisableChannelEnabled
	prevKeywords := operation_setting.AutomaticDisableKeywords
	prevStatusCodes := operation_setting.AutomaticDisableStatusCodeRanges
	common.AutomaticDisableChannelEnabled = true
	operation_setting.AutomaticDisableKeywords = []string{"permission denied", "invalid api key"}
	operation_setting.AutomaticDisableStatusCodeRanges = []operation_setting.StatusCodeRange{{Start: http.StatusUnauthorized, End: http.StatusUnauthorized}}
	t.Cleanup(func() {
		common.AutomaticDisableChannelEnabled = prevEnabled
		operation_setting.AutomaticDisableKeywords = prevKeywords
		operation_setting.AutomaticDisableStatusCodeRanges = prevStatusCodes
	})

	upstreamKeyErr := types.NewOpenAIError(errors.New("invalid api key"), types.ErrorCodeBadResponseStatusCode, http.StatusUnauthorized)

	for _, tc := range []struct {
		name        string
		err         *types.NewAPIError
		wantSource  string
		wantDisable bool
	}{
		{
			name:        "channel error disables channel",
			err:         types.NewError(errors.New("bad override config"), types.ErrorCodeChannelParamOverrideInvalid, types.ErrOptionWithSkipRetry()),
			wantSource:  "channel",
			wantDisable: true,
		},
		{
			name:        "upstream 401 disables channel",
			err:         upstreamKeyErr,
			wantSource:  "upstream",
			wantDisable: true,
		},
		{
			name:        "adaptor bad response status code disables channel",
			err:         types.NewErrorWithStatusCode(errors.New("unauthorized"), types.ErrorCodeBadResponseStatusCode, http.StatusUnauthorized),
			wantSource:  "upstream",
			wantDisable: true,
		},
		{
			name:        "local 401 from request conversion does not disable channel",
			err:         types.NewErrorWithStatusCode(errors.New("bad image"), types.ErrorCodeConvertRequestFailed, http.StatusUnauthorized),
			wantSource:  "local",
			wantDisable: false,
		},
		{
			name:        "local error carrying disable keyword from client input does not disable channel",
			err:         types.NewError(errors.New("fetch https://x.invalid/Permission denied failed"), types.ErrorCodeConvertRequestFailed),
			wantSource:  "local",
			wantDisable: false,
		},
		{
			name:        "override condition type mismatch does not disable channel",
			err:         types.NewErrorWithStatusCode(errors.New("comparison failed for path temperature"), types.ErrorCodeInvalidRequest, http.StatusBadRequest, types.ErrOptionWithSkipRetry()),
			wantSource:  "local",
			wantDisable: false,
		},
		{
			name:        "local wrapper around upstream error keeps upstream classification",
			err:         types.NewErrorWithStatusCode(upstreamKeyErr, types.ErrorCodeInvalidRequest, http.StatusUnauthorized),
			wantSource:  "upstream",
			wantDisable: true,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			assert.Equal(t, tc.wantSource, RelayErrorSource(tc.err))
			assert.Equal(t, tc.wantDisable, ShouldDisableChannel(tc.err))
		})
	}
}
