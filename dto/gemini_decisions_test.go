package dto

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/QuantumNous/new-api/common"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestGeminiDecisionsRequestRoundTripAndModelRewrite(t *testing.T) {
	rawJSON := `{
		"model": "gemini-decision-1",
		"input": [{"type": "text", "text": "Cracked mug"}, {"type": "image", "mime_type": "image/png", "data": "AAAA"}],
		"questions": {"is_damaged": {"type": "noul", "instructions": "Did it arrive damaged?"}},
		"custom_flag": true
	}`

	var req GeminiDecisionsRequest
	require.NoError(t, common.Unmarshal([]byte(rawJSON), &req))
	assert.Equal(t, "gemini-decision-1", req.Model)

	copied := req
	copied.SetModelName("gemini-decision-2")

	// Original must remain unchanged.
	assert.Equal(t, "gemini-decision-1", req.Model)

	encoded, err := common.Marshal(&copied)
	require.NoError(t, err)

	var decoded map[string]any
	require.NoError(t, common.Unmarshal(encoded, &decoded))
	assert.Equal(t, "gemini-decision-2", decoded["model"])
	assert.Equal(t, true, decoded["custom_flag"])
	assert.NotNil(t, decoded["input"])
	assert.NotNil(t, decoded["questions"])
}

func TestGeminiDecisionsRequestTokenMetaAndStream(t *testing.T) {
	gin.SetMode(gin.TestMode)
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	c.Request = httptest.NewRequest(http.MethodPost, "/v1beta/decisions?alt=sse", nil)

	var textReq GeminiDecisionsRequest
	require.NoError(t, common.Unmarshal([]byte(`{
		"model": "gemini-decision-2",
		"input": "The mug arrived cracked.",
		"questions": {"is_damaged": {"type": "noul", "instructions": "Damaged?"}}
	}`), &textReq))

	assert.False(t, textReq.IsStream(c))
	meta := textReq.GetTokenCountMeta()
	require.NotNil(t, meta)
	assert.Contains(t, meta.CombineText, "The mug arrived cracked.")
	assert.Contains(t, meta.CombineText, "Damaged?")

	var multimodalArrayReq GeminiDecisionsRequest
	require.NoError(t, common.Unmarshal([]byte(`{
		"model": "gemini-decision-2",
		"input": [{"type": "text", "text": "Inspect image"}, {"type": "image", "data": "BASE64DATA"}],
		"questions": {"q1": {"type": "noul", "instructions": "Has defect?"}}
	}`), &multimodalArrayReq))

	mmMeta := multimodalArrayReq.GetTokenCountMeta()
	require.NotNil(t, mmMeta)
	assert.Contains(t, mmMeta.CombineText, "Inspect image")
	assert.NotContains(t, mmMeta.CombineText, "BASE64DATA")

	// Single-object media input must not dump raw base64 into CombineText.
	var singleObjMediaReq GeminiDecisionsRequest
	require.NoError(t, common.Unmarshal([]byte(`{
		"model": "gemini-decision-2",
		"input": {"type": "image", "mime_type": "image/png", "data": "HUGEBASE64PAYLOAD"},
		"questions": {"q1": {"type": "noul", "instructions": "Has defect?"}}
	}`), &singleObjMediaReq))

	objMeta := singleObjMediaReq.GetTokenCountMeta()
	require.NotNil(t, objMeta)
	assert.NotContains(t, objMeta.CombineText, "HUGEBASE64PAYLOAD")
	assert.Contains(t, objMeta.CombineText, "Has defect?")

	var singleObjTextReq GeminiDecisionsRequest
	require.NoError(t, common.Unmarshal([]byte(`{
		"model": "gemini-decision-2",
		"input": {"type": "text", "text": "Single object caption"},
		"questions": {"q1": {"type": "noul", "instructions": "Valid?"}}
	}`), &singleObjTextReq))

	objTextMeta := singleObjTextReq.GetTokenCountMeta()
	require.NotNil(t, objTextMeta)
	assert.Contains(t, objTextMeta.CombineText, "Single object caption")
}
