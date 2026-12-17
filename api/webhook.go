package api

import (
	"net/http"
	"watchAlert/internal/middleware"
	"watchAlert/internal/models"
	"watchAlert/internal/services"
	"watchAlert/internal/types"

	"github.com/gin-gonic/gin"
)

const webhookMaxRequestBody = 1 << 20

type webhookController struct{}

var WebhookController = new(webhookController)

func (webhookController) Ingest(ctx *gin.Context) {
	ctx.Request.Body = http.MaxBytesReader(ctx.Writer, ctx.Request.Body, webhookMaxRequestBody)
	r := new(types.RequestWebhookIngest)
	BindJson(ctx, r)
	if ctx.IsAborted() {
		return
	}
	value, exists := ctx.Get(middleware.WebhookIntegrationContextKey)
	if !exists {
		return
	}
	integration := value.(models.AlertWebhookIntegration)
	Service(ctx, func() (interface{}, interface{}) {
		return services.WebhookIntegrationService.Ingest(integration, r)
	})
}
