package middleware

import (
	"fmt"
	"net/url"
	"strings"

	"github.com/QuantumNous/new-api/common"
	"github.com/gin-gonic/gin"
)

const RouteTagKey = "route_tag"

func RouteTag(tag string) gin.HandlerFunc {
	return func(c *gin.Context) {
		c.Set(RouteTagKey, tag)
		c.Next()
	}
}

func sanitizeLogPath(rawPath string) string {
	idx := strings.IndexByte(rawPath, '?')
	if idx < 0 {
		return rawPath
	}
	basePath := rawPath[:idx]
	rawQuery := rawPath[idx+1:]
	if rawQuery == "" {
		return rawPath
	}
	values, err := url.ParseQuery(rawQuery)
	if err != nil {
		return basePath + "?[REDACTED]"
	}
	redacted := false
	for k := range values {
		switch strings.ToLower(k) {
		case "key", "api_key", "apikey", "access_token", "token":
			values.Set(k, "[REDACTED]")
			redacted = true
		}
	}
	if !redacted {
		return rawPath
	}
	return basePath + "?" + values.Encode()
}

func SetUpLogger(server *gin.Engine) {
	server.Use(gin.LoggerWithFormatter(func(param gin.LogFormatterParams) string {
		var requestID string
		if param.Keys != nil {
			requestID, _ = param.Keys[common.RequestIdKey].(string)
		}
		tag, _ := param.Keys[RouteTagKey].(string)
		if tag == "" {
			tag = "web"
		}
		return fmt.Sprintf("[GIN] %s | %s | %s | %3d | %13v | %15s | %7s %s\n",
			param.TimeStamp.Format("2006/01/02 - 15:04:05"),
			tag,
			requestID,
			param.StatusCode,
			param.Latency,
			param.ClientIP,
			param.Method,
			sanitizeLogPath(param.Path),
		)
	}))
}
