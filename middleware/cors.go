package middleware

import (
	"github.com/QuantumNous/new-api/common"
	"github.com/gin-contrib/cors"
	"github.com/gin-gonic/gin"
)

func corsConfig() cors.Config {
	config := cors.DefaultConfig()
	config.AllowAllOrigins = true
	config.AllowCredentials = true
	config.AllowMethods = []string{"GET", "POST", "PUT", "DELETE", "OPTIONS"}
	config.AllowHeaders = []string{"*"}
	return config
}

func CORS() gin.HandlerFunc {
	return cors.New(corsConfig())
}

func RelayCORS() gin.HandlerFunc {
	config := corsConfig()
	config.ExposeHeaders = []string{common.RequestIdKey}
	config.AllowHeaders = []string{"*", "Authorization", "Content-Type", common.ClientRequestIdKey}
	return cors.New(config)
}

func PoweredBy() gin.HandlerFunc {
	return func(c *gin.Context) {
		c.Header("X-New-Api-Version", common.Version)
		c.Next()
	}
}
