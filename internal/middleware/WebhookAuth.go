package middleware

import (
	"strings"
	"watchAlert/internal/ctx"
	"watchAlert/pkg/response"
	"watchAlert/pkg/tools"

	"github.com/gin-gonic/gin"
)

const WebhookIntegrationContextKey = "WebhookIntegration"

func WebhookAuth() gin.HandlerFunc {
	return func(c *gin.Context) {
		parts := strings.Fields(c.GetHeader("Authorization"))
		if len(parts) != 2 || !strings.EqualFold(parts[0], "Bearer") || parts[1] == "" {
			response.TokenFail(c)
			c.Abort()
			return
		}

		integration, exists, err := ctx.DO().DB.AlertWebhookIntegration().GetByTokenHash(tools.HashWebhookToken(parts[1]))
		if err != nil || !exists || !integration.Enabled {
			response.TokenFail(c)
			c.Abort()
			return
		}
		c.Set(WebhookIntegrationContextKey, integration)
		c.Next()
	}
}
