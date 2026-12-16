package middleware

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/model"
	"github.com/gin-gonic/gin"
	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func TestTokenAuthWebSocketSubprotocolHandling(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(t, db.AutoMigrate(&model.Token{}, &model.User{}))

	prevDB := model.DB
	prevRedis := common.RedisEnabled
	prevMemCache := common.MemoryCacheEnabled
	model.DB = db
	common.RedisEnabled = false
	common.MemoryCacheEnabled = false
	t.Cleanup(func() {
		model.DB = prevDB
		common.RedisEnabled = prevRedis
		common.MemoryCacheEnabled = prevMemCache
	})

	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.GET("/v1/responses", TokenAuth(), func(c *gin.Context) {
		c.Status(http.StatusOK)
	})

	t.Run("does not clobber Authorization when subprotocol carries no api key", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/v1/responses", nil)
		req.Header.Set("Authorization", "Bearer sk-original-header-key")
		req.Header.Set("Sec-WebSocket-Protocol", "openai-beta.responses-v1")
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)

		assert.Equal(t, "Bearer sk-original-header-key", req.Header.Get("Authorization"))
	})

	t.Run("extracts api key from openai-insecure-api-key subprotocol", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/v1/responses", nil)
		req.Header.Set("Sec-WebSocket-Protocol", "realtime, openai-insecure-api-key.sk-from-subprotocol, openai-beta.realtime-v1")
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)

		assert.Equal(t, "Bearer sk-from-subprotocol", req.Header.Get("Authorization"))
	})
}
