package relay

import (
	"net/http"
	"net/http/httptest"
	"testing"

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
