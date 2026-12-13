package relay

import (
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
	"github.com/QuantumNous/new-api/dto"
	relaycommon "github.com/QuantumNous/new-api/relay/common"
	relayconstant "github.com/QuantumNous/new-api/relay/constant"
	"github.com/QuantumNous/new-api/service"
	"github.com/QuantumNous/new-api/setting/model_setting"
	"github.com/QuantumNous/new-api/types"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestGPT6OverrideOutboundRequest(t *testing.T) {
	gin.SetMode(gin.TestMode)
	service.InitHttpClient()
	settings := model_setting.GetGlobalSettings()
	policy := settings.ChatCompletionsToResponsesPolicy
	pass := settings.PassThroughRequestEnabled
	settings.PassThroughRequestEnabled = false
	settings.ChatCompletionsToResponsesPolicy.Enabled = false
	t.Cleanup(func() {
		settings.ChatCompletionsToResponsesPolicy = policy
		settings.PassThroughRequestEnabled = pass
	})
	const chat = "/v1/chat/completions"
	const responses = "/v1/responses"
	const sol = "gpt-6-sol"
	const astra = "gpt-6.3-astra"
	const stage = `{"mode":"set_header","path":"X-Stage","value":"ready"}`
	const condition = `"conditions":[{"path":"header_override.x-stage","mode":"full","value":"ready"}]`
	const high = `{"mode":"set","path":"reasoning_effort","value":"high",` + condition + `}`
	const late = `{"mode":"set_header","path":"X-Late","value":"true",` + condition + `}`
	for _, tc := range []struct {
		name, model, effort, override    string
		channelType                      int
		messages, native, noTools, stage bool
		wantPath, wantModel, wantEffort  string
	}{
		{name: "condition before header", model: sol, effort: "none", override: `{"operations":[` + high + `,` + stage + `]}`, stage: true, wantPath: chat, wantModel: sol, wantEffort: "none"},
		{name: "condition after header", model: sol, effort: "none", override: `{"operations":[` + stage + `,` + high + `]}`, stage: true, wantPath: responses, wantModel: sol, wantEffort: "high"},
		{name: "other Chat model", model: "gpt-4o", noTools: true, override: `{"operations":[` + late + `,` + stage + `]}`, stage: true, wantPath: chat, wantModel: "gpt-4o"},
		{name: "converted max tokens", model: sol, effort: "none", override: `{"operations":[{"mode":"set","path":"reasoning_effort","value":"high","conditions":[{"path":"max_completion_tokens","mode":"full","value":200}]}]}`, wantPath: responses, wantModel: sol, wantEffort: "high"},
		{name: "messages disabled to high", model: sol, messages: true, override: `{"reasoning_effort":"high"}`, wantPath: responses, wantModel: sol, wantEffort: "high"},
		{name: "Codex messages override", channelType: constant.ChannelTypeCodex, model: sol, messages: true, override: `{"reasoning_effort":"high"}`, wantPath: "/backend-api/codex/responses", wantModel: sol, wantEffort: "high"},
		{name: "Azure messages override", channelType: constant.ChannelTypeAzure, model: sol, messages: true, override: `{"reasoning_effort":"high"}`, wantPath: "/openai/v1/responses", wantModel: sol, wantEffort: "high"},
		{name: "sampling after downgrade", model: sol, effort: "high", override: `{"reasoning_effort":"none"}`, wantPath: chat, wantModel: sol, wantEffort: "none"},
		{name: "native sampling after downgrade", model: sol, native: true, effort: "high", override: `{"reasoning":{"effort":"none"}}`, wantPath: responses, wantModel: sol, wantEffort: "none"},
		{name: "chat invalid suffix", model: sol, noTools: true, override: `{"model":"gpt-6.3-astra-none"}`},
		{name: "native invalid suffix", model: astra, native: true, override: `{"model":"gpt-6.3-astra-none"}`},
		{name: "native bad model type", model: astra, native: true, override: `{"model":123,"reasoning":{"effort":"none"}}`},
		{name: "chat empty model", model: sol, override: `{"model":" "}`},
		{name: "tools invalid effort type", model: astra, effort: "high", override: `{"reasoning_effort":123}`},
		{name: "chat invalid effort type", model: astra, noTools: true, override: `{"reasoning_effort":123}`},
		{name: "native max", model: sol, native: true, override: `{"model":"gpt-6.3-astra-max","reasoning":{"extension":"kept"}}`, wantPath: responses, wantModel: astra, wantEffort: "max"},
		{name: "chat max", model: sol, noTools: true, override: `{"model":"gpt-6.3-astra-max"}`, wantPath: chat, wantModel: astra, wantEffort: "max"},
		{name: "explicit beats suffix", model: sol, effort: "high", override: `{"model":"gpt-6.3-astra-none"}`, wantPath: responses, wantModel: astra, wantEffort: "high"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			type captured struct {
				path   string
				header http.Header
				data   []byte
			}
			requests := make(chan captured, 4)
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				data, err := io.ReadAll(r.Body)
				assert.NoError(t, err)
				requests <- captured{r.URL.Path, r.Header.Clone(), data}
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(http.StatusBadRequest)
				_, _ = w.Write([]byte(`{"error":{"type":"capture","message":"captured"}}`))
			}))
			defer srv.Close()
			info := &relaycommon.RelayInfo{OriginModelName: tc.model, RelayMode: relayconstant.RelayModeChatCompletions, RelayFormat: types.RelayFormatOpenAI, RequestURLPath: chat}
			handler := TextHelper
			switch {
			case tc.messages:
				var req dto.ClaudeRequest
				require.NoError(t, common.UnmarshalJsonStr(`{"model":"gpt-6-sol","max_tokens":200,"messages":[{"role":"user","content":"hi"}],"thinking":{"type":"disabled"},"tools":[{"name":"ping","input_schema":{"type":"object"}}]}`, &req))
				info.Request, info.RequestURLPath, info.RelayFormat, handler = &req, "/v1/messages", types.RelayFormatClaude, ClaudeHelper
			case tc.native:
				var req dto.OpenAIResponsesRequest
				require.NoError(t, common.UnmarshalJsonStr(`{"model":"`+tc.model+`","input":"hi","temperature":0,"top_p":0.6}`, &req))
				if tc.effort != "" {
					req.Reasoning = &dto.Reasoning{Effort: tc.effort}
				}
				info.Request, info.RequestURLPath, info.RelayFormat, handler = &req, responses, types.RelayFormatOpenAIResponses, ResponsesHelper
				info.RelayMode = relayconstant.RelayModeResponses
			default:
				var req dto.GeneralOpenAIRequest
				require.NoError(t, common.UnmarshalJsonStr(`{"model":"`+tc.model+`","messages":[{"role":"user","content":"hi"}],"max_tokens":200,"temperature":0,"top_p":0.6,"tools":[{"type":"function","function":{"name":"ping","parameters":{"type":"object"}}}]}`, &req))
				req.ReasoningEffort = tc.effort
				if tc.noTools {
					req.Tools = nil
				}
				info.Request = &req
			}
			c, _ := gin.CreateTestContext(httptest.NewRecorder())
			c.Request = httptest.NewRequest(http.MethodPost, info.RequestURLPath, nil)
			var override map[string]any
			require.NoError(t, common.UnmarshalJsonStr(tc.override, &override))
			channelType := tc.channelType
			if channelType == 0 {
				channelType = constant.ChannelTypeOpenAI
			}
			common.SetContextKey(c, constant.ContextKeyChannelType, channelType)
			common.SetContextKey(c, constant.ContextKeyChannelId, 1)
			common.SetContextKey(c, constant.ContextKeyChannelBaseUrl, srv.URL)
			common.SetContextKey(c, constant.ContextKeyChannelKey, "test")
			if channelType == constant.ChannelTypeCodex {
				common.SetContextKey(c, constant.ContextKeyChannelKey, `{"access_token":"test","account_id":"acct"}`)
			}
			common.SetContextKey(c, constant.ContextKeyOriginalModel, tc.model)
			common.SetContextKey(c, constant.ContextKeyChannelParamOverride, override)
			apiErr := handler(c, info)
			require.NotNil(t, apiErr)
			assert.Equal(t, tc.model, info.OriginModelName)
			if tc.wantPath == "" {
				assert.Empty(t, requests)
				assert.Equal(t, http.StatusBadRequest, apiErr.StatusCode)
				assert.True(t, types.IsSkipRetryError(apiErr))
				return
			}
			require.Len(t, requests, 1, apiErr.Error())
			got := <-requests
			assert.Equal(t, tc.wantPath, got.path)
			assert.Empty(t, got.header.Get("X-Late"))
			if tc.stage {
				assert.Equal(t, "ready", got.header.Get("X-Stage"))
			}
			var body map[string]any
			require.NoError(t, common.Unmarshal(got.data, &body))
			assert.Equal(t, tc.wantModel, body["model"])
			assert.Equal(t, tc.wantModel, info.UpstreamModelName)
			assert.Equal(t, tc.wantEffort, info.ReasoningEffort)
			if !tc.noTools && !tc.native {
				assert.Len(t, body["tools"], 1)
			}
			if tc.wantPath != chat {
				assert.Contains(t, body, "input")
				r, ok := body["reasoning"].(map[string]any)
				require.True(t, ok)
				assert.Equal(t, tc.wantEffort, r["effort"])
				if tc.native && tc.wantEffort == "max" {
					assert.Equal(t, "kept", r["extension"])
				}
			} else if tc.wantEffort != "" {
				assert.Equal(t, tc.wantEffort, body["reasoning_effort"])
			}
			if tc.wantEffort == "none" {
				assert.Equal(t, 0.0, body["temperature"])
				assert.Equal(t, 0.6, body["top_p"])
			} else if tc.wantEffort != "" {
				assert.NotContains(t, body, "temperature")
				assert.NotContains(t, body, "top_p")
			}
		})
	}
}
