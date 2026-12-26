package relay

import (
	"fmt"
	"io"
	"net/http"

	"github.com/QuantumNous/new-api/common"
	appconstant "github.com/QuantumNous/new-api/constant"
	"github.com/QuantumNous/new-api/dto"
	"github.com/QuantumNous/new-api/logger"
	relaychannel "github.com/QuantumNous/new-api/relay/channel"
	relaycommon "github.com/QuantumNous/new-api/relay/common"
	relayconstant "github.com/QuantumNous/new-api/relay/constant"
	"github.com/QuantumNous/new-api/relay/helper"
	"github.com/QuantumNous/new-api/setting/model_setting"
	"github.com/QuantumNous/new-api/types"
	"github.com/gin-gonic/gin"
)

// PrepareResponsesRequest applies model mapping, adaptor conversion, field
// filtering, and param override consistently for HTTP and WebSocket Responses
// requests. The caller must close the returned closer when non-nil.
func PrepareResponsesRequest(c *gin.Context, info *relaycommon.RelayInfo, req *dto.OpenAIResponsesRequest) (relaychannel.Adaptor, io.Reader, io.Closer, *types.NewAPIError) {
	info.InitChannelMeta(c)
	if info.RelayMode == relayconstant.RelayModeResponsesCompact {
		switch info.ApiType {
		case appconstant.APITypeOpenAI, appconstant.APITypeCodex:
		default:
			return nil, nil, nil, types.NewErrorWithStatusCode(
				fmt.Errorf("unsupported endpoint %q for api type %d", "/v1/responses/compact", info.ApiType),
				types.ErrorCodeInvalidRequest,
				http.StatusBadRequest,
				types.ErrOptionWithSkipRetry(),
			)
		}
	}

	passThrough := model_setting.GetGlobalSettings().PassThroughRequestEnabled || info.ChannelSetting.PassThroughBodyEnabled
	if passThrough {
		if req == nil {
			return nil, nil, nil, types.NewError(fmt.Errorf("failed to copy responses request: copy source cannot be nil"), types.ErrorCodeInvalidRequest, types.ErrOptionWithSkipRetry())
		}
		if err := helper.ModelMappedHelper(c, info, nil); err != nil {
			return nil, nil, nil, types.NewError(err, types.ErrorCodeChannelModelMappedError, types.ErrOptionWithSkipRetry())
		}
		adaptor := GetAdaptor(info.ApiType)
		if adaptor == nil {
			return nil, nil, nil, types.NewError(fmt.Errorf("invalid api type: %d", info.ApiType), types.ErrorCodeInvalidApiType, types.ErrOptionWithSkipRetry())
		}
		adaptor.Init(info)

		storage, err := common.GetBodyStorage(c)
		if err != nil {
			return nil, nil, nil, types.NewError(err, types.ErrorCodeReadRequestBodyFailed, types.ErrOptionWithSkipRetry())
		}
		if info.RelayMode == relayconstant.RelayModeResponses {
			jsonData, err := storage.Bytes()
			if err != nil {
				return nil, nil, nil, types.NewError(err, types.ErrorCodeReadRequestBodyFailed, types.ErrOptionWithSkipRetry())
			}
			filteredJSONData, changed, err := dto.RemoveImageGenerationToolFromResponsesJSON(jsonData)
			if err != nil {
				return nil, nil, nil, types.NewError(err, types.ErrorCodeConvertRequestFailed, types.ErrOptionWithSkipRetry())
			}
			if changed {
				body, size, closer, err := relaycommon.NewOutboundJSONBody(filteredJSONData)
				if err != nil {
					return nil, nil, nil, types.NewError(err, types.ErrorCodeConvertRequestFailed, types.ErrOptionWithSkipRetry())
				}
				info.UpstreamRequestBodySize = size
				return adaptor, body, closer, nil
			}
		}
		info.UpstreamRequestBodySize = storage.Size()
		return adaptor, common.ReaderOnly(storage), io.NopCloser(nil), nil
	}

	request, err := common.DeepCopy(req)
	if err != nil {
		return nil, nil, nil, types.NewError(fmt.Errorf("failed to copy responses request: %w", err), types.ErrorCodeInvalidRequest, types.ErrOptionWithSkipRetry())
	}

	if err := helper.ModelMappedHelper(c, info, request); err != nil {
		return nil, nil, nil, types.NewError(err, types.ErrorCodeChannelModelMappedError, types.ErrOptionWithSkipRetry())
	}

	adaptor := GetAdaptor(info.ApiType)
	if adaptor == nil {
		return nil, nil, nil, types.NewError(fmt.Errorf("invalid api type: %d", info.ApiType), types.ErrorCodeInvalidApiType, types.ErrOptionWithSkipRetry())
	}
	adaptor.Init(info)

	convertedRequest, err := adaptor.ConvertOpenAIResponsesRequest(c, info, *request)
	if err != nil {
		return nil, nil, nil, types.NewError(err, types.ErrorCodeConvertRequestFailed, types.ErrOptionWithSkipRetry())
	}
	relaycommon.AppendRequestConversionFromRequest(info, convertedRequest)
	convertedRequest, strippedDisabled := stripDisabledResponsesStructFields(convertedRequest, info.ChannelOtherSettings)
	jsonData, err := common.Marshal(convertedRequest)
	if err != nil {
		return nil, nil, nil, types.NewError(err, types.ErrorCodeConvertRequestFailed, types.ErrOptionWithSkipRetry())
	}

	// remove disabled fields for OpenAI Responses API when conversion produced another shape
	if !strippedDisabled {
		jsonData, err = relaycommon.RemoveDisabledFields(jsonData, info.ChannelOtherSettings, info.ChannelSetting.PassThroughBodyEnabled)
		if err != nil {
			return nil, nil, nil, types.NewError(err, types.ErrorCodeConvertRequestFailed, types.ErrOptionWithSkipRetry())
		}
	}

	// apply param override
	if len(info.ParamOverride) > 0 {
		jsonData, err = relaycommon.ApplyParamOverrideWithRelayInfo(jsonData, info)
		if err != nil {
			return nil, nil, nil, newAPIErrorFromParamOverride(err)
		}
		var overrideErr *types.NewAPIError
		jsonData, overrideErr = finalizeGPT6ResponsesJSONAfterOverride(jsonData, info)
		if overrideErr != nil {
			return nil, nil, nil, overrideErr
		}
	}

	logger.LogDebug(c, "requestBody: %s", jsonData)
	body, size, closer, err := relaycommon.NewOutboundJSONBody(jsonData)
	if err != nil {
		return nil, nil, nil, types.NewError(err, types.ErrorCodeConvertRequestFailed, types.ErrOptionWithSkipRetry())
	}
	info.UpstreamRequestBodySize = size
	return adaptor, body, closer, nil
}

// stripDisabledResponsesStructFields applies RemoveDisabledFields directly to
// OpenAIResponsesRequest structs prior to marshaling so multi-megabyte payloads
// avoid a redundant full JSON decode+encode round-trip.
func stripDisabledResponsesStructFields(converted any, settings dto.ChannelOtherSettings) (any, bool) {
	switch req := converted.(type) {
	case dto.OpenAIResponsesRequest:
		applyDisabledResponsesFieldMask(&req, settings)
		return req, true
	case *dto.OpenAIResponsesRequest:
		if req == nil {
			return converted, false
		}
		cloned := *req
		applyDisabledResponsesFieldMask(&cloned, settings)
		return &cloned, true
	default:
		return converted, false
	}
}

func applyDisabledResponsesFieldMask(req *dto.OpenAIResponsesRequest, settings dto.ChannelOtherSettings) {
	hasDisabled := (!settings.AllowServiceTier && req.ServiceTier != "") ||
		(settings.DisableStore && len(req.Store) > 0) ||
		(!settings.AllowSafetyIdentifier && len(req.SafetyIdentifier) > 0) ||
		(!settings.AllowIncludeObfuscation && req.StreamOptions != nil && req.StreamOptions.IncludeObfuscation)
	if !hasDisabled {
		return
	}
	if !settings.AllowServiceTier {
		req.ServiceTier = ""
	}
	if settings.DisableStore {
		req.Store = nil
	}
	if !settings.AllowSafetyIdentifier {
		req.SafetyIdentifier = nil
	}
	if !settings.AllowIncludeObfuscation && req.StreamOptions != nil {
		if !req.StreamOptions.IncludeUsage {
			req.StreamOptions = nil
		} else if req.StreamOptions.IncludeObfuscation {
			so := *req.StreamOptions
			so.IncludeObfuscation = false
			req.StreamOptions = &so
		}
	}
}
