package controller

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/setting/console_setting"
	"github.com/gin-gonic/gin"
)

const sub2HubEmbedTokenTTL = 2 * time.Hour

type sub2HubEmbedClaims struct {
	UserID int64  `json:"uid"`
	Role   string `json:"role"`
	Exp    int64  `json:"exp"`
}

func signSub2HubEmbedToken(secret string, claims sub2HubEmbedClaims) (string, error) {
	payload, err := common.Marshal(claims)
	if err != nil {
		return "", err
	}
	encodedPayload := base64.RawURLEncoding.EncodeToString(payload)
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(encodedPayload))
	sig := base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
	return encodedPayload + "." + sig, nil
}

// GetSub2HubEmbedURL returns the embedded sub2-hub URL for the authenticated user,
// attaching a short-lived HMAC embed_token when Sub2HubEmbedSecret is configured.
func GetSub2HubEmbedURL(c *gin.Context) {
	cs := console_setting.GetConsoleSetting()
	baseURL := strings.TrimSpace(cs.Sub2HubUrl)
	if !cs.Sub2HubEnabled || baseURL == "" {
		c.JSON(http.StatusOK, gin.H{
			"success": false,
			"message": "线路质量监测未启用或未配置地址",
		})
		return
	}

	if err := console_setting.ValidateSub2HubURL(baseURL); err != nil {
		c.JSON(http.StatusOK, gin.H{
			"success": false,
			"message": err.Error(),
		})
		return
	}

	parsed, err := url.Parse(baseURL)
	if err != nil {
		c.JSON(http.StatusOK, gin.H{
			"success": false,
			"message": "sub2-hub 地址解析失败",
		})
		return
	}

	theme := strings.ToLower(strings.TrimSpace(c.Query("theme")))
	if theme != "dark" {
		theme = "light"
	}

	query := parsed.Query()
	query.Set("ui_mode", "embedded")
	query.Set("theme", theme)

	secret := strings.TrimSpace(cs.Sub2HubEmbedSecret)
	authenticated := false
	var expiresAt int64

	if secret != "" {
		roleName := "user"
		if c.GetInt("role") >= common.RoleAdminUser {
			roleName = "admin"
		}
		expiresAt = time.Now().UTC().Add(sub2HubEmbedTokenTTL).Unix()
		token, signErr := signSub2HubEmbedToken(secret, sub2HubEmbedClaims{
			UserID: int64(c.GetInt("id")),
			Role:   roleName,
			Exp:    expiresAt,
		})
		if signErr != nil {
			c.JSON(http.StatusInternalServerError, gin.H{
				"success": false,
				"message": "生成嵌入凭证失败",
			})
			return
		}
		query.Set("embed_token", token)
		authenticated = true
	}

	parsed.RawQuery = query.Encode()
	origin := parsed.Scheme + "://" + parsed.Host

	c.JSON(http.StatusOK, gin.H{
		"success": true,
		"message": "",
		"data": gin.H{
			"url":           parsed.String(),
			"origin":        origin,
			"authenticated": authenticated,
			"expires_at":    expiresAt,
		},
	})
}
