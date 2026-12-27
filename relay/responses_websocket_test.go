package relay

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/pkg/wsmanager"
	"github.com/QuantumNous/new-api/setting/ratio_setting"
	"github.com/QuantumNous/new-api/types"
	"github.com/gin-gonic/gin"
	"github.com/glebarez/sqlite"
	"github.com/gorilla/websocket"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func init() {
	// Unit tests in package relay run without a Redis instance (common.RDB is nil).
	common.RedisEnabled = false
}

func TestParseAndNormalizeResponsesWSCreateEvent(t *testing.T) {
	t.Run("top-level create strips ws-only fields and preserves generate and stream_id", func(t *testing.T) {
		raw := []byte(`{"type":"response.create","event_id":"evt_1","stream_id":"stream-1","generate":false,"stream":true,"background":true,"model":"gpt-5","input":"hi"}`)
		env, streamID, err := parseResponsesWSEnvelope(raw)
		require.NoError(t, err)
		assert.Equal(t, "response.create", env.Type)
		assert.Equal(t, "evt_1", env.EventID)
		assert.Equal(t, "stream-1", streamID)

		create, err := normalizeResponsesWSCreateEvent(raw, env, streamID)
		require.NoError(t, err)
		assert.Equal(t, "gpt-5", create.Request.Model)
		assert.Nil(t, create.Request.Stream)
		assert.Equal(t, "false", string(create.Generate))
		assert.NotContains(t, string(create.Body), `"background"`)
		assert.NotContains(t, string(create.Body), `"stream_id"`)

		out, err := buildResponsesWSCreateEvent(create.Body, create.Generate, create.StreamID)
		require.NoError(t, err)
		var decoded map[string]any
		require.NoError(t, common.Unmarshal(out, &decoded))
		assert.Equal(t, "response.create", decoded["type"])
		assert.Equal(t, "stream-1", decoded["stream_id"])
		assert.Equal(t, false, decoded["generate"])
		assert.Equal(t, "gpt-5", decoded["model"])
	})

	t.Run("legacy wrapped response.create extracts nested body and stream_id", func(t *testing.T) {
		raw := []byte(`{"type":"response.create","event_id":"evt_2","response":{"model":"gpt-5","input":"hi","stream_id":"nested_1","generate":true}}`)
		env, streamID, err := parseResponsesWSEnvelope(raw)
		require.NoError(t, err)
		assert.Equal(t, "nested_1", streamID)

		create, err := normalizeResponsesWSCreateEvent(raw, env, streamID)
		require.NoError(t, err)
		assert.Equal(t, "gpt-5", create.Request.Model)
		assert.Equal(t, "true", string(create.Generate))
		assert.NotContains(t, string(create.Body), `"stream_id"`)
	})

	t.Run("rejects invalid stream_id characters", func(t *testing.T) {
		_, _, err := parseResponsesWSEnvelope([]byte(`{"type":"response.create","stream_id":"bad stream!"}`))
		require.Error(t, err)
	})
}

func TestResponsesWSErrorEndsRequest(t *testing.T) {
	control := []byte(`{"type":"response.cancel","event_id":"evt_cancel","stream_id":"s1","response_id":"resp_old"}`)

	terminal, ambiguous, controlErr := responsesWSErrorEndsRequest(
		responsesWSErrorEvent{EventID: "evt_cancel", StreamID: "s1"},
		"s1", "resp_cur", control,
	)
	assert.False(t, terminal)
	assert.False(t, ambiguous)
	assert.True(t, controlErr)

	terminal, ambiguous, controlErr = responsesWSErrorEndsRequest(
		responsesWSErrorEvent{StreamID: "other_stream"},
		"s1", "resp_cur", nil,
	)
	assert.False(t, terminal)
	assert.False(t, ambiguous)
	assert.False(t, controlErr)

	terminal, ambiguous, controlErr = responsesWSErrorEndsRequest(
		responsesWSErrorEvent{StreamID: "s1", Error: &types.OpenAIError{Type: "server_error", Message: "boom"}},
		"s1", "resp_cur", control,
	)
	assert.True(t, terminal)
	assert.True(t, ambiguous)
	assert.False(t, controlErr)

	payload, err := buildResponsesWSErrorPayload("evt_1", "s1", types.NewErrorWithStatusCode(
		assert.AnError, types.ErrorCodeInvalidRequest, http.StatusBadRequest,
	))
	require.NoError(t, err)
	var decoded responsesWSErrorEvent
	require.NoError(t, common.Unmarshal(payload, &decoded))
	assert.Equal(t, "error", decoded.Type)
	assert.Equal(t, http.StatusBadRequest, decoded.Status)
	assert.Equal(t, "evt_1", decoded.EventID)
	assert.Equal(t, "s1", decoded.StreamID)
}

func TestChannelSupportsResponsesWebSocket(t *testing.T) {
	enabled := `{"responses_websocket_enabled":true}`
	disabled := `{"responses_websocket_enabled":false}`
	advOther := `{"advanced_custom":{"advanced_routes":[{"incoming_path":"/v1/responses","upstream_path":"/v1/responses"}]}}`

	for _, tc := range []struct {
		name string
		ch   *model.Channel
		want bool
	}{
		{name: "openai enabled", ch: &model.Channel{Type: constant.ChannelTypeOpenAI, Setting: &enabled}, want: true},
		{name: "azure enabled", ch: &model.Channel{Type: constant.ChannelTypeAzure, Setting: &enabled}, want: true},
		{name: "codex enabled", ch: &model.Channel{Type: constant.ChannelTypeCodex, Setting: &enabled}, want: true},
		{name: "openai disabled", ch: &model.Channel{Type: constant.ChannelTypeOpenAI, Setting: &disabled}, want: false},
		{name: "claude enabled still unsupported", ch: &model.Channel{Type: constant.ChannelTypeAnthropic, Setting: &enabled}, want: false},
		{name: "advanced custom matching route", ch: &model.Channel{Type: constant.ChannelTypeAdvancedCustom, Setting: &enabled, OtherSettings: advOther}, want: true},
		{name: "advanced custom missing route", ch: &model.Channel{Type: constant.ChannelTypeAdvancedCustom, Setting: &enabled}, want: false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			assert.Equal(t, tc.want, model.ChannelSupportsResponsesWebSocket(tc.ch, "/v1/responses"))
		})
	}
}

func TestResponsesWebSocketHelperEndToEndAndPolicyClose(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(t, db.AutoMigrate(&model.Channel{}, &model.User{}, &model.Token{}, &model.UserSubscription{}, &model.Log{}, &model.QuotaData{}, &model.RouteSlot{}, &model.RouteLine{}, &model.ChannelRouteBinding{}, &model.RouteLineModelPrice{}, &model.ApiKeyRouteOverride{}, &model.RouteSwitchOverride{}, &model.RouteSwitchRule{}, &model.UserRouteRatio{}, &model.UserRouteRatioMeta{}))
	require.NoError(t, db.Create(&model.User{Id: 1, Username: "ws-user", Quota: 100000, Status: common.UserStatusEnabled}).Error)
	require.NoError(t, db.Create(&model.Token{Id: 1, UserId: 1, Key: "ws-token", Name: "ws", RemainQuota: 100000, Status: common.TokenStatusEnabled}).Error)

	prevDB := model.DB
	prevLogDB := model.LOG_DB
	prevMemCache := common.MemoryCacheEnabled
	prevCountToken := constant.CountToken
	prevLogConsume := common.LogConsumeEnabled
	oldModelPrices := ratio_setting.ModelPrice2JSONString()
	model.DB = db
	model.LOG_DB = db
	common.MemoryCacheEnabled = false
	constant.CountToken = false
	common.LogConsumeEnabled = false
	// Non-zero per-request model price ($0.01 = 5000 quota) verifies real wallet/token billing across turns.
	require.NoError(t, ratio_setting.UpdateModelPriceByJSONString(`{"gpt-5":0.01}`))
	t.Cleanup(func() {
		model.DB = prevDB
		model.LOG_DB = prevLogDB
		common.MemoryCacheEnabled = prevMemCache
		constant.CountToken = prevCountToken
		common.LogConsumeEnabled = prevLogConsume
		_ = ratio_setting.UpdateModelPriceByJSONString(oldModelPrices)
	})

	// Fake upstream Responses WebSocket server that answers each response.create.
	var (
		upstreamMu        sync.Mutex
		upstreamCreates   int
		upstreamReleaseCh = make(chan struct{})
	)
	upgrader := websocket.Upgrader{CheckOrigin: func(*http.Request) bool { return true }}
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		conn, err := upgrader.Upgrade(w, r, nil)
		if err != nil {
			return
		}
		defer conn.Close()
		for {
			_, msg, err := conn.ReadMessage()
			if err != nil {
				return
			}
			var req map[string]any
			if err := common.Unmarshal(msg, &req); err != nil {
				return
			}
			upstreamMu.Lock()
			upstreamCreates++
			turn := upstreamCreates
			upstreamMu.Unlock()

			streamID, _ := req["stream_id"].(string)
			respID := "resp_turn_" + string(rune('0'+turn))
			_ = conn.WriteJSON(map[string]any{
				"type":      "response.created",
				"stream_id": streamID,
				"response":  map[string]any{"id": respID, "status": "in_progress"},
			})
			if turn == 1 {
				<-upstreamReleaseCh
			}
			_ = conn.WriteJSON(map[string]any{
				"type":      "response.completed",
				"stream_id": streamID,
				"response": map[string]any{
					"id":     respID,
					"status": "completed",
					"usage":  map[string]any{"input_tokens": 10, "output_tokens": 5, "total_tokens": 15},
				},
			})
		}
	}))
	defer upstream.Close()

	baseURL := upstream.URL
	wsSetting := `{"responses_websocket_enabled":true}`
	ch := &model.Channel{
		Id:      901,
		Type:    constant.ChannelTypeOpenAI,
		Key:     "sk-upstream-test",
		Status:  common.ChannelStatusEnabled,
		Name:    "ws-test-channel",
		BaseURL: &baseURL,
		Models:  "gpt-5",
		Group:   "default",
		Setting: &wsSetting,
	}
	require.NoError(t, db.Create(ch).Error)

	gin.SetMode(gin.TestMode)
	gateway := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		conn, err := upgrader.Upgrade(w, r, nil)
		if err != nil {
			return
		}
		defer conn.Close()
		c, _ := gin.CreateTestContext(httptest.NewRecorder())
		c.Request = r
		c.Set(common.RequestIdKey, "req-ws-e2e")
		runner := func(req *http.Request, requestID string, handle func(*gin.Context) *types.NewAPIError) *types.NewAPIError {
			callCtx, _ := gin.CreateTestContext(httptest.NewRecorder())
			callCtx.Request = req
			callCtx.Set(common.RequestIdKey, requestID)
			callCtx.Set("specific_channel_id", ch.Id)
			callCtx.Set("id", 1)
			callCtx.Set("token_id", 1)
			callCtx.Set("token_key", "ws-token")
			callCtx.Set("token_quota", 100000)
			callCtx.Set("group", "default")
			common.SetContextKey(callCtx, constant.ContextKeyUsingGroup, "default")
			common.SetContextKey(callCtx, constant.ContextKeyUserGroup, "default")
			return handle(callCtx)
		}
		_ = ResponsesWebSocketHelper(c, conn, runner)
	}))
	defer gateway.Close()

	wsURL := "ws" + strings.TrimPrefix(gateway.URL, "http") + "/v1/responses"
	client, _, err := websocket.DefaultDialer.Dial(wsURL, nil)
	require.NoError(t, err)
	defer client.Close()

	// Turn 1: send response.create; while it is active, send a second create and expect 409 conflict.
	require.NoError(t, client.WriteMessage(websocket.TextMessage, []byte(`{"type":"response.create","event_id":"e1","stream_id":"s1","model":"gpt-5","input":"hello"}`)))
	require.NoError(t, client.SetReadDeadline(time.Now().Add(5*time.Second)))
	_, msg, err := client.ReadMessage()
	require.NoError(t, err)
	assert.Contains(t, string(msg), `"response.created"`)

	require.NoError(t, client.WriteMessage(websocket.TextMessage, []byte(`{"type":"response.create","event_id":"e_dup","stream_id":"s2","model":"gpt-5","input":"overlap"}`)))
	_, conflictMsg, err := client.ReadMessage()
	require.NoError(t, err)
	var conflictErr responsesWSErrorEvent
	require.NoError(t, common.Unmarshal(conflictMsg, &conflictErr))
	assert.Equal(t, "error", conflictErr.Type)
	assert.Equal(t, http.StatusConflict, conflictErr.Status)
	assert.Equal(t, "e_dup", conflictErr.EventID)

	close(upstreamReleaseCh)
	_, doneMsg, err := client.ReadMessage()
	require.NoError(t, err)
	assert.Contains(t, string(doneMsg), `"response.completed"`)

	// Turn 2: reuses the locked connection cleanly.
	require.NoError(t, client.WriteMessage(websocket.TextMessage, []byte(`{"type":"response.create","event_id":"e2","stream_id":"s3","model":"gpt-5","input":"turn 2"}`)))
	_, msg2, err := client.ReadMessage()
	require.NoError(t, err)
	assert.Contains(t, string(msg2), `"response.created"`)
	_, doneMsg2, err := client.ReadMessage()
	require.NoError(t, err)
	assert.Contains(t, string(doneMsg2), `"response.completed"`)

	upstreamMu.Lock()
	assert.Equal(t, 2, upstreamCreates)
	upstreamMu.Unlock()

	// Verify real non-zero wallet and token billing happened once per turn (2 * 5000 = 10000).
	var updatedUser model.User
	require.NoError(t, db.First(&updatedUser, 1).Error)
	assert.Equal(t, 90000, updatedUser.Quota)
	var updatedToken model.Token
	require.NoError(t, db.First(&updatedToken, 1).Error)
	assert.Equal(t, 90000, updatedToken.RemainQuota)

	// Policy close via wsmanager closes the active WebSocket connection cleanly.
	closed := wsmanager.CloseChannel(ch.Id, "channel disabled")
	assert.Equal(t, 1, closed)
	_, _, readErr := client.ReadMessage()
	require.Error(t, readErr)
	assert.True(t, websocket.IsCloseError(readErr, websocket.ClosePolicyViolation))
}

func TestRedactResponsesWSErrorBody(t *testing.T) {
	raw := []byte(`{"type":"error","error":{"type":"server_error","message":"Post \"http://127.0.0.1:8080/v1/responses\": dial tcp 127.0.0.1:8080: connect: connection refused"}}`)
	redacted := string(redactResponsesWSErrorBody(raw))
	assert.NotContains(t, redacted, "127.0.0.1:8080")
	assert.Contains(t, redacted, common.NetworkErrorMessage)
	assert.Contains(t, redacted, `"type":"error"`)

	failedRaw := []byte(`{"type":"response.failed","response":{"id":"resp_1","status":"failed","error":{"code":"server_error","message":"dial tcp 10.0.0.5:443: i/o timeout"}}}`)
	failedRedacted := string(redactResponsesWSErrorBody(failedRaw))
	assert.NotContains(t, failedRedacted, "10.0.0.5:443")
	assert.Contains(t, failedRedacted, common.NetworkErrorMessage)
	assert.Contains(t, failedRedacted, `"id":"resp_1"`)
}

func TestResponsesWebSocketRouteLineRevocationAndRetryPricing(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(t, db.AutoMigrate(
		&model.Channel{}, &model.Ability{}, &model.User{}, &model.Token{}, &model.UserSubscription{},
		&model.Log{}, &model.QuotaData{}, &model.RouteSlot{}, &model.RouteLine{}, &model.RouteLineUserAccess{},
		&model.ChannelRouteBinding{}, &model.RouteLineModelPrice{}, &model.ApiKeyRouteOverride{},
		&model.RouteSwitchOverride{}, &model.RouteSwitchRule{}, &model.UserRouteRatio{}, &model.UserRouteRatioMeta{},
	))
	require.NoError(t, db.Create(&model.User{Id: 2, Username: "ws-route-user", Quota: 100000, Status: common.UserStatusEnabled}).Error)
	require.NoError(t, db.Create(&model.Token{Id: 2, UserId: 2, Key: "ws-route-token", Name: "ws-route", RemainQuota: 100000, Status: common.TokenStatusEnabled}).Error)

	prevDB := model.DB
	prevLogDB := model.LOG_DB
	prevMemCache := common.MemoryCacheEnabled
	prevCountToken := constant.CountToken
	prevLogConsume := common.LogConsumeEnabled
	oldModelPrices := ratio_setting.ModelPrice2JSONString()
	model.DB = db
	model.LOG_DB = db
	common.MemoryCacheEnabled = false
	constant.CountToken = false
	common.LogConsumeEnabled = false
	require.NoError(t, ratio_setting.UpdateModelPriceByJSONString(`{"gpt-5":0.01}`))
	t.Cleanup(func() {
		model.DB = prevDB
		model.LOG_DB = prevLogDB
		common.MemoryCacheEnabled = prevMemCache
		constant.CountToken = prevCountToken
		common.LogConsumeEnabled = prevLogConsume
		_ = ratio_setting.UpdateModelPriceByJSONString(oldModelPrices)
	})

	upgrader := websocket.Upgrader{CheckOrigin: func(*http.Request) bool { return true }}
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		conn, err := upgrader.Upgrade(w, r, nil)
		if err != nil {
			return
		}
		defer conn.Close()
		for {
			_, _, err := conn.ReadMessage()
			if err != nil {
				return
			}
			_ = conn.WriteJSON(map[string]any{
				"type":     "response.created",
				"response": map[string]any{"id": "resp_rl_1", "status": "in_progress"},
			})
			_ = conn.WriteJSON(map[string]any{
				"type": "response.completed",
				"response": map[string]any{
					"id":     "resp_rl_1",
					"status": "completed",
					"usage":  map[string]any{"input_tokens": 10, "output_tokens": 5, "total_tokens": 15},
				},
			})
		}
	}))
	defer upstream.Close()

	baseURL := upstream.URL
	wsSetting := `{"responses_websocket_enabled":true}`
	ch := &model.Channel{
		Id:      910,
		Type:    constant.ChannelTypeOpenAI,
		Key:     "sk-rl-upstream",
		Status:  common.ChannelStatusEnabled,
		Name:    "ws-route-ch",
		BaseURL: &baseURL,
		Models:  "gpt-5",
		Group:   "default",
		Setting: &wsSetting,
	}
	require.NoError(t, db.Create(ch).Error)

	slot := &model.RouteSlot{Id: 20, Code: "ws-slot", Name: "ws-slot", Enabled: true}
	require.NoError(t, db.Create(slot).Error)
	slotID := slot.Id
	line := &model.RouteLine{Id: 21, Code: "ws-line", Name: "ws-line", SlotId: &slotID, Enabled: true}
	require.NoError(t, db.Create(line).Error)
	require.NoError(t, db.Model(slot).Update("default_route_line_id", line.Id).Error)
	binding := &model.ChannelRouteBinding{RouteLineId: line.Id, ChannelId: ch.Id, Enabled: true}
	require.NoError(t, db.Create(binding).Error)
	// Route-line per-request override price: $0.02 = 10000 quota (double the global $0.01).
	routePrice := 0.02
	require.NoError(t, db.Create(&model.RouteLineModelPrice{
		RouteLineId:     line.Id,
		ModelName:       "gpt-5",
		Enabled:         true,
		BillingMode:     model.RouteLineBillingModePerRequest,
		PerRequestPrice: &routePrice,
	}).Error)

	gin.SetMode(gin.TestMode)
	gateway := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		conn, err := upgrader.Upgrade(w, r, nil)
		if err != nil {
			return
		}
		defer conn.Close()
		c, _ := gin.CreateTestContext(httptest.NewRecorder())
		c.Request = r
		c.Set(common.RequestIdKey, "req-ws-rl")
		runner := func(req *http.Request, requestID string, handle func(*gin.Context) *types.NewAPIError) *types.NewAPIError {
			callCtx, _ := gin.CreateTestContext(httptest.NewRecorder())
			callCtx.Request = req
			callCtx.Set(common.RequestIdKey, requestID)
			callCtx.Set("id", 2)
			callCtx.Set("token_id", 2)
			callCtx.Set("token_key", "ws-route-token")
			callCtx.Set("token_quota", 100000)
			callCtx.Set("group", "default")
			common.SetContextKey(callCtx, constant.ContextKeyTokenId, 2)
			common.SetContextKey(callCtx, constant.ContextKeyUsingGroup, "default")
			common.SetContextKey(callCtx, constant.ContextKeyUserGroup, "default")
			return handle(callCtx)
		}
		_ = ResponsesWebSocketHelper(c, conn, runner)
	}))
	defer gateway.Close()

	wsURL := "ws" + strings.TrimPrefix(gateway.URL, "http") + "/v1/responses"
	client, _, err := websocket.DefaultDialer.Dial(wsURL, nil)
	require.NoError(t, err)
	defer client.Close()
	require.NoError(t, client.SetReadDeadline(time.Now().Add(5*time.Second)))

	// Turn 1: succeeds on the route line and charges the route-line price (10000 quota, not global 5000).
	require.NoError(t, client.WriteMessage(websocket.TextMessage, []byte(`{"type":"response.create","event_id":"rl1","model":"gpt-5","input":"turn 1"}`)))
	_, msg, err := client.ReadMessage()
	require.NoError(t, err)
	assert.Contains(t, string(msg), `"response.created"`)
	_, doneMsg, err := client.ReadMessage()
	require.NoError(t, err)
	assert.Contains(t, string(doneMsg), `"response.completed"`)

	var userAfterTurn1 model.User
	require.NoError(t, db.First(&userAfterTurn1, 2).Error)
	assert.Equal(t, 90000, userAfterTurn1.Quota, "Turn 1 must charge route-line price (10000)")

	// Revoke exclusive access grant on the route line; Turn 2 must fail and charge 0.
	require.NoError(t, db.Model(line).Update("access_mode", model.RouteLineAccessModeExclusive).Error)
	require.NoError(t, client.WriteMessage(websocket.TextMessage, []byte(`{"type":"response.create","event_id":"rl_acl","model":"gpt-5","input":"turn acl"}`)))
	_, aclErrMsg, err := client.ReadMessage()
	require.NoError(t, err)
	var wsAclErr responsesWSErrorEvent
	require.NoError(t, common.Unmarshal(aclErrMsg, &wsAclErr))
	assert.Equal(t, "error", wsAclErr.Type)
	assert.Equal(t, http.StatusForbidden, wsAclErr.Status)

	var userAfterAclRevoke model.User
	require.NoError(t, db.First(&userAfterAclRevoke, 2).Error)
	assert.Equal(t, 90000, userAfterAclRevoke.Quota, "Rejected Turn after ACL revocation must not deduct quota")

	// Restore public access, open a fresh WebSocket session, establish Turn 1, then revoke channel binding.
	require.NoError(t, db.Model(line).Update("access_mode", model.RouteLineAccessModePublic).Error)
	client2, _, err := websocket.DefaultDialer.Dial(wsURL, nil)
	require.NoError(t, err)
	defer client2.Close()
	require.NoError(t, client2.SetReadDeadline(time.Now().Add(5*time.Second)))

	require.NoError(t, client2.WriteMessage(websocket.TextMessage, []byte(`{"type":"response.create","event_id":"rl1b","model":"gpt-5","input":"turn 1b"}`)))
	_, msg, err = client2.ReadMessage()
	require.NoError(t, err)
	assert.Contains(t, string(msg), `"response.created"`)
	_, doneMsg, err = client2.ReadMessage()
	require.NoError(t, err)
	assert.Contains(t, string(doneMsg), `"response.completed"`)

	require.NoError(t, db.Model(binding).Update("enabled", false).Error)
	require.NoError(t, client2.WriteMessage(websocket.TextMessage, []byte(`{"type":"response.create","event_id":"rl2","model":"gpt-5","input":"turn 2"}`)))
	_, errMsg, err := client2.ReadMessage()
	require.NoError(t, err)
	var wsErr responsesWSErrorEvent
	require.NoError(t, common.Unmarshal(errMsg, &wsErr))
	assert.Equal(t, "error", wsErr.Type)
	assert.Equal(t, http.StatusForbidden, wsErr.Status)

	var userAfterTurn2 model.User
	require.NoError(t, db.First(&userAfterTurn2, 2).Error)
	assert.Equal(t, 80000, userAfterTurn2.Quota, "Rejected Turn 2 must not deduct quota")
}
