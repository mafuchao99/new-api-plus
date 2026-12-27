package helper

import (
	"bytes"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/QuantumNous/new-api/dto"
	relaycommon "github.com/QuantumNous/new-api/relay/common"
	"github.com/QuantumNous/new-api/types"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestGetAndValidateGeminiDecisionsRequest(t *testing.T) {
	gin.SetMode(gin.TestMode)

	tests := []struct {
		name    string
		body    string
		wantErr string
	}{
		{
			name: "valid string input",
			body: `{"model":"gemini-decision-2","input":"hello","questions":{"q1":{"type":"noul","instructions":"Is greeting?"}}}`,
		},
		{
			name: "valid single object input",
			body: `{"model":"gemini-decision-2","input":{"type":"image","mime_type":"image/png","data":"AAAA"},"questions":{"q1":{"type":"noul","instructions":"Has mug?"}}}`,
		},
		{
			name: "valid multimodal array input",
			body: `{"model":"gemini-decision-2","input":[{"type":"text","text":"hello"}],"questions":{"q1":{"type":"choice","instructions":"Pick","criteria":{"a":"opt a","b":"opt b"}}}}`,
		},
		{
			name:    "missing model",
			body:    `{"input":"hello","questions":{"q1":{"type":"noul","instructions":"?"}}}`,
			wantErr: "model is required",
		},
		{
			name:    "missing input",
			body:    `{"model":"gemini-decision-2","questions":{"q1":{"type":"noul","instructions":"?"}}}`,
			wantErr: "input is required",
		},
		{
			name:    "null input",
			body:    `{"model":"gemini-decision-2","input":null,"questions":{"q1":{"type":"noul","instructions":"?"}}}`,
			wantErr: "input must be a string, object, or non-empty array",
		},
		{
			name:    "boolean input rejected",
			body:    `{"model":"gemini-decision-2","input":true,"questions":{"q1":{"type":"noul","instructions":"?"}}}`,
			wantErr: "input must be a string, object, or non-empty array",
		},
		{
			name:    "empty array input rejected",
			body:    `{"model":"gemini-decision-2","input":[],"questions":{"q1":{"type":"noul","instructions":"?"}}}`,
			wantErr: "input array must be non-empty",
		},
		{
			name:    "empty questions object",
			body:    `{"model":"gemini-decision-2","input":"hello","questions":{}}`,
			wantErr: "questions must be a non-empty JSON object",
		},
		{
			name:    "questions not object",
			body:    `{"model":"gemini-decision-2","input":"hello","questions":["q1"]}`,
			wantErr: "questions must be a non-empty JSON object",
		},
		{
			name:    "question entry not object",
			body:    `{"model":"gemini-decision-2","input":"hello","questions":{"q1":"bad"}}`,
			wantErr: "each entry in questions must be a JSON object",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			w := httptest.NewRecorder()
			c, _ := gin.CreateTestContext(w)
			c.Request = httptest.NewRequest(http.MethodPost, "/v1beta/decisions", bytes.NewBufferString(tc.body))
			c.Request.Header.Set("Content-Type", "application/json")

			req, err := GetAndValidateRequest(c, types.RelayFormatGeminiDecisions)
			if tc.wantErr != "" {
				require.Error(t, err)
				assert.Contains(t, err.Error(), tc.wantErr)
				var apiErr *types.NewAPIError
				require.True(t, errors.As(err, &apiErr), "validation error should carry explicit HTTP 400 status")
				assert.Equal(t, http.StatusBadRequest, apiErr.StatusCode)
				return
			}
			require.NoError(t, err)
			decisionsReq, ok := req.(*dto.GeminiDecisionsRequest)
			require.True(t, ok)
			assert.Equal(t, "gemini-decision-2", decisionsReq.Model)
		})
	}
}

func TestTieredPreConsumeSkipsDefaultCompletionReservationForDecisions(t *testing.T) {
	gin.SetMode(gin.TestMode)

	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodPost, "/v1beta/decisions", bytes.NewBufferString(`{"model":"gemini-decision-2"}`))
	c.Request.Header.Set("Content-Type", "application/json")

	info := &relaycommon.RelayInfo{
		OriginModelName: "gemini-decision-2",
		RelayFormat:     types.RelayFormatGeminiDecisions,
	}
	priceData, err := modelPriceHelperTiered(c, info, 1000, &types.TokenCountMeta{}, types.GroupRatioInfo{GroupRatio: 1.0}, nil, "p * 0.1 + c * 10.0")
	require.NoError(t, err)
	// 1000 * 0.1 / 1_000_000 * 500_000 = 50 quota; must NOT add 8192 * 10.0 completion tokens.
	assert.Equal(t, 50, priceData.QuotaToPreConsume)
}
