package controller

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/setting/console_setting"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestGetSub2HubEmbedURL(t *testing.T) {
	gin.SetMode(gin.TestMode)

	cs := console_setting.GetConsoleSetting()
	origEnabled := cs.Sub2HubEnabled
	origURL := cs.Sub2HubUrl
	origSecret := cs.Sub2HubEmbedSecret
	t.Cleanup(func() {
		cs.Sub2HubEnabled = origEnabled
		cs.Sub2HubUrl = origURL
		cs.Sub2HubEmbedSecret = origSecret
	})

	type embedResp struct {
		Success bool   `json:"success"`
		Message string `json:"message"`
		Data    struct {
			URL           string `json:"url"`
			Origin        string `json:"origin"`
			Authenticated bool   `json:"authenticated"`
			ExpiresAt     int64  `json:"expires_at"`
		} `json:"data"`
	}

	callHandler := func(query string, uid int, role int) embedResp {
		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		c.Request = httptest.NewRequest(http.MethodGet, "/api/sub2-hub/embed-url"+query, nil)
		c.Set("id", uid)
		c.Set("role", role)
		GetSub2HubEmbedURL(c)
		require.Equal(t, http.StatusOK, w.Code)
		var resp embedResp
		require.NoError(t, common.Unmarshal(w.Body.Bytes(), &resp))
		return resp
	}

	t.Run("disabled returns failure", func(t *testing.T) {
		cs.Sub2HubEnabled = false
		cs.Sub2HubUrl = "https://hub.juaihub.cn"
		cs.Sub2HubEmbedSecret = ""

		resp := callHandler("", 7, common.RoleCommonUser)
		assert.False(t, resp.Success)
		assert.NotEmpty(t, resp.Message)
	})

	t.Run("public mode without secret builds embedded url and sanitizes theme", func(t *testing.T) {
		cs.Sub2HubEnabled = true
		cs.Sub2HubUrl = "https://hub.juaihub.cn"
		cs.Sub2HubEmbedSecret = ""

		resp := callHandler("?theme=invalid", 7, common.RoleCommonUser)
		require.True(t, resp.Success)
		assert.False(t, resp.Data.Authenticated)
		assert.Zero(t, resp.Data.ExpiresAt)
		assert.Equal(t, "https://hub.juaihub.cn", resp.Data.Origin)

		parsed, err := url.Parse(resp.Data.URL)
		require.NoError(t, err)
		assert.Equal(t, "embedded", parsed.Query().Get("ui_mode"))
		assert.Equal(t, "light", parsed.Query().Get("theme"))
		assert.Empty(t, parsed.Query().Get("embed_token"))
	})

	t.Run("authenticated mode signs valid HMAC embed_token compatible with sub2-hub", func(t *testing.T) {
		secret := "super-secret-embed-key-for-testing"
		cs.Sub2HubEnabled = true
		cs.Sub2HubUrl = "https://hub.juaihub.cn/"
		cs.Sub2HubEmbedSecret = secret

		before := time.Now().UTC().Unix()
		resp := callHandler("?theme=dark", 42, common.RoleAdminUser)
		require.True(t, resp.Success)
		assert.True(t, resp.Data.Authenticated)
		assert.Equal(t, "https://hub.juaihub.cn", resp.Data.Origin)
		assert.Greater(t, resp.Data.ExpiresAt, before)

		parsed, err := url.Parse(resp.Data.URL)
		require.NoError(t, err)
		assert.Equal(t, "embedded", parsed.Query().Get("ui_mode"))
		assert.Equal(t, "dark", parsed.Query().Get("theme"))

		token := parsed.Query().Get("embed_token")
		parts := strings.Split(token, ".")
		require.Len(t, parts, 2)

		mac := hmac.New(sha256.New, []byte(secret))
		mac.Write([]byte(parts[0]))
		expectedSig := base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
		assert.Equal(t, expectedSig, parts[1])

		payloadBytes, err := base64.RawURLEncoding.DecodeString(parts[0])
		require.NoError(t, err)
		var claims sub2HubEmbedClaims
		require.NoError(t, common.Unmarshal(payloadBytes, &claims))
		assert.Equal(t, int64(42), claims.UserID)
		assert.Equal(t, "admin", claims.Role)
		assert.Equal(t, resp.Data.ExpiresAt, claims.Exp)
	})
}
