package router

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/QuantumNous/new-api/common"
	"github.com/gin-contrib/sessions"
	"github.com/gin-contrib/sessions/cookie"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestRouteSwitchRuleEndpointsRequireAdmin(t *testing.T) {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.Use(sessions.Sessions("route-switch-test", cookie.NewStore([]byte("route-switch-test-secret"))))
	r.Use(func(c *gin.Context) {
		role := common.RoleCommonUser
		if c.GetHeader("Test-Role") == "admin" {
			role = common.RoleAdminUser
		}
		session := sessions.Default(c)
		session.Set("username", "test-user")
		session.Set("role", role)
		session.Set("id", 1)
		session.Set("status", common.UserStatusEnabled)
		c.Next()
	})
	SetApiRouter(r)

	for _, route := range []struct{ method, path string }{
		{http.MethodGet, "/"},
		{http.MethodGet, "/options"},
		{http.MethodGet, "/records"},
		{http.MethodPost, "/records/1/restore"},
		{http.MethodPost, "/simulate"},
		{http.MethodPost, "/"},
		{http.MethodPut, "/1"},
		{http.MethodPatch, "/1/enabled"},
		{http.MethodDelete, "/1"},
	} {
		t.Run(route.method+" "+route.path, func(t *testing.T) {
			w := httptest.NewRecorder()
			request := httptest.NewRequest(route.method, "/api/route-switch-rules"+route.path, strings.NewReader("{}"))
			request.Header.Set("New-Api-User", "1")
			r.ServeHTTP(w, request)
			require.NotEqual(t, http.StatusNotFound, w.Code)
			var response struct {
				Success bool `json:"success"`
				Data    any  `json:"data"`
			}
			require.NoError(t, common.Unmarshal(w.Body.Bytes(), &response))
			assert.False(t, response.Success)
			assert.Nil(t, response.Data)
			assert.Empty(t, w.Header().Get("Auth-Version"))
		})
	}

	w := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodGet, "/api/route-switch-rules/records?status=invalid", nil)
	request.Header.Set("New-Api-User", "1")
	request.Header.Set("Test-Role", "admin")
	r.ServeHTTP(w, request)
	assert.NotEmpty(t, w.Header().Get("Auth-Version"))
	assert.Contains(t, w.Body.String(), "invalid route switch status")
}
