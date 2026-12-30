package api

import (
	"encoding/json"
	"net/http"
	"watchAlert/internal/services"

	"github.com/gin-gonic/gin"
)

const webhookMaxRequestBody = 1 << 20

type webhookController struct{}

var WebhookController = new(webhookController)

// Ingest 接收 Webhook 上报，地址格式：/api/w8t/webhook/ingest/<故障中心ID>?t=<映射模版ID>
func (webhookController) Ingest(ctx *gin.Context) {
	ctx.Request.Body = http.MaxBytesReader(ctx.Writer, ctx.Request.Body, webhookMaxRequestBody)
	r := new(json.RawMessage)
	BindJson(ctx, r)
	if ctx.IsAborted() {
		return
	}
	faultCenterId := ctx.Param("faultCenterId")
	templateId := ctx.Query("t")
	Service(ctx, func() (interface{}, interface{}) {
		return services.WebhookIntegrationService.Ingest(faultCenterId, templateId, *r)
	})
}
