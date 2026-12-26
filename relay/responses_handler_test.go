package relay

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
	"github.com/QuantumNous/new-api/dto"
	openaichannel "github.com/QuantumNous/new-api/relay/channel/openai"
	relaycommon "github.com/QuantumNous/new-api/relay/common"
	relayconstant "github.com/QuantumNous/new-api/relay/constant"
	"github.com/QuantumNous/new-api/service"
	"github.com/QuantumNous/new-api/types"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestConvertResponsesCompactionRequestPreservesCodexFields(t *testing.T) {
	reasoning := &dto.Reasoning{Effort: "high"}
	req := &dto.OpenAIResponsesCompactionRequest{
		Model:                "gpt-5.6",
		Input:                []byte(`[{"role":"user","content":"test"}]`),
		Instructions:         []byte(`"follow instructions"`),
		PreviousResponseID:   "resp_123",
		Tools:                []byte(`[{"type":"function","name":"edit_file"}]`),
		ParallelToolCalls:    []byte(`true`),
		Reasoning:            reasoning,
		ServiceTier:          "priority",
		PromptCacheKey:       []byte(`"cache-key"`),
		PromptCacheOptions:   []byte(`{"mode":"extended"}`),
		PromptCacheRetention: []byte(`"24h"`),
		Text:                 []byte(`{"verbosity":"low"}`),
	}

	converted := convertResponsesCompactionRequest(req, true)

	require.NotNil(t, converted)
	assert.Equal(t, req.Model, converted.Model)
	assert.Equal(t, req.Input, converted.Input)
	assert.Equal(t, req.Instructions, converted.Instructions)
	assert.Equal(t, req.PreviousResponseID, converted.PreviousResponseID)
	assert.Equal(t, req.Tools, converted.Tools)
	assert.Equal(t, req.ParallelToolCalls, converted.ParallelToolCalls)
	assert.Same(t, reasoning, converted.Reasoning)
	assert.Equal(t, req.ServiceTier, converted.ServiceTier)
	assert.Equal(t, req.PromptCacheKey, converted.PromptCacheKey)
	assert.Equal(t, req.PromptCacheOptions, converted.PromptCacheOptions)
	assert.Equal(t, req.PromptCacheRetention, converted.PromptCacheRetention)
	assert.Equal(t, req.Text, converted.Text)
}

func TestConvertResponsesCompactionRequestOmitsCodexFieldsForOpenAI(t *testing.T) {
	req := &dto.OpenAIResponsesCompactionRequest{
		Tools:     []byte(`[{"type":"function","name":"edit_file"}]`),
		Reasoning: &dto.Reasoning{Effort: "high"},
		Text:      []byte(`{"verbosity":"low"}`),
	}

	converted := convertResponsesCompactionRequest(req, false)

	assert.Empty(t, converted.Tools)
	assert.Nil(t, converted.Reasoning)
	assert.Empty(t, converted.Text)
}

func TestChatViaResponsesInitializesAndTracksBuiltInSearchCalls(t *testing.T) {
	gin.SetMode(gin.TestMode)
	service.InitHttpClient()
	timeout := constant.StreamingTimeout
	constant.StreamingTimeout = 30
	t.Cleanup(func() { constant.StreamingTimeout = timeout })

	getCount := func(info *relaycommon.RelayInfo, tool string) int {
		if info == nil || info.ResponsesUsageInfo == nil || info.ResponsesUsageInfo.BuiltInTools == nil {
			return 0
		}
		if entry := info.ResponsesUsageInfo.BuiltInTools[tool]; entry != nil {
			return entry.CallCount
		}
		return 0
	}

	tests := []struct {
		name           string
		stream         bool
		statusCode     int
		contentType    string
		upstreamBody   string
		wantErr        bool
		wantWebSearch  int
		wantFileSearch int
		wantNilInfo    bool
	}{
		{
			name:           "non-stream actual web_search_call and file_search_call",
			stream:         false,
			statusCode:     http.StatusOK,
			contentType:    "application/json",
			upstreamBody:   `{"id":"resp_1","model":"gpt-6.3-astra","status":"completed","tools":[{"type":"web_search_preview"},{"type":"file_search"}],"output":[{"type":"web_search_call","id":"ws_1","status":"completed"},{"type":"file_search_call","id":"fs_1","status":"completed"},{"type":"message","role":"assistant","content":[{"type":"output_text","text":"searched"}]}],"usage":{"input_tokens":100,"output_tokens":5,"total_tokens":105}}`,
			wantWebSearch:  1,
			wantFileSearch: 1,
		},
		{
			name:         "non-stream declared tools without actual call",
			stream:       false,
			statusCode:   http.StatusOK,
			contentType:  "application/json",
			upstreamBody: `{"id":"resp_2","model":"gpt-6.3-astra","status":"completed","tools":[{"type":"web_search_preview"},{"type":"file_search"}],"output":[{"type":"message","role":"assistant","content":[{"type":"output_text","text":"direct"}]}],"usage":{"input_tokens":100,"output_tokens":5,"total_tokens":105}}`,
		},
		{
			name:        "stream deduplicates web_search_call across done and completed",
			stream:      true,
			statusCode:  http.StatusOK,
			contentType: "text/event-stream",
			upstreamBody: "" +
				"data: {\"type\":\"response.output_item.added\",\"output_index\":0,\"item\":{\"type\":\"web_search_call\",\"id\":\"ws_1\",\"status\":\"in_progress\"}}\n\n" +
				"data: {\"type\":\"response.output_item.done\",\"output_index\":0,\"item\":{\"type\":\"web_search_call\",\"id\":\"ws_1\",\"status\":\"completed\"}}\n\n" +
				"data: {\"type\":\"response.output_text.delta\",\"delta\":\"searched\"}\n\n" +
				"data: {\"type\":\"response.completed\",\"response\":{\"status\":\"completed\",\"output\":[{\"type\":\"web_search_call\",\"id\":\"ws_1\",\"status\":\"completed\"}],\"usage\":{\"input_tokens\":100,\"output_tokens\":5,\"total_tokens\":105}}}\n\n" +
				"data: [DONE]\n\n",
			wantWebSearch: 1,
		},
		{
			name:         "upstream error restores nil ResponsesUsageInfo",
			stream:       false,
			statusCode:   http.StatusBadGateway,
			contentType:  "application/json",
			upstreamBody: `{"error":{"type":"server_error","message":"upstream down"}}`,
			wantErr:      true,
			wantNilInfo:  true,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				assert.Equal(t, "/v1/responses", r.URL.Path)
				w.Header().Set("Content-Type", tc.contentType)
				w.WriteHeader(tc.statusCode)
				_, _ = w.Write([]byte(tc.upstreamBody))
			}))
			defer srv.Close()

			rec := httptest.NewRecorder()
			c, _ := gin.CreateTestContext(rec)
			c.Request = httptest.NewRequest(http.MethodPost, "/v1/chat/completions", nil)

			info := &relaycommon.RelayInfo{
				RelayFormat:        types.RelayFormatOpenAI,
				RelayMode:          relayconstant.RelayModeChatCompletions,
				IsStream:           tc.stream,
				ShouldIncludeUsage: true,
				OriginModelName:    "gpt-6.3-astra",
				RequestURLPath:     "/v1/chat/completions",
				ChannelMeta: &relaycommon.ChannelMeta{
					ChannelType:       constant.ChannelTypeOpenAI,
					ApiType:           constant.APITypeOpenAI,
					ChannelBaseUrl:    srv.URL,
					ApiKey:            "test-key",
					UpstreamModelName: "gpt-6.3-astra",
				},
			}
			adaptor := &openaichannel.Adaptor{}
			adaptor.Init(info)

			chatJSON := []byte(`{"model":"gpt-6.3-astra","messages":[{"role":"user","content":"search something"}],"tools":[{"type":"web_search_preview"},{"type":"file_search"}]}`)
			if tc.stream {
				chatJSON = []byte(`{"model":"gpt-6.3-astra","stream":true,"messages":[{"role":"user","content":"search something"}],"tools":[{"type":"web_search_preview"},{"type":"file_search"}]}`)
			}

			usage, apiErr := chatJSONViaResponses(c, info, adaptor, chatJSON)
			if tc.wantErr {
				require.NotNil(t, apiErr)
				if tc.wantNilInfo {
					assert.Nil(t, info.ResponsesUsageInfo)
				}
				return
			}
			require.Nil(t, apiErr)
			require.NotNil(t, usage)
			assert.Equal(t, 100, usage.PromptTokens)
			assert.Equal(t, 5, usage.CompletionTokens)
			assert.Equal(t, tc.wantWebSearch, getCount(info, dto.BuildInToolWebSearchPreview))
			assert.Equal(t, tc.wantFileSearch, getCount(info, dto.BuildInToolFileSearch))
		})
	}
}

func TestStripDisabledResponsesStructFieldsMatchesRemoveDisabledFields(t *testing.T) {
	baseReq := func() dto.OpenAIResponsesRequest {
		streamTrue := true
		return dto.OpenAIResponsesRequest{
			Model:            "gpt-6.3-astra",
			Input:            json.RawMessage(`[{"role":"user","content":"hi"}]`),
			ServiceTier:      "priority",
			Store:            json.RawMessage(`false`),
			SafetyIdentifier: json.RawMessage(`"user-1"`),
			Stream:           &streamTrue,
			StreamOptions: &dto.StreamOptions{
				IncludeUsage:       true,
				IncludeObfuscation: true,
			},
		}
	}

	cases := []struct {
		name     string
		settings dto.ChannelOtherSettings
		mut      func(*dto.OpenAIResponsesRequest)
	}{
		{
			name:     "default settings strip service_tier safety_identifier include_obfuscation",
			settings: dto.ChannelOtherSettings{},
		},
		{
			name:     "disable store removes store",
			settings: dto.ChannelOtherSettings{DisableStore: true},
		},
		{
			name: "allow all keeps all fields",
			settings: dto.ChannelOtherSettings{
				AllowServiceTier:        true,
				AllowSafetyIdentifier:   true,
				AllowIncludeObfuscation: true,
			},
		},
		{
			name:     "stream_options removed when only include_obfuscation was set",
			settings: dto.ChannelOtherSettings{},
			mut: func(r *dto.OpenAIResponsesRequest) {
				r.StreamOptions = &dto.StreamOptions{IncludeObfuscation: true}
			},
		},
		{
			name:     "empty stream_options removed when other disabled field triggers filtering",
			settings: dto.ChannelOtherSettings{},
			mut: func(r *dto.OpenAIResponsesRequest) {
				r.StreamOptions = &dto.StreamOptions{}
			},
		},
		{
			name:     "empty stream_options preserved when no disabled field is present",
			settings: dto.ChannelOtherSettings{},
			mut: func(r *dto.OpenAIResponsesRequest) {
				r.ServiceTier = ""
				r.SafetyIdentifier = nil
				r.StreamOptions = &dto.StreamOptions{}
			},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			req := baseReq()
			if tc.mut != nil {
				tc.mut(&req)
			}

			rawBefore, err := common.Marshal(req)
			require.NoError(t, err)
			wantJSON, err := relaycommon.RemoveDisabledFields(rawBefore, tc.settings, false)
			require.NoError(t, err)

			stripped, ok := stripDisabledResponsesStructFields(req, tc.settings)
			require.True(t, ok)
			gotJSON, err := common.Marshal(stripped)
			require.NoError(t, err)
			assert.JSONEq(t, string(wantJSON), string(gotJSON))

			// Pointer form must not mutate original StreamOptions pointer.
			origPtr := baseReq()
			if tc.mut != nil {
				tc.mut(&origPtr)
			}
			origSO := origPtr.StreamOptions
			strippedPtr, ok := stripDisabledResponsesStructFields(&origPtr, tc.settings)
			require.True(t, ok)
			gotPtrJSON, err := common.Marshal(strippedPtr)
			require.NoError(t, err)
			assert.JSONEq(t, string(wantJSON), string(gotPtrJSON))
			if origSO != nil && !tc.settings.AllowIncludeObfuscation && (tc.mut == nil) {
				assert.True(t, origSO.IncludeObfuscation, "original StreamOptions must not be mutated")
			}
		})
	}
}

func TestPrepareResponsesRequestEmptyStreamOptionsKeepOriginAndPassThroughContentLength(t *testing.T) {
	gin.SetMode(gin.TestMode)

	// 1. Empty stream_options without any disabled fields must be preserved so
	// ParamOverride keep_origin:true skips overwriting stream_options.
	rawEmptySO := []byte(`{"model":"gpt-6.3-astra","input":"hi","stream_options":{}}`)
	var req dto.OpenAIResponsesRequest
	require.NoError(t, common.Unmarshal(rawEmptySO, &req))

	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodPost, "/v1/responses", bytes.NewReader(rawEmptySO))
	defer common.CleanupBodyStorage(c)
	common.SetContextKey(c, constant.ContextKeyChannelType, constant.ChannelTypeOpenAI)
	common.SetContextKey(c, constant.ContextKeyOriginalModel, "gpt-6.3-astra")
	common.SetContextKey(c, constant.ContextKeyChannelParamOverride, map[string]any{
		"operations": []any{
			map[string]any{
				"mode":        "set",
				"path":        "stream_options",
				"value":       map[string]any{"include_usage": true},
				"keep_origin": true,
			},
		},
	})

	info := &relaycommon.RelayInfo{
		OriginModelName: "gpt-6.3-astra",
		RelayMode:       relayconstant.RelayModeResponses,
		RelayFormat:     types.RelayFormatOpenAIResponses,
	}

	_, body, closer, apiErr := PrepareResponsesRequest(c, info, &req)
	require.Nil(t, apiErr)
	if closer != nil {
		defer closer.Close()
	}
	var outBytes []byte
	buf := make([]byte, 512)
	for {
		n, rerr := body.Read(buf)
		outBytes = append(outBytes, buf[:n]...)
		if rerr != nil {
			break
		}
	}
	assert.JSONEq(t, string(rawEmptySO), string(outBytes))

	// 2. Switching the same RelayInfo on retry from a normal channel (smaller filtered body)
	// to a PassThrough channel must update UpstreamRequestBodySize to the raw storage size.
	rawRetry := []byte(`{"model":"gpt-6.3-astra","input":"hi","service_tier":"priority"}`)
	var retryReq dto.OpenAIResponsesRequest
	require.NoError(t, common.Unmarshal(rawRetry, &retryReq))
	w2 := httptest.NewRecorder()
	cRetry, _ := gin.CreateTestContext(w2)
	cRetry.Request = httptest.NewRequest(http.MethodPost, "/v1/responses", bytes.NewReader(rawRetry))
	defer common.CleanupBodyStorage(cRetry)
	common.SetContextKey(cRetry, constant.ContextKeyChannelType, constant.ChannelTypeOpenAI)
	common.SetContextKey(cRetry, constant.ContextKeyOriginalModel, "gpt-6.3-astra")

	retryInfo := &relaycommon.RelayInfo{
		OriginModelName: "gpt-6.3-astra",
		RelayMode:       relayconstant.RelayModeResponses,
		RelayFormat:     types.RelayFormatOpenAIResponses,
	}
	_, _, c1, apiErr := PrepareResponsesRequest(cRetry, retryInfo, &retryReq)
	require.Nil(t, apiErr)
	if c1 != nil {
		_ = c1.Close()
	}
	assert.Less(t, retryInfo.UpstreamRequestBodySize, int64(len(rawRetry)))

	// Simulate failover to a PassThrough channel reusing retryInfo.
	common.SetContextKey(cRetry, constant.ContextKeyChannelSetting, dto.ChannelSettings{PassThroughBodyEnabled: true})
	_, ptBody, c2, apiErr := PrepareResponsesRequest(cRetry, retryInfo, &retryReq)
	require.Nil(t, apiErr)
	if c2 != nil {
		_ = c2.Close()
	}
	assert.Equal(t, int64(len(rawRetry)), retryInfo.UpstreamRequestBodySize)
	var ptOut []byte
	for {
		n, rerr := ptBody.Read(buf)
		ptOut = append(ptOut, buf[:n]...)
		if rerr != nil {
			break
		}
	}
	assert.Equal(t, rawRetry, ptOut)
}
