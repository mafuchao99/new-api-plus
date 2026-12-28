package relay

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"reflect"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/QuantumNous/new-api/common"
	appconstant "github.com/QuantumNous/new-api/constant"
	"github.com/QuantumNous/new-api/dto"
	"github.com/QuantumNous/new-api/logger"
	"github.com/QuantumNous/new-api/middleware"
	appmodel "github.com/QuantumNous/new-api/model"
	perfmetrics "github.com/QuantumNous/new-api/pkg/perf_metrics"
	"github.com/QuantumNous/new-api/pkg/wsmanager"
	relaychannel "github.com/QuantumNous/new-api/relay/channel"
	relaycommon "github.com/QuantumNous/new-api/relay/common"
	"github.com/QuantumNous/new-api/relay/helper"
	"github.com/QuantumNous/new-api/service"
	"github.com/QuantumNous/new-api/setting"
	"github.com/QuantumNous/new-api/setting/operation_setting"
	"github.com/QuantumNous/new-api/setting/ratio_setting"
	"github.com/QuantumNous/new-api/types"

	"github.com/bytedance/gopkg/util/gopool"
	"github.com/gin-gonic/gin"
	"github.com/gorilla/websocket"
	"github.com/samber/lo"
	"github.com/tidwall/gjson"
	"github.com/tidwall/sjson"
)

const responsesWSEventTypeResponseCreate = "response.create"
const responsesWSWriteTimeout = 30 * time.Second

// ResponsesWSRequestRunner executes the existing authentication and rate-limit
// middleware around one complete request, without a second HTTP connection.
type ResponsesWSRequestRunner func(*http.Request, string, func(*gin.Context) *types.NewAPIError) *types.NewAPIError

type responsesWSCreateEvent struct {
	Type     string          `json:"type"`
	EventID  string          `json:"event_id,omitempty"`
	StreamID json.RawMessage `json:"stream_id,omitempty"`
	Generate json.RawMessage `json:"generate,omitempty"`
	Request  json.RawMessage `json:"response,omitempty"`
}

type responsesWSCreateRequest struct {
	Request  dto.OpenAIResponsesRequest
	Body     []byte
	Generate json.RawMessage
	StreamID string
	EventID  string
}

type responsesWSErrorEvent struct {
	Type       string             `json:"type"`
	Status     int                `json:"status"`
	EventID    string             `json:"event_id,omitempty"`
	StreamID   string             `json:"stream_id,omitempty"`
	ResponseID string             `json:"response_id,omitempty"`
	Error      *types.OpenAIError `json:"error"`
}

type responsesWSMessage struct {
	kind int
	body []byte
	err  error
}

type responsesWSControl struct {
	body              []byte
	eventID, streamID string
}

// Only the request worker reads or mutates billing state. Socket readers pass
// bounded messages to it; cancellation never performs an independent refund.
type responsesWSCallState struct {
	inbox       chan responsesWSMessage
	controls    chan responsesWSControl
	done        chan struct{}
	terminal    *responsesWSMessage
	closeCode   int
	closeReason string
}

type responsesWSSession struct {
	ctx            context.Context
	cancel         context.CancelFunc
	client         *websocket.Conn
	runner         ResponsesWSRequestRunner
	request        *http.Request
	requestID      string
	nextEventIndex int
	workers        sync.WaitGroup
	closeOnce      sync.Once

	clientWriteMu sync.Mutex
	targetWriteMu sync.Mutex
	connectionMu  sync.Mutex
	target        *websocket.Conn
	unregister    func()
	stateMu       sync.Mutex
	current       *responsesWSCallState

	// clientWriteBudget is guarded by clientWriteMu.
	clientWriteBudget helper.StreamWriteBudget

	// Serial request-worker state describing the established upstream connection.
	lastResponseID         string
	lockedModel            string
	lockedChannelID        int
	lockedGroup            string
	lockedKey              string
	lockedKeyIndex         int
	lockedRouteLineID      int
	lockedRouteSlotID      int
	lockedContext          map[appconstant.ContextKey]any
	lockedRoute            dto.AdvancedCustomRoute
	lockedProxyFingerprint string
}

func ResponsesWebSocketHelper(c *gin.Context, client *websocket.Conn, runner ResponsesWSRequestRunner) *types.NewAPIError {
	ctx, cancel := context.WithCancel(c.Request.Context())
	s := &responsesWSSession{
		ctx:       ctx,
		cancel:    cancel,
		client:    client,
		runner:    runner,
		request:   c.Request.Clone(ctx),
		requestID: c.GetString(common.RequestIdKey),
	}
	if s.requestID == "" {
		s.requestID = common.NewRequestId()
	}
	maxMB := appconstant.MaxRequestBodyMB
	if maxMB <= 0 {
		maxMB = 128
	}
	client.SetReadLimit(int64(maxMB) << 20)
	defer func() {
		s.shutdown(websocket.CloseNormalClosure, "")
		s.workers.Wait()
	}()

	for {
		_, message, err := client.ReadMessage()
		if err != nil {
			return nil
		}
		envelope, streamID, err := parseResponsesWSEnvelope(message)
		eventType := envelope.Type
		if err != nil {
			s.sendError(envelope.EventID, streamID, newResponsesWSInvalidRequestError(err))
			continue
		}
		if eventType != responsesWSEventTypeResponseCreate {
			state := s.getCurrent()
			if eventType != "response.cancel" || state == nil {
				s.sendError(envelope.EventID, streamID, newResponsesWSInvalidRequestError(fmt.Errorf("unsupported websocket event %q", eventType)))
				continue
			}
			select {
			case state.controls <- responsesWSControl{body: message, eventID: envelope.EventID, streamID: streamID}:
			case <-state.done:
			case <-s.ctx.Done():
				return nil
			default:
				s.sendError(envelope.EventID, streamID, newResponsesWSInvalidRequestError(errors.New("a response control event is already pending")))
			}
			continue
		}
		state := &responsesWSCallState{
			inbox:    make(chan responsesWSMessage),
			controls: make(chan responsesWSControl, 1),
			done:     make(chan struct{}),
		}
		if !s.tryReserveCurrent(state) {
			s.sendError(envelope.EventID, streamID, types.NewErrorWithStatusCode(
				errors.New("another response.create is already in progress on this websocket connection"),
				types.ErrorCodeInvalidRequest,
				http.StatusConflict,
				types.ErrOptionWithSkipRetry(),
			))
			continue
		}
		requestID := fmt.Sprintf("%s-ws-%d", s.requestID, s.nextEventIndex)
		s.nextEventIndex++
		s.workers.Add(1)
		go func() {
			defer s.workers.Done()
			s.runRequest(state, message, envelope, streamID, requestID)
		}()
	}
}

func (s *responsesWSSession) runRequest(state *responsesWSCallState, message []byte, envelope responsesWSCreateEvent, streamID string, requestID string) {
	create, parseErr := normalizeResponsesWSCreateEvent(message, envelope, streamID)
	var apiErr *types.NewAPIError
	defer func() {
		if recovered := recover(); recovered != nil {
			apiErr = types.NewError(fmt.Errorf("responses websocket request panic: %v", recovered), types.ErrorCodeBadResponse, types.ErrOptionWithSkipRetry())
			state.closeCode = websocket.CloseInternalServerErr
		}
		outgoing := state.terminal
		if apiErr != nil {
			if body, err := buildResponsesWSErrorPayload(envelope.EventID, streamID, apiErr); err == nil {
				outgoing = &responsesWSMessage{kind: websocket.TextMessage, body: body}
			}
		}
		s.clientWriteMu.Lock()
		s.stateMu.Lock()
		if outgoing != nil {
			if err := s.client.SetWriteDeadline(s.clientWriteBudget.Deadline(time.Now(), len(outgoing.body))); err != nil {
				state.closeCode = websocket.CloseInternalServerErr
			} else if err := s.client.WriteMessage(outgoing.kind, outgoing.body); err != nil {
				state.closeCode = websocket.CloseInternalServerErr
			}
		}
		if state.closeCode != 0 {
			s.shutdown(state.closeCode, state.closeReason)
		}
		s.current = nil
		close(state.done)
		s.stateMu.Unlock()
		s.clientWriteMu.Unlock()
	}()
	request := s.request.Clone(s.ctx)
	request.Body = io.NopCloser(bytes.NewReader(message))
	request.ContentLength = int64(len(message))
	request.Header.Set("Content-Type", "application/json")
	apiErr = s.runner(request, requestID, func(c *gin.Context) *types.NewAPIError {
		if parseErr != nil {
			return newResponsesWSInvalidRequestError(parseErr)
		}
		c.Request.Body = io.NopCloser(bytes.NewReader(create.Body))
		c.Request.ContentLength = int64(len(create.Body))
		return s.runCall(c, state, create)
	})
	if apiErr != nil && (apiErr.StatusCode == http.StatusUnauthorized || apiErr.StatusCode == http.StatusForbidden) {
		state.closeCode = websocket.ClosePolicyViolation
	}
}

func (s *responsesWSSession) runCall(c *gin.Context, state *responsesWSCallState, create responsesWSCreateRequest) (apiErr *types.NewAPIError) {
	modelName := create.Request.Model
	started := time.Now()
	var info *relaycommon.RelayInfo
	defer func() {
		if recovered := recover(); recovered != nil {
			apiErr = types.NewError(fmt.Errorf("responses websocket call panic: %v", recovered), types.ErrorCodeBadResponse, types.ErrOptionWithSkipRetry())
			state.closeCode = websocket.CloseInternalServerErr
		}
		if apiErr != nil {
			apiErr = service.NormalizeViolationFeeError(apiErr)
			if info != nil && info.Billing != nil {
				info.Billing.Refund(c)
			}
			if info != nil {
				service.ChargeViolationFeeIfNeeded(c, info, apiErr)
				infoCopy := info
				gopool.Go(func() {
					perfmetrics.RecordRelaySample(infoCopy, false, 0)
				})
			}
		}
	}()

	if modelName == "" {
		return newResponsesWSInvalidRequestError(errors.New("model is required"))
	}
	if s.lockedModel != "" && modelName != s.lockedModel {
		return newResponsesWSInvalidRequestError(fmt.Errorf("responses websocket connection is locked to model %q", s.lockedModel))
	}
	common.SetContextKey(c, appconstant.ContextKeyOriginalModel, modelName)
	common.SetContextKey(c, appconstant.ContextKeyRequestStartTime, started)

	if apiErr = checkResponsesWSModelAccess(c, modelName); apiErr != nil {
		return apiErr
	}

	if s.lockedChannelID != 0 {
		if apiErr = s.restoreConnectionContext(c, modelName); apiErr != nil {
			return apiErr
		}
		info, apiErr = prepareResponsesWSBilling(c, &create.Request)
		if apiErr != nil {
			return apiErr
		}
		if err := service.TrackRouteSwitchAttempt(c.Request.Context(), service.RouteSwitchAttempt{
			UserId:                    info.UserId,
			TokenId:                   info.TokenId,
			ChannelId:                 s.lockedChannelID,
			ChannelName:               common.GetContextKeyString(c, appconstant.ContextKeyChannelName),
			RouteSlotId:               common.GetContextKeyInt(c, appconstant.ContextKeyRouteSlotId),
			RouteLineId:               common.GetContextKeyInt(c, appconstant.ContextKeyRouteLineId),
			RouteLine:                 common.GetContextKeyString(c, appconstant.ContextKeyRouteLineName),
			RequestId:                 info.RequestId,
			ModelName:                 info.OriginModelName,
			RequestPath:               c.Request.URL.Path,
			IsStream:                  true,
			RequireResponsesWebSocket: true,
		}); err != nil {
			logger.LogWarn(c, fmt.Sprintf("track automatic route switch: %s", err))
		}
		var payload []byte
		payload, apiErr = buildResponsesWSCreatePayload(c, info, create.Request, create.Generate, create.StreamID)
		if apiErr != nil {
			return apiErr
		}
		if err := s.writeTarget(websocket.TextMessage, payload); err != nil {
			state.closeCode = websocket.CloseInternalServerErr
			return types.NewError(err, types.ErrorCodeBadResponse, types.ErrOptionWithSkipRetry())
		}
	} else {
		retryParam := &service.RetryParam{
			Ctx:                       c,
			TokenGroup:                common.GetContextKeyString(c, appconstant.ContextKeyUsingGroup),
			ModelName:                 modelName,
			RequestPath:               c.Request.URL.Path,
			IsStream:                  true,
			RequireResponsesWebSocket: true,
			Retry:                     common.GetPointer(0),
		}
		for ; retryParam.GetRetry() <= common.RetryTimes; retryParam.IncreaseRetry() {
			var channel *appmodel.Channel
			channel, _, apiErr = selectResponsesWSChannel(c, modelName, retryParam)
			if apiErr != nil {
				return apiErr
			}
			firstAttemptOnChannel := appendUsedChannelID(c, channel.Id)
			// Recompute pricing, tiered billing snapshot, and pre-consumption
			// cleanly for the selected channel/group/route line.
			info, apiErr = prepareResponsesWSBilling(c, &create.Request)
			if apiErr != nil {
				return apiErr
			}
			info.RetryIndex = retryParam.GetRetry()
			if firstAttemptOnChannel {
				if err := service.TrackRouteSwitchAttempt(c.Request.Context(), service.RouteSwitchAttempt{
					UserId:                    info.UserId,
					TokenId:                   info.TokenId,
					ChannelId:                 channel.Id,
					ChannelName:               channel.Name,
					RouteSlotId:               common.GetContextKeyInt(c, appconstant.ContextKeyRouteSlotId),
					RouteLineId:               common.GetContextKeyInt(c, appconstant.ContextKeyRouteLineId),
					RouteLine:                 common.GetContextKeyString(c, appconstant.ContextKeyRouteLineName),
					RequestId:                 info.RequestId,
					ModelName:                 info.OriginModelName,
					RequestPath:               c.Request.URL.Path,
					IsStream:                  true,
					RequireResponsesWebSocket: true,
				}); err != nil {
					logger.LogWarn(c, fmt.Sprintf("track automatic route switch: %s", err))
				}
			}

			var payload []byte
			payload, apiErr = buildResponsesWSCreatePayload(c, info, create.Request, create.Generate, create.StreamID)
			if apiErr != nil {
				return apiErr
			}

			adaptor := GetAdaptor(info.ApiType)
			if adaptor == nil {
				return types.NewError(fmt.Errorf("invalid api type: %d", info.ApiType), types.ErrorCodeInvalidApiType, types.ErrOptionWithSkipRetry())
			}
			adaptor.Init(info)
			target, dialErr := relaychannel.DoWssRequest(adaptor, c, info, nil)
			if dialErr != nil {
				apiErr = normalizeResponsesWSDialError(c, dialErr)
				info.LastError = apiErr
				recordResponsesWSChannelError(c, channel, info.ApiKey, apiErr)
				if shouldRetryResponsesWSDial(c, apiErr, common.RetryTimes-retryParam.GetRetry()) {
					if info.Billing != nil {
						info.Billing.Refund(c)
						info.Billing = nil
					}
					info = nil
					continue
				}
				return apiErr
			}
			if !s.setTarget(target) {
				return types.NewError(context.Canceled, types.ErrorCodeBadResponse, types.ErrOptionWithSkipRetry())
			}
			if err := s.writeTarget(websocket.TextMessage, payload); err != nil {
				state.closeCode = websocket.CloseInternalServerErr
				return types.NewError(err, types.ErrorCodeBadResponse, types.ErrOptionWithSkipRetry())
			}
			s.lockedModel, s.lockedChannelID, s.lockedGroup = modelName, channel.Id, info.UsingGroup
			s.lockedKey, s.lockedKeyIndex = info.ApiKey, info.ChannelMultiKeyIndex
			s.lockedRouteLineID = common.GetContextKeyInt(c, appconstant.ContextKeyRouteLineId)
			s.lockedRouteSlotID = common.GetContextKeyInt(c, appconstant.ContextKeyRouteSlotId)
			if other := channel.GetOtherSettings(); other.AdvancedCustom != nil {
				s.lockedRoute, _ = other.AdvancedCustom.MatchPath(c.Request.URL.Path)
			}
			s.lockedContext = make(map[appconstant.ContextKey]any)
			for _, key := range []appconstant.ContextKey{
				appconstant.ContextKeyChannelId,
				appconstant.ContextKeyChannelName,
				appconstant.ContextKeyChannelType,
				appconstant.ContextKeyChannelCreateTime,
				appconstant.ContextKeyChannelSetting,
				appconstant.ContextKeyChannelOtherSetting,
				appconstant.ContextKeyChannelParamOverride,
				appconstant.ContextKeyChannelHeaderOverride,
				appconstant.ContextKeyChannelOrganization,
				appconstant.ContextKeyChannelAutoBan,
				appconstant.ContextKeyChannelModelMapping,
				appconstant.ContextKeyChannelStatusCodeMapping,
				appconstant.ContextKeyChannelIsMultiKey,
				appconstant.ContextKeyChannelMultiKeyIndex,
				appconstant.ContextKeyChannelKey,
				appconstant.ContextKeyChannelBaseUrl,
			} {
				if value, ok := c.Get(string(key)); ok {
					s.lockedContext[key] = value
				}
			}
			s.lockedProxyFingerprint = service.GetProxyManager().ComputeChannelProxyFingerprint(channel.GetSetting())
			s.registerChannelClose(channel.Id)
			s.startTargetReader(target)
			apiErr = nil
			break
		}
		if apiErr != nil {
			return apiErr
		}
	}

	accumulator := service.NewResponsesUsageAccumulator(info)
	info.StreamStatus = relaycommon.NewStreamStatus()
	timeout := time.Duration(appconstant.StreamingTimeout) * time.Second
	if timeout <= 0 {
		timeout = 300 * time.Second
	}
	idle := time.NewTimer(timeout)
	defer idle.Stop()

	accepted := false
	var responseID string
	var pendingControl []byte
	var sentControl []byte
	for {
		select {
		case incoming := <-state.inbox:
			idle.Reset(timeout)
			if incoming.err != nil {
				info.StreamStatus.SetEndReason(relaycommon.StreamEndReasonScannerErr, incoming.err)
				state.closeCode, state.closeReason = websocket.CloseInternalServerErr, "upstream connection closed"
				consumeResponsesUsage(c, info, accumulator.Finish(c))
				return nil
			}
			info.SetFirstResponseTime()
			var event struct {
				dto.ResponsesStreamResponse
				StreamID string `json:"stream_id"`
			}
			if err := common.Unmarshal(incoming.body, &event); err != nil {
				info.StreamStatus.RecordError("invalid upstream websocket event")
			} else {
				if event.Type != "error" && event.StreamID != "" && event.StreamID != create.StreamID {
					if err := s.writeClient(incoming.kind, incoming.body); err != nil {
						s.shutdown(websocket.CloseInternalServerErr, "")
					}
					continue
				}
				if event.Response != nil && event.Response.ID != "" && event.Response.ID == s.lastResponseID {
					continue
				}
				if event.Type == "error" {
					var rejection responsesWSErrorEvent
					_ = common.Unmarshal(incoming.body, &rejection)
					if rejection.ResponseID != "" && rejection.ResponseID == s.lastResponseID {
						continue
					}
					terminal, ambiguous, controlError := responsesWSErrorEndsRequest(rejection, create.StreamID, responseID, sentControl)
					if !terminal {
						redacted := redactResponsesWSErrorBody(incoming.body)
						if err := s.writeClient(incoming.kind, redacted); err != nil {
							s.shutdown(websocket.CloseInternalServerErr, "")
						}
						if controlError {
							sentControl = nil
						}
						continue
					}
					if accepted {
						if rejection.Error != nil {
							info.StreamStatus.RecordError(common.PublicErrorText(rejection.Error.Message))
						}
						accumulator.Observe(&event.ResponsesStreamResponse)
						info.StreamStatus.SetEndReason(relaycommon.StreamEndReasonDone, nil)
						s.lastResponseID = responseID
						msg := responsesWSMessage{kind: incoming.kind, body: redactResponsesWSErrorBody(incoming.body)}
						state.terminal = &msg
						if ambiguous {
							state.closeCode = websocket.CloseInternalServerErr
						}
						consumeResponsesUsage(c, info, accumulator.Finish(c))
						return nil
					}
					if rejection.Error == nil {
						rejection.Error = &types.OpenAIError{
							Type:    "invalid_request_error",
							Message: common.JsonRawMessageToString(event.Message),
							Code:    event.Code,
						}
					}
					rejected := types.WithOpenAIError(*rejection.Error, rejection.Status, types.ErrOptionWithSkipRetry())
					if rejected.StatusCode < 400 || rejected.StatusCode > 599 {
						rejected.StatusCode = http.StatusBadRequest
					}
					return rejected
				}
				if strings.HasPrefix(event.Type, "response.") {
					if !accepted {
						service.RecordChannelAffinity(c, s.lockedChannelID)
					}
					accepted = true
					if event.Response != nil && event.Response.ID != "" {
						responseID = event.Response.ID
					}
				}
				accumulator.Observe(&event.ResponsesStreamResponse)
			}
			switch event.Type {
			case "response.completed", "response.done", "response.incomplete", "response.failed", "response.cancelled", "response.canceled":
				if event.Response != nil {
					s.lastResponseID = event.Response.ID
				}
				info.StreamStatus.SetEndReason(relaycommon.StreamEndReasonDone, nil)
				msg := incoming
				if event.Type == "response.failed" {
					msg.body = redactResponsesWSErrorBody(incoming.body)
				}
				state.terminal = &msg
				consumeResponsesUsage(c, info, accumulator.Finish(c))
				return nil
			}
			if err := s.writeClient(incoming.kind, incoming.body); err != nil {
				s.shutdown(websocket.CloseInternalServerErr, "")
			}
			if accepted && pendingControl != nil {
				if err := s.writeTarget(websocket.TextMessage, pendingControl); err != nil {
					s.shutdown(websocket.CloseInternalServerErr, "")
				}
				sentControl = pendingControl
				pendingControl = nil
			}
		case control := <-state.controls:
			if pendingControl != nil || sentControl != nil {
				s.sendError(control.eventID, control.streamID, newResponsesWSInvalidRequestError(errors.New("a response control event is already pending")))
				continue
			}
			if !accepted {
				pendingControl = control.body
				continue
			}
			if err := s.writeTarget(websocket.TextMessage, control.body); err != nil {
				s.shutdown(websocket.CloseInternalServerErr, "")
			}
			sentControl = control.body
		case <-idle.C:
			info.StreamStatus.SetEndReason(relaycommon.StreamEndReasonTimeout, context.DeadlineExceeded)
			state.closeCode, state.closeReason = websocket.CloseInternalServerErr, "upstream response timed out"
			consumeResponsesUsage(c, info, accumulator.Finish(c))
			return nil
		case <-s.ctx.Done():
			info.StreamStatus.SetEndReason(relaycommon.StreamEndReasonClientGone, s.ctx.Err())
			consumeResponsesUsage(c, info, accumulator.Finish(c))
			return nil
		}
	}
}

func prepareResponsesWSBilling(c *gin.Context, req *dto.OpenAIResponsesRequest) (*relaycommon.RelayInfo, *types.NewAPIError) {
	info := relaycommon.GenRelayInfoResponses(c, req)
	info.IsStream = true
	common.SetContextKey(c, appconstant.ContextKeyIsStream, true)

	needSensitiveCheck := setting.ShouldCheckPromptSensitive()
	needCountToken := appconstant.CountToken
	var meta *types.TokenCountMeta
	if needSensitiveCheck || needCountToken {
		meta = req.GetTokenCountMeta()
	} else {
		meta = &types.TokenCountMeta{MaxTokens: int(lo.FromPtrOr(req.MaxOutputTokens, uint(0)))}
	}
	if needSensitiveCheck && meta != nil {
		contains, words := service.CheckSensitiveText(meta.CombineText)
		if contains {
			logger.LogWarn(c, fmt.Sprintf("user sensitive words detected: %s", strings.Join(words, ", ")))
			return nil, types.NewError(errors.New("sensitive words detected"), types.ErrorCodeSensitiveWordsDetected, types.ErrOptionWithSkipRetry())
		}
	}

	tokens, err := service.EstimateRequestToken(c, meta, info)
	if err != nil {
		return nil, types.NewError(err, types.ErrorCodeCountTokenFailed, types.ErrOptionWithSkipRetry())
	}
	info.SetEstimatePromptTokens(tokens)

	priceData, err := helper.ModelPriceHelper(c, info, tokens, meta)
	if err != nil {
		return nil, types.NewError(err, types.ErrorCodeModelPriceError, types.ErrOptionWithStatusCode(http.StatusBadRequest), types.ErrOptionWithSkipRetry())
	}
	if !priceData.FreeModel {
		if billingErr := service.PreConsumeBilling(c, priceData.QuotaToPreConsume, info); billingErr != nil {
			return nil, billingErr
		}
	}
	return info, nil
}

func normalizeResponsesWSDialError(c *gin.Context, err error) *types.NewAPIError {
	var apiErr *types.NewAPIError
	if errors.As(err, &apiErr) {
		apiErr = service.NormalizeViolationFeeError(apiErr)
	} else {
		apiErr = service.NormalizeViolationFeeError(types.NewError(err, types.ErrorCodeDoRequestFailed))
	}
	service.ResetStatusCode(apiErr, c.GetString("status_code_mapping"))
	return apiErr
}

func recordResponsesWSChannelError(c *gin.Context, channel *appmodel.Channel, usingKey string, apiErr *types.NewAPIError) {
	if channel == nil || apiErr == nil {
		return
	}
	logger.LogError(c, fmt.Sprintf("responses websocket channel error (channel #%d, status code: %d): %s", channel.Id, apiErr.StatusCode, common.LocalLogPreview(apiErr.Error())))
	chErr := *types.NewChannelError(channel.Id, channel.Type, channel.Name, channel.ChannelInfo.IsMultiKey, usingKey, channel.GetAutoBan())
	if service.ShouldDisableChannel(apiErr) && chErr.AutoBan {
		gopool.Go(func() {
			service.DisableChannel(chErr, apiErr.ErrorWithStatusCode())
		})
	}
	if appconstant.ErrorLogEnabled && types.IsRecordErrorLog(apiErr) {
		other := map[string]any{
			"request_path": c.Request.URL.Path,
			"error_type":   apiErr.GetErrorType(),
			"error_code":   apiErr.GetErrorCode(),
			"status_code":  apiErr.StatusCode,
			"channel_id":   channel.Id,
			"channel_name": channel.Name,
			"channel_type": channel.Type,
		}
		appmodel.RecordErrorLog(
			c,
			c.GetInt("id"),
			channel.Id,
			c.GetString("original_model"),
			c.GetString("token_name"),
			apiErr.MaskSensitiveErrorWithStatusCode(),
			c.GetInt("token_id"),
			0,
			true,
			c.GetString("group"),
			other,
		)
	}
}

func shouldRetryResponsesWSDial(c *gin.Context, apiErr *types.NewAPIError, remaining int) bool {
	if apiErr == nil || remaining <= 0 {
		return false
	}
	if _, ok := c.Get("specific_channel_id"); ok {
		return false
	}
	if types.IsChannelError(apiErr) {
		return true
	}
	if types.IsSkipRetryError(apiErr) {
		return false
	}
	code := apiErr.StatusCode
	if code >= 200 && code < 300 {
		return false
	}
	if code < 100 || code > 599 {
		return true
	}
	if operation_setting.IsAlwaysSkipRetryCode(apiErr.GetErrorCode()) {
		return false
	}
	return operation_setting.ShouldRetryByStatusCode(code)
}

func appendUsedChannelID(c *gin.Context, channelID int) bool {
	useChannel := c.GetStringSlice("use_channel")
	id := fmt.Sprintf("%d", channelID)
	firstAttempt := !slices.Contains(useChannel, id)
	useChannel = append(useChannel, id)
	c.Set("use_channel", useChannel)
	return firstAttempt
}

// A single generation is active, but a cancel can fail independently. Correlate
// available IDs first; uncorrelated control/server errors require a bounded
// connection close because continuing could leave the generation stuck forever.
func responsesWSErrorEndsRequest(event responsesWSErrorEvent, streamID, responseID string, control []byte) (terminal, ambiguous, controlError bool) {
	if len(control) > 0 {
		var pending struct {
			EventID    string `json:"event_id"`
			StreamID   string `json:"stream_id"`
			ResponseID string `json:"response_id"`
		}
		_ = common.Unmarshal(control, &pending)
		if event.EventID != "" && event.EventID == pending.EventID {
			return false, false, true
		}
		if event.ResponseID != "" && event.ResponseID == pending.ResponseID && event.ResponseID != responseID {
			return false, false, true
		}
		if (event.StreamID == "" || event.StreamID == pending.StreamID) && event.Error != nil && event.Error.Type == "invalid_request_error" {
			switch event.Error.Code {
			case "response_not_found", "response_not_active", "response_already_completed":
				return false, false, true
			}
		}
	}
	if event.StreamID != "" && event.StreamID != streamID || responseID != "" && event.ResponseID != "" && event.ResponseID != responseID {
		return false, false, false
	}
	return true, len(control) > 0 && event.ResponseID == "", false
}

func (s *responsesWSSession) restoreConnectionContext(c *gin.Context, modelName string) *types.NewAPIError {
	channel, err := appmodel.CacheGetChannel(s.lockedChannelID)
	if err != nil || channel == nil || channel.Status != common.ChannelStatusEnabled || !appmodel.ChannelSupportsResponsesWebSocket(channel, c.Request.URL.Path) {
		return types.NewErrorWithStatusCode(errors.New("Responses WebSocket is disabled for this channel"), types.ErrorCodeAccessDenied, http.StatusForbidden, types.ErrOptionWithSkipRetry())
	}
	keyEnabled := channel.Key == s.lockedKey
	if channel.ChannelInfo.IsMultiKey {
		keys := channel.GetKeys()
		status := channel.ChannelInfo.MultiKeyStatusList[s.lockedKeyIndex]
		keyEnabled = s.lockedKeyIndex >= 0 && s.lockedKeyIndex < len(keys) && keys[s.lockedKeyIndex] == s.lockedKey && (status == 0 || status == common.ChannelStatusEnabled)
	}
	if !keyEnabled {
		return types.NewErrorWithStatusCode(errors.New("the upstream connection credential is no longer enabled"), types.ErrorCodeAccessDenied, http.StatusForbidden, types.ErrOptionWithSkipRetry())
	}
	if channel.GetBaseURL() != s.lockedContext[appconstant.ContextKeyChannelBaseUrl] ||
		!reflect.DeepEqual(channel.GetHeaderOverride(), s.lockedContext[appconstant.ContextKeyChannelHeaderOverride]) {
		return types.NewErrorWithStatusCode(errors.New("upstream connection settings changed; reconnect required"), types.ErrorCodeAccessDenied, http.StatusForbidden, types.ErrOptionWithSkipRetry())
	}
	if previous, ok := s.lockedContext[appconstant.ContextKeyChannelSetting].(dto.ChannelSettings); ok {
		current := channel.GetSetting()
		if previous.EffectiveProxyMode() != current.EffectiveProxyMode() ||
			previous.Proxy != current.Proxy ||
			previous.ProxyID != current.ProxyID ||
			previous.ProxyPoolID != current.ProxyPoolID {
			return types.NewErrorWithStatusCode(errors.New("upstream proxy changed; reconnect required"), types.ErrorCodeAccessDenied, http.StatusForbidden, types.ErrOptionWithSkipRetry())
		}
		if s.lockedProxyFingerprint != "" {
			currentFingerprint := service.GetProxyManager().ComputeChannelProxyFingerprint(current)
			if currentFingerprint != s.lockedProxyFingerprint {
				return types.NewErrorWithStatusCode(errors.New("upstream proxy configuration changed; reconnect required"), types.ErrorCodeAccessDenied, http.StatusForbidden, types.ErrOptionWithSkipRetry())
			}
		}
	}
	otherSettings := channel.GetOtherSettings()
	var currentRoute dto.AdvancedCustomRoute
	if otherSettings.AdvancedCustom != nil {
		currentRoute, _ = otherSettings.AdvancedCustom.MatchPath(c.Request.URL.Path)
	}
	if strings.TrimSpace(currentRoute.UpstreamPath) != strings.TrimSpace(s.lockedRoute.UpstreamPath) ||
		strings.TrimSpace(currentRoute.Converter) != strings.TrimSpace(s.lockedRoute.Converter) ||
		!reflect.DeepEqual(currentRoute.Auth, s.lockedRoute.Auth) {
		return types.NewErrorWithStatusCode(errors.New("upstream route changed; reconnect required"), types.ErrorCodeAccessDenied, http.StatusForbidden, types.ErrOptionWithSkipRetry())
	}

	if specificID, ok := c.Get("specific_channel_id"); ok {
		if fmt.Sprint(specificID) != fmt.Sprintf("%d", s.lockedChannelID) {
			return types.NewErrorWithStatusCode(errors.New("channel pin changed; reconnect required"), types.ErrorCodeAccessDenied, http.StatusForbidden, types.ErrOptionWithSkipRetry())
		}
	} else {
		if err := service.ValidateLockedRouteLineChannel(c, modelName, c.Request.URL.Path, s.lockedChannelID, s.lockedRouteLineID, s.lockedRouteSlotID, true); err != nil {
			return types.NewErrorWithStatusCode(err, types.ErrorCodeAccessDenied, http.StatusForbidden, types.ErrOptionWithSkipRetry())
		}
		if s.lockedRouteLineID == 0 {
			group := common.GetContextKeyString(c, appconstant.ContextKeyUsingGroup)
			if group == "auto" {
				if !slices.Contains(service.GetUserAutoGroup(common.GetContextKeyString(c, appconstant.ContextKeyUserGroup)), s.lockedGroup) {
					return types.NewErrorWithStatusCode(errors.New("the connection group is no longer allowed"), types.ErrorCodeAccessDenied, http.StatusForbidden, types.ErrOptionWithSkipRetry())
				}
				group = s.lockedGroup
				common.SetContextKey(c, appconstant.ContextKeyAutoGroup, group)
			}
			if !appmodel.IsChannelEnabledForGroupModel(group, modelName, s.lockedChannelID) {
				return types.NewErrorWithStatusCode(errors.New("the connection channel is no longer allowed for this group and model"), types.ErrorCodeAccessDenied, http.StatusForbidden, types.ErrOptionWithSkipRetry())
			}
		}
	}

	for key, value := range s.lockedContext {
		c.Set(string(key), value)
	}
	common.SetContextKey(c, appconstant.ContextKeyChannelSetting, channel.GetSetting())
	common.SetContextKey(c, appconstant.ContextKeyChannelOtherSetting, otherSettings)
	common.SetContextKey(c, appconstant.ContextKeyChannelParamOverride, channel.GetParamOverride())
	common.SetContextKey(c, appconstant.ContextKeyChannelModelMapping, channel.GetModelMapping())
	common.SetContextKey(c, appconstant.ContextKeyChannelStatusCodeMapping, channel.GetStatusCodeMapping())
	return nil
}

func buildResponsesWSCreatePayload(c *gin.Context, info *relaycommon.RelayInfo, req dto.OpenAIResponsesRequest, generate json.RawMessage, streamID string) ([]byte, *types.NewAPIError) {
	_, body, closer, apiErr := PrepareResponsesRequest(c, info, &req)
	if apiErr != nil {
		return nil, apiErr
	}
	if closer != nil {
		defer closer.Close()
	}
	jsonData, err := io.ReadAll(body)
	if err != nil {
		return nil, types.NewError(err, types.ErrorCodeReadRequestBodyFailed, types.ErrOptionWithSkipRetry())
	}
	event, err := buildResponsesWSCreateEvent(jsonData, generate, streamID)
	if err != nil {
		return nil, types.NewError(err, types.ErrorCodeConvertRequestFailed, types.ErrOptionWithSkipRetry())
	}
	return event, nil
}

func (s *responsesWSSession) startTargetReader(target *websocket.Conn) {
	limit := int64(helper.DefaultMaxScannerBufferSize)
	if appconstant.StreamScannerMaxBufferMB > 0 {
		limit = int64(appconstant.StreamScannerMaxBufferMB) << 20
	}
	target.SetReadLimit(limit)
	s.workers.Add(1)
	go func() {
		defer s.workers.Done()
		for {
			kind, body, err := target.ReadMessage()
			incoming := responsesWSMessage{kind: kind, body: body, err: err}
			if state := s.getCurrent(); state != nil {
				select {
				case state.inbox <- incoming:
					if err != nil {
						return
					}
					continue
				case <-state.done:
				case <-s.ctx.Done():
					return
				}
			}
			if err != nil {
				code := websocket.CloseInternalServerErr
				if websocket.IsCloseError(err, websocket.CloseNormalClosure, websocket.CloseGoingAway) {
					code = err.(*websocket.CloseError).Code
				}
				s.shutdown(code, "upstream connection closed")
				return
			}
			if writeErr := s.writeClient(kind, body); writeErr != nil {
				s.shutdown(websocket.CloseInternalServerErr, "")
				return
			}
		}
	}()
}

func (s *responsesWSSession) getCurrent() *responsesWSCallState {
	s.stateMu.Lock()
	defer s.stateMu.Unlock()
	return s.current
}

func (s *responsesWSSession) tryReserveCurrent(state *responsesWSCallState) bool {
	s.stateMu.Lock()
	defer s.stateMu.Unlock()
	if s.current != nil {
		return false
	}
	s.current = state
	return true
}

func (s *responsesWSSession) getTarget() *websocket.Conn {
	s.connectionMu.Lock()
	defer s.connectionMu.Unlock()
	return s.target
}

func (s *responsesWSSession) setTarget(target *websocket.Conn) bool {
	s.connectionMu.Lock()
	defer s.connectionMu.Unlock()
	if s.ctx.Err() != nil {
		_ = target.WriteControl(websocket.CloseMessage, websocket.FormatCloseMessage(websocket.CloseNormalClosure, ""), time.Now().Add(time.Second))
		_ = target.Close()
		return false
	}
	s.target = target
	return true
}

func (s *responsesWSSession) writeTarget(kind int, message []byte) error {
	s.targetWriteMu.Lock()
	defer s.targetWriteMu.Unlock()
	target := s.getTarget()
	if target == nil {
		return errors.New("responses websocket upstream is not connected")
	}
	if err := target.SetWriteDeadline(time.Now().Add(responsesWSWriteTimeout)); err != nil {
		return err
	}
	return target.WriteMessage(kind, message)
}

func (s *responsesWSSession) writeClient(kind int, message []byte) error {
	s.clientWriteMu.Lock()
	defer s.clientWriteMu.Unlock()
	if err := s.client.SetWriteDeadline(s.clientWriteBudget.Deadline(time.Now(), len(message))); err != nil {
		return err
	}
	return s.client.WriteMessage(kind, message)
}

func (s *responsesWSSession) sendError(eventID, streamID string, apiErr *types.NewAPIError) {
	if apiErr == nil {
		return
	}
	payload, err := buildResponsesWSErrorPayload(eventID, streamID, apiErr)
	if err == nil {
		_ = s.writeClient(websocket.TextMessage, payload)
	}
}

func (s *responsesWSSession) shutdown(code int, reason string) {
	s.closeOnce.Do(func() {
		s.cancel()
		s.connectionMu.Lock()
		target, unregister := s.target, s.unregister
		s.target, s.unregister = nil, nil
		s.connectionMu.Unlock()
		if unregister != nil {
			unregister()
		}
		closeMessage := websocket.FormatCloseMessage(code, reason)
		_ = s.client.WriteControl(websocket.CloseMessage, closeMessage, time.Now().Add(time.Second))
		if target != nil {
			_ = target.WriteControl(websocket.CloseMessage, closeMessage, time.Now().Add(time.Second))
			_ = target.Close()
		}
		_ = s.client.Close()
	})
}

func (s *responsesWSSession) registerChannelClose(channelID int) {
	unregister := wsmanager.Register(channelID, wsmanager.KindResponses, s.closeForPolicy)
	s.connectionMu.Lock()
	if s.ctx.Err() != nil {
		s.connectionMu.Unlock()
		unregister()
		return
	}
	s.unregister = unregister
	s.connectionMu.Unlock()
}

func (s *responsesWSSession) closeForPolicy(reason string) {
	s.shutdown(websocket.ClosePolicyViolation, reason)
}

// Stream identity belongs to the WebSocket envelope. For the legacy wrapped
// input, the top-level field takes precedence over response.stream_id.
func parseResponsesWSEnvelope(message []byte) (responsesWSCreateEvent, string, error) {
	var event responsesWSCreateEvent
	if err := common.Unmarshal(message, &event); err != nil {
		return event, "", fmt.Errorf("invalid websocket event json: %w", err)
	}
	streamRaw := event.StreamID
	if len(streamRaw) == 0 && len(event.Request) > 0 {
		var wrapped struct {
			StreamID json.RawMessage `json:"stream_id"`
		}
		if err := common.Unmarshal(event.Request, &wrapped); err == nil {
			streamRaw = wrapped.StreamID
		}
	}
	var streamID string
	if len(streamRaw) > 0 {
		if err := common.Unmarshal(streamRaw, &streamID); err != nil || len(streamID) < 1 || len(streamID) > 256 {
			return event, "", errors.New("stream_id must contain 1-256 ASCII letters, digits, underscores, hyphens, or periods")
		}
		for _, char := range streamID {
			if !(char >= 'a' && char <= 'z' || char >= 'A' && char <= 'Z' || char >= '0' && char <= '9' || char == '_' || char == '-' || char == '.') {
				return event, "", errors.New("stream_id must contain only ASCII letters, digits, underscores, hyphens, or periods")
			}
		}
	}
	if strings.TrimSpace(event.Type) == "" {
		return event, streamID, errors.New("websocket event type is required")
	}
	return event, streamID, nil
}

func newResponsesWSInvalidRequestError(err error) *types.NewAPIError {
	return types.NewErrorWithStatusCode(err, types.ErrorCodeInvalidRequest, http.StatusBadRequest, types.ErrOptionWithSkipRetry())
}

// normalizeResponsesWSCreateEvent builds the HTTP-shaped request body from a
// response.create whose envelope the read loop already parsed and validated.
func normalizeResponsesWSCreateEvent(message []byte, event responsesWSCreateEvent, streamID string) (responsesWSCreateRequest, error) {
	create := responsesWSCreateRequest{StreamID: streamID, Generate: event.Generate, EventID: event.EventID}
	source := message
	if len(event.Request) > 0 {
		source = event.Request
	}
	if !gjson.ValidBytes(source) || !gjson.ParseBytes(source).IsObject() {
		return create, errors.New("response.create request must be a JSON object")
	}
	payload := append([]byte(nil), source...)
	if len(event.Request) > 0 {
		if gen := gjson.GetBytes(payload, "generate"); len(create.Generate) == 0 && gen.Exists() {
			create.Generate = json.RawMessage(gen.Raw)
		}
	} else {
		for _, key := range []string{"type", "event_id", "background", "stream", "stream_options"} {
			var err error
			payload, err = sjson.DeleteBytes(payload, key)
			if err != nil {
				return create, err
			}
		}
	}
	for _, key := range []string{"generate", "stream_id"} {
		var err error
		payload, err = sjson.DeleteBytes(payload, key)
		if err != nil {
			return create, err
		}
	}
	if err := common.Unmarshal(payload, &create.Request); err != nil {
		return create, err
	}
	if helper.ExceedsMaxTokensLimit(create.Request.MaxOutputTokens) {
		return create, errors.New("max_output_tokens is invalid")
	}
	create.Request.Stream = nil
	create.Request.StreamOptions = nil
	create.Body = payload
	return create, nil
}

func buildResponsesWSCreateEvent(jsonData []byte, generate json.RawMessage, streamID string) ([]byte, error) {
	if !gjson.ValidBytes(jsonData) || !gjson.ParseBytes(jsonData).IsObject() {
		return nil, errors.New("response.create body must be a JSON object")
	}
	out := append([]byte(nil), jsonData...)
	keys := []string{"type", "stream_id", "event_id", "background", "stream", "stream_options"}
	if len(generate) > 0 {
		keys = append(keys, "generate")
	}
	var err error
	for _, key := range keys {
		out, err = sjson.DeleteBytes(out, key)
		if err != nil {
			return nil, err
		}
	}
	out, err = sjson.SetBytes(out, "type", responsesWSEventTypeResponseCreate)
	if err != nil {
		return nil, err
	}
	if streamID != "" {
		out, err = sjson.SetBytes(out, "stream_id", streamID)
		if err != nil {
			return nil, err
		}
	}
	if len(generate) > 0 {
		out, err = sjson.SetRawBytes(out, "generate", generate)
		if err != nil {
			return nil, err
		}
	}
	return out, nil
}

func redactResponsesWSErrorBody(body []byte) []byte {
	if len(body) == 0 {
		return body
	}
	return []byte(common.PublicErrorFieldsJSON(string(body)))
}

func buildResponsesWSErrorPayload(eventID, streamID string, apiErr *types.NewAPIError) ([]byte, error) {
	if apiErr == nil {
		return nil, errors.New("api error is nil")
	}
	status := apiErr.StatusCode
	if status == 0 {
		status = http.StatusInternalServerError
	}
	openaiErr := apiErr.ToOpenAIError()
	return common.Marshal(&responsesWSErrorEvent{
		Type:     "error",
		Status:   status,
		EventID:  eventID,
		StreamID: streamID,
		Error:    &openaiErr,
	})
}

func checkResponsesWSModelAccess(c *gin.Context, modelName string) *types.NewAPIError {
	if !common.GetContextKeyBool(c, appconstant.ContextKeyTokenModelLimitEnabled) {
		return nil
	}
	raw, ok := common.GetContextKey(c, appconstant.ContextKeyTokenModelLimit)
	if !ok {
		return types.NewErrorWithStatusCode(errors.New("token has no model access"), types.ErrorCodeAccessDenied, http.StatusForbidden, types.ErrOptionWithSkipRetry())
	}
	tokenModelLimit, ok := raw.(map[string]bool)
	if !ok {
		tokenModelLimit = map[string]bool{}
	}
	matchName := ratio_setting.FormatMatchingModelName(modelName)
	if !tokenModelLimit[modelName] && !tokenModelLimit[matchName] {
		return types.NewErrorWithStatusCode(fmt.Errorf("token is not allowed to use model %s", modelName), types.ErrorCodeAccessDenied, http.StatusForbidden, types.ErrOptionWithSkipRetry())
	}
	return nil
}

func selectResponsesWSChannel(c *gin.Context, modelName string, retryParam *service.RetryParam) (*appmodel.Channel, bool, *types.NewAPIError) {
	if specificID, ok := c.Get("specific_channel_id"); ok {
		var channelID int
		switch v := specificID.(type) {
		case int:
			channelID = v
		case string:
			_, _ = fmt.Sscanf(v, "%d", &channelID)
		}
		channel, err := appmodel.CacheGetChannel(channelID)
		if err != nil || channel == nil {
			return nil, false, types.NewErrorWithStatusCode(fmt.Errorf("specific channel %d not found", channelID), types.ErrorCodeGetChannelFailed, http.StatusNotFound, types.ErrOptionWithSkipRetry())
		}
		if channel.Status != common.ChannelStatusEnabled {
			return nil, false, types.NewErrorWithStatusCode(errors.New("specified channel is disabled"), types.ErrorCodeAccessDenied, http.StatusForbidden, types.ErrOptionWithSkipRetry())
		}
		if !appmodel.ChannelSupportsResponsesWebSocket(channel, c.Request.URL.Path) {
			return nil, false, types.NewErrorWithStatusCode(errors.New("Responses WebSocket is disabled for the specified channel"), types.ErrorCodeAccessDenied, http.StatusForbidden, types.ErrOptionWithSkipRetry())
		}
		if setupErr := middleware.SetupContextForSelectedChannel(c, channel, modelName); setupErr != nil {
			return nil, false, setupErr
		}
		return channel, false, nil
	}

	channel, _, routeLineMatched, err := service.GetRouteLineSatisfiedChannel(retryParam)
	if err != nil {
		return nil, routeLineMatched, types.NewErrorWithStatusCode(fmt.Errorf("线路选渠失败：%s", err.Error()), types.ErrorCodeGetChannelFailed, http.StatusServiceUnavailable, types.ErrOptionWithSkipRetry())
	}
	selectGroup := retryParam.TokenGroup
	if !routeLineMatched {
		channel, selectGroup, err = service.CacheGetRandomSatisfiedChannel(retryParam)
	}
	if err != nil {
		return nil, routeLineMatched, types.NewErrorWithStatusCode(fmt.Errorf("获取分组 %s 下模型 %s 的可用 Responses WebSocket 渠道失败: %s", selectGroup, modelName, err.Error()), types.ErrorCodeGetChannelFailed, http.StatusServiceUnavailable, types.ErrOptionWithSkipRetry())
	}
	if channel == nil {
		return nil, routeLineMatched, types.NewErrorWithStatusCode(fmt.Errorf("分组 %s 下模型 %s 暂无启用 Responses WebSocket 的可用渠道", selectGroup, modelName), types.ErrorCodeGetChannelFailed, http.StatusServiceUnavailable, types.ErrOptionWithSkipRetry())
	}
	if setupErr := middleware.SetupContextForSelectedChannel(c, channel, modelName); setupErr != nil {
		return nil, routeLineMatched, setupErr
	}
	return channel, routeLineMatched, nil
}
