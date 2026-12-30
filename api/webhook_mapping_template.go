package api

import (
	"net/http"
	"watchAlert/internal/middleware"
	"watchAlert/internal/services"
	"watchAlert/internal/types"
	"watchAlert/pkg/tools"

	"github.com/gin-gonic/gin"
)

type webhookMappingTemplateController struct{}

var WebhookMappingTemplateController = new(webhookMappingTemplateController)

func (webhookMappingTemplateController) API(gin *gin.RouterGroup) {
	write := gin.Group("webhookMappingTemplate")
	write.Use(middleware.Auth(), middleware.Permission(), middleware.ParseTenant(), middleware.AuditingLog())
	{
		write.POST("create", WebhookMappingTemplateController.Create)
		write.POST("update", WebhookMappingTemplateController.Update)
		write.POST("delete", WebhookMappingTemplateController.Delete)
		write.POST("copy", WebhookMappingTemplateController.Copy)
	}

	read := gin.Group("webhookMappingTemplate")
	read.Use(middleware.Auth(), middleware.Permission(), middleware.ParseTenant())
	{
		read.GET("list", WebhookMappingTemplateController.List)
		read.GET("get", WebhookMappingTemplateController.Get)
		read.GET("samples", WebhookMappingTemplateController.Samples)
		read.POST("preview", WebhookMappingTemplateController.Preview)
	}
}

func (webhookMappingTemplateController) Create(ctx *gin.Context) {
	r := new(types.RequestWebhookMappingTemplateCreate)
	if !bindWebhookMappingTemplateJson(ctx, r) {
		return
	}
	r.TenantId = ctx.GetString(middleware.TenantIDHeaderKey)
	r.CreateBy = tools.GetUser(ctx.GetHeader("Authorization"))
	Service(ctx, func() (interface{}, interface{}) {
		return services.WebhookMappingTemplateService.Create(r)
	})
}

func (webhookMappingTemplateController) Update(ctx *gin.Context) {
	r := new(types.RequestWebhookMappingTemplateUpdate)
	if !bindWebhookMappingTemplateJson(ctx, r) {
		return
	}
	r.TenantId = ctx.GetString(middleware.TenantIDHeaderKey)
	Service(ctx, func() (interface{}, interface{}) {
		return services.WebhookMappingTemplateService.Update(r)
	})
}

func (webhookMappingTemplateController) Delete(ctx *gin.Context) {
	r := new(types.RequestWebhookMappingTemplateQuery)
	if !bindWebhookMappingTemplateJson(ctx, r) {
		return
	}
	r.TenantId = ctx.GetString(middleware.TenantIDHeaderKey)
	Service(ctx, func() (interface{}, interface{}) {
		return services.WebhookMappingTemplateService.Delete(r)
	})
}

func (webhookMappingTemplateController) Copy(ctx *gin.Context) {
	r := new(types.RequestWebhookMappingTemplateCopy)
	if !bindWebhookMappingTemplateJson(ctx, r) {
		return
	}
	r.TenantId = ctx.GetString(middleware.TenantIDHeaderKey)
	r.CreateBy = tools.GetUser(ctx.GetHeader("Authorization"))
	Service(ctx, func() (interface{}, interface{}) {
		return services.WebhookMappingTemplateService.Copy(r)
	})
}

func (webhookMappingTemplateController) Preview(ctx *gin.Context) {
	r := new(types.RequestWebhookMappingTemplatePreview)
	if !bindWebhookMappingTemplateJson(ctx, r) {
		return
	}
	r.TenantId = ctx.GetString(middleware.TenantIDHeaderKey)
	Service(ctx, func() (interface{}, interface{}) {
		return services.WebhookMappingTemplateService.Preview(r)
	})
}

func (webhookMappingTemplateController) List(ctx *gin.Context) {
	r := new(types.RequestWebhookMappingTemplateQuery)
	BindQuery(ctx, r)
	if ctx.IsAborted() {
		return
	}
	r.TenantId = ctx.GetString(middleware.TenantIDHeaderKey)
	Service(ctx, func() (interface{}, interface{}) {
		return services.WebhookMappingTemplateService.List(r)
	})
}

func (webhookMappingTemplateController) Get(ctx *gin.Context) {
	r := new(types.RequestWebhookMappingTemplateQuery)
	BindQuery(ctx, r)
	if ctx.IsAborted() {
		return
	}
	r.TenantId = ctx.GetString(middleware.TenantIDHeaderKey)
	Service(ctx, func() (interface{}, interface{}) {
		return services.WebhookMappingTemplateService.Get(r)
	})
}

func (webhookMappingTemplateController) Samples(ctx *gin.Context) {
	r := new(types.RequestWebhookMappingTemplateSamples)
	BindQuery(ctx, r)
	if ctx.IsAborted() {
		return
	}
	r.TenantId = ctx.GetString(middleware.TenantIDHeaderKey)
	Service(ctx, func() (interface{}, interface{}) {
		return services.WebhookMappingTemplateService.Samples(r)
	})
}

func bindWebhookMappingTemplateJson(ctx *gin.Context, target interface{}) bool {
	ctx.Request.Body = http.MaxBytesReader(ctx.Writer, ctx.Request.Body, 2*webhookMaxRequestBody)
	BindJson(ctx, target)
	return !ctx.IsAborted()
}
