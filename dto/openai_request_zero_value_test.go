package dto

import (
	"testing"

	"github.com/QuantumNous/new-api/common"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/tidwall/gjson"
)

func TestGeneralOpenAIRequestPreserveExplicitZeroValues(t *testing.T) {
	raw := []byte(`{
		"model":"gpt-4.1",
		"stream":false,
		"max_tokens":0,
		"max_completion_tokens":0,
		"top_p":0,
		"top_k":0,
		"n":0,
		"frequency_penalty":0,
		"presence_penalty":0,
		"seed":0,
		"logprobs":false,
		"top_logprobs":0,
		"dimensions":0,
		"return_images":false,
		"return_related_questions":false
	}`)

	var req GeneralOpenAIRequest
	err := common.Unmarshal(raw, &req)
	require.NoError(t, err)

	encoded, err := common.Marshal(req)
	require.NoError(t, err)

	require.True(t, gjson.GetBytes(encoded, "stream").Exists())
	require.True(t, gjson.GetBytes(encoded, "max_tokens").Exists())
	require.True(t, gjson.GetBytes(encoded, "max_completion_tokens").Exists())
	require.True(t, gjson.GetBytes(encoded, "top_p").Exists())
	require.True(t, gjson.GetBytes(encoded, "top_k").Exists())
	require.True(t, gjson.GetBytes(encoded, "n").Exists())
	require.True(t, gjson.GetBytes(encoded, "frequency_penalty").Exists())
	require.True(t, gjson.GetBytes(encoded, "presence_penalty").Exists())
	require.True(t, gjson.GetBytes(encoded, "seed").Exists())
	require.True(t, gjson.GetBytes(encoded, "logprobs").Exists())
	require.True(t, gjson.GetBytes(encoded, "top_logprobs").Exists())
	require.True(t, gjson.GetBytes(encoded, "dimensions").Exists())
	require.True(t, gjson.GetBytes(encoded, "return_images").Exists())
	require.True(t, gjson.GetBytes(encoded, "return_related_questions").Exists())
}

func TestOpenAIResponsesRequestPreserveExplicitZeroValues(t *testing.T) {
	raw := []byte(`{
		"model":"gpt-4.1",
		"max_output_tokens":0,
		"max_tool_calls":0,
		"stream":false,
		"top_p":0
	}`)

	var req OpenAIResponsesRequest
	err := common.Unmarshal(raw, &req)
	require.NoError(t, err)

	encoded, err := common.Marshal(req)
	require.NoError(t, err)

	require.True(t, gjson.GetBytes(encoded, "max_output_tokens").Exists())
	require.True(t, gjson.GetBytes(encoded, "max_tool_calls").Exists())
	require.True(t, gjson.GetBytes(encoded, "stream").Exists())
	require.True(t, gjson.GetBytes(encoded, "top_p").Exists())
}

func TestOpenAIResponsesRequestRemoveImageGenerationTool(t *testing.T) {
	req := OpenAIResponsesRequest{
		Tools: []byte(`[
			{"type":"web_search_preview","search_context_size":"low"},
			{"type":"image_generation","size":"1024x1024"},
			{"type":"file_search","vector_store_ids":["vs_123"]}
		]`),
	}

	req.RemoveImageGenerationTool()

	require.Equal(t, 2, int(gjson.GetBytes(req.Tools, "#").Int()))
	require.Equal(t, "web_search_preview", gjson.GetBytes(req.Tools, "0.type").String())
	require.Equal(t, "file_search", gjson.GetBytes(req.Tools, "1.type").String())
	require.Equal(t, "vs_123", gjson.GetBytes(req.Tools, "1.vector_store_ids.0").String())
}

func TestOpenAIResponsesRequestRemoveOnlyImageGenerationTool(t *testing.T) {
	req := OpenAIResponsesRequest{
		Tools: []byte(`[{"type":"image_generation","size":"1024x1024"}]`),
	}

	req.RemoveImageGenerationTool()

	require.Nil(t, req.Tools)
}

func TestRemoveImageGenerationToolFromResponsesJSONPreservesOtherFields(t *testing.T) {
	raw := []byte(`{
		"model":"gpt-4.1",
		"input":"hello",
		"metadata":{"trace_id":"abc"},
		"tools":[
			{"type":"image_generation","quality":"low"},
			{"type":"file_search","vector_store_ids":["vs_123"]}
		]
	}`)

	filtered, changed, err := RemoveImageGenerationToolFromResponsesJSON(raw)
	require.NoError(t, err)
	require.True(t, changed)

	require.Equal(t, "gpt-4.1", gjson.GetBytes(filtered, "model").String())
	require.Equal(t, "hello", gjson.GetBytes(filtered, "input").String())
	require.Equal(t, "abc", gjson.GetBytes(filtered, "metadata.trace_id").String())
	require.Equal(t, 1, int(gjson.GetBytes(filtered, "tools.#").Int()))
	require.Equal(t, "file_search", gjson.GetBytes(filtered, "tools.0.type").String())
	require.Equal(t, "vs_123", gjson.GetBytes(filtered, "tools.0.vector_store_ids.0").String())
}

func TestRemoveImageGenerationToolFromResponsesJSONRemovesEmptyToolsField(t *testing.T) {
	raw := []byte(`{"model":"gpt-4.1","input":"hello","tools":[{"type":"image_generation"}]}`)

	filtered, changed, err := RemoveImageGenerationToolFromResponsesJSON(raw)
	require.NoError(t, err)
	require.True(t, changed)

	require.False(t, gjson.GetBytes(filtered, "tools").Exists())
	require.Equal(t, "gpt-4.1", gjson.GetBytes(filtered, "model").String())
}

func TestGeneralOpenAIRequestGetSystemRoleName(t *testing.T) {
	tests := []struct {
		name  string
		model string
		want  string
	}{
		{name: "o1 uses developer", model: "o1", want: "developer"},
		{name: "o3 family uses developer", model: "o3-mini-high", want: "developer"},
		{name: "o4 family uses developer", model: "o4-mini", want: "developer"},
		{name: "o1 mini stays system", model: "o1-mini", want: "system"},
		{name: "o1 preview stays system", model: "o1-preview", want: "system"},
		{name: "gpt 5 uses developer", model: "gpt-5", want: "developer"},
		{name: "omni is not o series", model: "omni-moderation-latest", want: "system"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			req := GeneralOpenAIRequest{Model: tt.model}

			require.Equal(t, tt.want, req.GetSystemRoleName())
		})
	}
}

func TestResponsesToolHistoryTokenInput(t *testing.T) {
	req := &OpenAIResponsesRequest{Input: []byte(`[
        {"role":"user","content":"go"},
        {"type":"custom_tool_call","name":"exec","input":"text('测试')"},
        {"type":"custom_tool_call_output","output":"tool result"},
        {"type":"function_call","name":"run","arguments":"{\"x\":42}"},
        {"type":"function_call_output","output":[{"type":"input_text","text":"other result"}]}
    ]`)}
	require.Equal(t, "go\nexec\ntext('测试')\ntool result\nrun\n{\"x\":42}\nother result", req.GetTokenCountMeta().CombineText)
}

func TestResponsesRejectsFilteredToolChoice(t *testing.T) {
	for _, choice := range []string{`{"type":"image_generation"}`, `"required"`, `{"type":"allowed_tools","tools":[{"type":"image_generation"}]}`} {
		body := []byte(`{"tools":[{"type":"image_generation"}],"tool_choice":` + choice + `}`)
		var req OpenAIResponsesRequest
		require.NoError(t, common.Unmarshal(body, &req))
		require.ErrorContains(t, req.RemoveImageGenerationTool(), "image_generation")
		_, _, err := RemoveImageGenerationToolFromResponsesJSON(body)
		require.ErrorContains(t, err, "image_generation")
	}
	req := &OpenAIResponsesRequest{Tools: []byte(`[{"type":"image_generation"},{"type":"custom","name":"exec"}]`), ToolChoice: []byte(`"required"`)}
	require.NoError(t, req.RemoveImageGenerationTool())
	require.JSONEq(t, `[{"type":"custom","name":"exec"}]`, string(req.Tools))
	require.Equal(t, `"required"`, string(req.ToolChoice))
}

func TestRemoveImageGenerationToolFromResponsesJSONEdgeCases(t *testing.T) {
	// Fast path: no tools field returns original slice unchanged.
	noTools := []byte(`{"model":"gpt-6.3-astra","input":"hello"}`)
	out, changed, err := RemoveImageGenerationToolFromResponsesJSON(noTools)
	require.NoError(t, err)
	assert.False(t, changed)
	assert.Equal(t, noTools, out)

	// Fast path: tools without image_generation returns original slice unchanged.
	otherTools := []byte(`{"model":"gpt-6.3-astra","tools":[{"type":"function","name":"exec"}]}`)
	out, changed, err = RemoveImageGenerationToolFromResponsesJSON(otherTools)
	require.NoError(t, err)
	assert.False(t, changed)
	assert.Equal(t, otherTools, out)

	// Duplicate tools keys: last tools key wins (matching json.Unmarshal).
	dupTools := []byte(`{"model":"gpt-6.3-astra","tools":[],"tools":[{"type":"image_generation"}]}`)
	out, changed, err = RemoveImageGenerationToolFromResponsesJSON(dupTools)
	require.NoError(t, err)
	assert.True(t, changed)
	assert.False(t, gjson.GetBytes(out, "tools").Exists())

	// Invalid JSON, non-object JSON, and excessive nesting depth still return an error.
	_, _, err = RemoveImageGenerationToolFromResponsesJSON([]byte(`{invalid`))
	require.Error(t, err)
	_, _, err = RemoveImageGenerationToolFromResponsesJSON([]byte(`[]`))
	require.Error(t, err)

	deep := make([]byte, 0, 20_050)
	deep = append(deep, `{"model":"gpt-6.3-astra","input":`...)
	for i := 0; i < 10_001; i++ {
		deep = append(deep, '[')
	}
	for i := 0; i < 10_001; i++ {
		deep = append(deep, ']')
	}
	deep = append(deep, '}')
	_, _, err = RemoveImageGenerationToolFromResponsesJSON(deep)
	require.Error(t, err)
}

func TestMessageSetMediaContentSurvivesDeepCopy(t *testing.T) {
	msg := &Message{Role: "user"}
	msg.SetMediaContent([]MediaContent{
		{Type: ContentTypeText, Text: "hello"},
		{Type: ContentTypeImageURL, ImageUrl: MessageImageUrl{Url: "https://example.com/a.png"}},
	})

	copied, err := common.DeepCopy(msg)
	require.NoError(t, err)
	parsed := copied.ParseContent()
	require.Len(t, parsed, 2)
	assert.Equal(t, "hello", parsed[0].Text)

	// Mutating copied media slice must not mutate original message.
	parsed[0].Text = "mutated"
	assert.Equal(t, "hello", msg.ParseContent()[0].Text)
}
