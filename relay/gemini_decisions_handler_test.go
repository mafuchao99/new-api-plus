package relay

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
	"github.com/QuantumNous/new-api/dto"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/relay/channel/vertex"
	relaycommon "github.com/QuantumNous/new-api/relay/common"
	relayconstant "github.com/QuantumNous/new-api/relay/constant"
	"github.com/QuantumNous/new-api/service"
	"github.com/QuantumNous/new-api/setting/ratio_setting"
	"github.com/QuantumNous/new-api/types"
	"github.com/gin-gonic/gin"
	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func setupDecisionsTestDB(t *testing.T) *gorm.DB {
	t.Helper()
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(t, db.AutoMigrate(&model.User{}, &model.Token{}, &model.Channel{}, &model.Log{}, &model.QuotaData{}))
	require.NoError(t, db.Create(&model.User{Id: 1, Username: "dec-user", Quota: 10000, Status: common.UserStatusEnabled}).Error)
	require.NoError(t, db.Create(&model.Token{Id: 1, UserId: 1, Key: "dec-token", Name: "dec", RemainQuota: 10000, Status: common.TokenStatusEnabled}).Error)

	prevDB := model.DB
	prevLogDB := model.LOG_DB
	prevLogConsume := common.LogConsumeEnabled
	model.DB = db
	model.LOG_DB = db
	common.LogConsumeEnabled = false
	t.Cleanup(func() {
		model.DB = prevDB
		model.LOG_DB = prevLogDB
		common.LogConsumeEnabled = prevLogConsume
	})
	return db
}

func TestGeminiDecisionsHelperRejectsNonGeminiChannel(t *testing.T) {
	gin.SetMode(gin.TestMode)
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodPost, "/v1beta/decisions", bytes.NewBufferString(`{}`))

	common.SetContextKey(c, constant.ContextKeyChannelType, constant.ChannelTypeOpenAI)
	common.SetContextKey(c, constant.ContextKeyChannelBaseUrl, "https://api.openai.com")
	common.SetContextKey(c, constant.ContextKeyChannelKey, "test-key")

	info := &relaycommon.RelayInfo{
		RelayMode:       relayconstant.RelayModeGeminiDecisions,
		RelayFormat:     types.RelayFormatGeminiDecisions,
		OriginModelName: "gemini-decision-2",
		Request: &dto.GeminiDecisionsRequest{
			Model:     "gemini-decision-2",
			Input:     json.RawMessage(`"hello"`),
			Questions: json.RawMessage(`{"q1":{"type":"noul","instructions":"Is greeting?"}}`),
		},
	}

	apiErr := GeminiDecisionsHelper(c, info)
	require.NotNil(t, apiErr)
	assert.Equal(t, http.StatusBadRequest, apiErr.StatusCode)
	assert.Equal(t, types.ErrorCodeInvalidApiType, apiErr.GetErrorCode())
}

func TestGeminiDecisionsHelperForwardsMappedModelAndSettlesPaidQuota(t *testing.T) {
	gin.SetMode(gin.TestMode)
	service.InitHttpClient()
	db := setupDecisionsTestDB(t)

	type capturedReq struct {
		path   string
		apiKey string
		body   []byte
		err    error
	}
	capturedCh := make(chan capturedReq, 1)

	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, err := io.ReadAll(r.Body)
		capturedCh <- capturedReq{
			path:   r.URL.Path,
			apiKey: r.Header.Get("x-goog-api-key"),
			body:   raw,
			err:    err,
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{
			"answers": {"is_damaged": {"type": "noul", "noul": 0.99, "confidence": 0.98}},
			"usage": {"total_input_tokens": 120, "total_output_tokens": 0, "total_tokens": 120}
		}`))
	}))
	defer upstream.Close()

	clientBody := `{"model":"my-decision-alias","input":"cracked mug","questions":{"is_damaged":{"type":"noul","instructions":"Damaged?"}},"extra_opt":1}`
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodPost, "/v1beta/decisions", bytes.NewBufferString(clientBody))
	c.Request.Header.Set("Content-Type", "application/json")

	common.SetContextKey(c, constant.ContextKeyChannelType, constant.ChannelTypeGemini)
	common.SetContextKey(c, constant.ContextKeyChannelBaseUrl, upstream.URL)
	common.SetContextKey(c, constant.ContextKeyChannelKey, "gemini-secret-key")
	c.Set("model_mapping", `{"my-decision-alias":"gemini-decision-2"}`)

	var req dto.GeminiDecisionsRequest
	require.NoError(t, common.Unmarshal([]byte(clientBody), &req))

	info := &relaycommon.RelayInfo{
		UserId:          1,
		UserQuota:       10000,
		TokenId:         1,
		TokenKey:        "dec-token",
		TokenUnlimited:  true,
		RelayMode:       relayconstant.RelayModeGeminiDecisions,
		RelayFormat:     types.RelayFormatGeminiDecisions,
		OriginModelName: "my-decision-alias",
		Request:         &req,
		Timing:          &relaycommon.RequestTiming{},
		PriceData: types.PriceData{
			ModelRatio:      0.05,
			CompletionRatio: 0,
			ImageRatio:      1,
			CacheRatio:      1,
			GroupRatioInfo:  types.GroupRatioInfo{GroupRatio: 1},
		},
	}

	apiErr := GeminiDecisionsHelper(c, info)
	require.Nil(t, apiErr)

	got := <-capturedCh
	require.NoError(t, got.err)
	var gotBody map[string]any
	require.NoError(t, common.Unmarshal(got.body, &gotBody))
	assert.Equal(t, "/v1beta/decisions", got.path)
	assert.Equal(t, "gemini-secret-key", got.apiKey)
	assert.Equal(t, "gemini-decision-2", gotBody["model"])
	assert.Equal(t, float64(1), gotBody["extra_opt"])
	assert.Equal(t, http.StatusOK, w.Code)
	assert.Contains(t, w.Body.String(), `"is_damaged"`)

	// Verify real paid quota deduction: 120 * 0.05 * 1.0 = 6 quota.
	var user model.User
	require.NoError(t, db.First(&user, 1).Error)
	assert.Equal(t, 6, user.UsedQuota)
	assert.Equal(t, 1, user.RequestCount)
}

func TestGeminiDecisionsHelperFixedPriceAndCachedImageOverlapSettlement(t *testing.T) {
	gin.SetMode(gin.TestMode)
	service.InitHttpClient()

	t.Run("route-line per-request settles configured fixed charge when upstream returns empty usage object", func(t *testing.T) {
		db := setupDecisionsTestDB(t)
		upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"answers":{"q1":{"type":"noul","noul":0.9,"confidence":0.9}},"usage":{}}`))
		}))
		defer upstream.Close()

		body := `{"model":"gemini-decision-2","input":{"type":"image","data":"AAAA"},"questions":{"q1":{"type":"noul","instructions":"?"}}}`
		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		c.Request = httptest.NewRequest(http.MethodPost, "/v1beta/decisions", bytes.NewBufferString(body))
		c.Request.Header.Set("Content-Type", "application/json")

		common.SetContextKey(c, constant.ContextKeyChannelType, constant.ChannelTypeGemini)
		common.SetContextKey(c, constant.ContextKeyChannelBaseUrl, upstream.URL)
		common.SetContextKey(c, constant.ContextKeyChannelKey, "key-fixed")

		var req dto.GeminiDecisionsRequest
		require.NoError(t, common.Unmarshal([]byte(body), &req))
		info := &relaycommon.RelayInfo{
			UserId:          1,
			UserQuota:       10000,
			TokenId:         1,
			TokenKey:        "dec-token",
			TokenUnlimited:  true,
			RelayMode:       relayconstant.RelayModeGeminiDecisions,
			RelayFormat:     types.RelayFormatGeminiDecisions,
			OriginModelName: "gemini-decision-2",
			Request:         &req,
			Timing:          &relaycommon.RequestTiming{},
			PriceData: types.PriceData{
				UsePrice:             true,
				ModelPrice:           0.01, // $0.01 = 5000 quota
				GroupRatioInfo:       types.GroupRatioInfo{GroupRatio: 1},
				RouteLineBillingMode: model.RouteLineBillingModePerRequest,
				RouteLinePrice:       0.01,
			},
		}

		apiErr := GeminiDecisionsHelper(c, info)
		require.Nil(t, apiErr)

		var user model.User
		require.NoError(t, db.First(&user, 1).Error)
		assert.Equal(t, 5000, user.UsedQuota)
		assert.Equal(t, 1, user.RequestCount)
	})

	t.Run("cached image overlap settles 1000 tokens not 1200 at default ratios", func(t *testing.T) {
		db := setupDecisionsTestDB(t)
		upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{
				"answers":{"q1":{"type":"noul","noul":0.9,"confidence":0.9}},
				"usage":{
					"total_input_tokens":1000,
					"total_cached_tokens":200,
					"input_tokens_by_modality":[{"modality":"image","tokens":1000}],
					"cached_tokens_by_modality":[{"modality":"image","tokens":200}],
					"total_output_tokens":0,
					"total_tokens":1000
				}
			}`))
		}))
		defer upstream.Close()

		body := `{"model":"gemini-decision-2","input":{"type":"image","data":"AAAA"},"questions":{"q1":{"type":"noul","instructions":"?"}}}`
		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		c.Request = httptest.NewRequest(http.MethodPost, "/v1beta/decisions", bytes.NewBufferString(body))
		c.Request.Header.Set("Content-Type", "application/json")

		common.SetContextKey(c, constant.ContextKeyChannelType, constant.ChannelTypeGemini)
		common.SetContextKey(c, constant.ContextKeyChannelBaseUrl, upstream.URL)
		common.SetContextKey(c, constant.ContextKeyChannelKey, "key-overlap")

		var req dto.GeminiDecisionsRequest
		require.NoError(t, common.Unmarshal([]byte(body), &req))
		info := &relaycommon.RelayInfo{
			UserId:          1,
			UserQuota:       10000,
			TokenId:         1,
			TokenKey:        "dec-token",
			TokenUnlimited:  true,
			RelayMode:       relayconstant.RelayModeGeminiDecisions,
			RelayFormat:     types.RelayFormatGeminiDecisions,
			OriginModelName: "gemini-decision-2",
			Request:         &req,
			Timing:          &relaycommon.RequestTiming{},
			PriceData: types.PriceData{
				ModelRatio:      0.05,
				CompletionRatio: 0,
				ImageRatio:      1,
				CacheRatio:      1,
				GroupRatioInfo:  types.GroupRatioInfo{GroupRatio: 1},
			},
		}

		apiErr := GeminiDecisionsHelper(c, info)
		require.Nil(t, apiErr)

		// 1000 * 0.05 * 1.0 = 50 quota (would be 60 if 200 cached image tokens were double-counted).
		var user model.User
		require.NoError(t, db.First(&user, 1).Error)
		assert.Equal(t, 50, user.UsedQuota)
	})
}

func TestGeminiDecisionsHelperRetryIsolatesHeadersAndPassThroughContentLength(t *testing.T) {
	gin.SetMode(gin.TestMode)
	service.InitHttpClient()
	setupDecisionsTestDB(t)

	type upstreamAttempt struct {
		apiKey        string
		customHeader  string
		contentLength int64
		bodyLen       int
	}
	attempts := make(chan upstreamAttempt, 2)

	upstreamA := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		attempts <- upstreamAttempt{
			apiKey:        r.Header.Get("x-goog-api-key"),
			customHeader:  r.Header.Get("X-Channel-A"),
			contentLength: r.ContentLength,
			bodyLen:       len(raw),
		}
		w.WriteHeader(http.StatusInternalServerError)
		_, _ = w.Write([]byte(`{"error":{"message":"upstream A temporary error"}}`))
	}))
	defer upstreamA.Close()

	upstreamB := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		attempts <- upstreamAttempt{
			apiKey:        r.Header.Get("x-goog-api-key"),
			customHeader:  r.Header.Get("X-Channel-A"),
			contentLength: r.ContentLength,
			bodyLen:       len(raw),
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"answers":{"q1":{"type":"noul","noul":0.9,"confidence":0.9}},"usage":{"total_input_tokens":20,"total_output_tokens":0,"total_tokens":20}}`))
	}))
	defer upstreamB.Close()

	clientBody := `{"model":"a","input":"hi","questions":{"q1":{"type":"noul","instructions":"?"}}}`
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest(http.MethodPost, "/v1beta/decisions", bytes.NewBufferString(clientBody))
	c.Request.Header.Set("Content-Type", "application/json")
	defer common.CleanupBodyStorage(c)

	var req dto.GeminiDecisionsRequest
	require.NoError(t, common.UnmarshalBodyReusable(c, &req))

	info := &relaycommon.RelayInfo{
		UserId:          1,
		UserQuota:       10000,
		TokenId:         1,
		TokenKey:        "dec-token",
		TokenUnlimited:  true,
		RelayMode:       relayconstant.RelayModeGeminiDecisions,
		RelayFormat:     types.RelayFormatGeminiDecisions,
		OriginModelName: "a",
		Request:         &req,
		Timing:          &relaycommon.RequestTiming{},
		PriceData: types.PriceData{
			FreeModel: true,
		},
	}

	// Attempt 1: Channel A maps short alias "a" -> longer model name and sets custom header + param override.
	common.SetContextKey(c, constant.ContextKeyChannelType, constant.ChannelTypeGemini)
	common.SetContextKey(c, constant.ContextKeyChannelBaseUrl, upstreamA.URL)
	common.SetContextKey(c, constant.ContextKeyChannelKey, "key-A")
	common.SetContextKey(c, constant.ContextKeyChannelHeaderOverride, map[string]interface{}{"X-Channel-A": "secret-A"})
	common.SetContextKey(c, constant.ContextKeyChannelParamOverride, map[string]interface{}{"extra_a": "value-from-channel-a"})
	common.SetContextKey(c, constant.ContextKeyChannelSetting, dto.ChannelSettings{PassThroughBodyEnabled: false})
	c.Set("model_mapping", `{"a":"gemini-decision-2-long-mapped-model"}`)

	errA := GeminiDecisionsHelper(c, info)
	require.NotNil(t, errA)
	attemptA := <-attempts
	assert.Equal(t, "key-A", attemptA.apiKey)
	assert.Equal(t, "secret-A", attemptA.customHeader)
	assert.Greater(t, attemptA.bodyLen, len(clientBody))
	assert.Equal(t, int64(attemptA.bodyLen), attemptA.contentLength)

	// Rewind body storage as controller retry loop does.
	storage, err := common.GetBodyStorage(c)
	require.NoError(t, err)
	c.Request.Body = io.NopCloser(storage)

	// Attempt 2: Channel B uses PassThrough with no overrides and a different key.
	common.SetContextKey(c, constant.ContextKeyChannelType, constant.ChannelTypeGemini)
	common.SetContextKey(c, constant.ContextKeyChannelBaseUrl, upstreamB.URL)
	common.SetContextKey(c, constant.ContextKeyChannelKey, "key-B")
	common.SetContextKey(c, constant.ContextKeyChannelHeaderOverride, map[string]interface{}{})
	common.SetContextKey(c, constant.ContextKeyChannelParamOverride, map[string]interface{}{})
	common.SetContextKey(c, constant.ContextKeyChannelSetting, dto.ChannelSettings{PassThroughBodyEnabled: true})
	c.Set("model_mapping", `{}`)

	errB := GeminiDecisionsHelper(c, info)
	require.Nil(t, errB)
	attemptB := <-attempts
	assert.Equal(t, "key-B", attemptB.apiKey)
	assert.Empty(t, attemptB.customHeader, "Channel A runtime header must not leak to Channel B")
	assert.Equal(t, len(clientBody), attemptB.bodyLen)
	assert.Equal(t, int64(len(clientBody)), attemptB.contentLength, "Pass-through retry must send original body Content-Length")
	assert.Empty(t, info.ParamOverrideAudit)
}

func TestGeminiDecisionEligibilityCatalogAndDefaults(t *testing.T) {
	// Channel path eligibility
	geminiCh := &model.Channel{Type: constant.ChannelTypeGemini}
	openaiCh := &model.Channel{Type: constant.ChannelTypeOpenAI}
	vertexCh := &model.Channel{Type: constant.ChannelTypeVertexAi}
	for _, p := range []string{"/v1beta/decisions", "/v1/decisions", "/v1beta/decisions?key=sk-test"} {
		assert.True(t, model.ChannelSupportsRequestPath(geminiCh, p), "Gemini should support %s", p)
		assert.False(t, model.ChannelSupportsRequestPath(openaiCh, p), "OpenAI must not support %s", p)
		assert.False(t, model.ChannelSupportsRequestPath(vertexCh, p), "Vertex must not support %s", p)
	}

	// Vertex model list must not advertise unsupported decision models.
	vertexModels := (&vertex.Adaptor{}).GetModelList()
	assert.NotContains(t, vertexModels, "gemini-decision-1")
	assert.NotContains(t, vertexModels, "gemini-decision-2")

	// Family predicate, default ratios, and endpoint types.
	assert.True(t, common.IsGeminiDecisionModel("gemini-decision-3"))
	assert.False(t, common.IsGeminiDecisionModel("gemini-decisions-custom-chat"))
	for _, modelName := range []string{"gemini-decision-1", "gemini-decision-2"} {
		ratio, ok := ratio_setting.GetDefaultModelRatioMap()[modelName]
		require.True(t, ok, "expected default ratio for %s", modelName)
		assert.InDelta(t, 0.05, ratio, 1e-9)
		assert.InDelta(t, 0.0, ratio_setting.GetCompletionRatio(modelName), 1e-9)
		assert.Equal(t, []constant.EndpointType{constant.EndpointTypeGeminiDecisions}, common.GetEndpointTypesByChannelType(constant.ChannelTypeGemini, modelName))
	}
}
