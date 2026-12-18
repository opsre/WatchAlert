package api

import (
	"watchAlert/internal/middleware"
	"watchAlert/internal/services"
	"watchAlert/internal/types"
	"watchAlert/pkg/tools"

	"github.com/gin-gonic/gin"
)

type webhookIntegrationController struct{}

var WebhookIntegrationController = new(webhookIntegrationController)

func (webhookIntegrationController) API(gin *gin.RouterGroup) {
	write := gin.Group("webhookIntegration")
	write.Use(middleware.Auth(), middleware.Permission(), middleware.ParseTenant(), middleware.AuditingLog())
	{
		write.POST("create", WebhookIntegrationController.Create)
		write.POST("update", WebhookIntegrationController.Update)
		write.POST("delete", WebhookIntegrationController.Delete)
		write.POST("changeStatus", WebhookIntegrationController.ChangeStatus)
		write.POST("rotateToken", WebhookIntegrationController.RotateToken)
		write.POST("startSample", WebhookIntegrationController.StartSample)
		write.POST("stopSample", WebhookIntegrationController.StopSample)
	}

	read := gin.Group("webhookIntegration")
	read.Use(middleware.Auth(), middleware.Permission(), middleware.ParseTenant())
	{
		read.GET("list", WebhookIntegrationController.List)
		read.GET("get", WebhookIntegrationController.Get)
		read.GET("getSample", WebhookIntegrationController.GetSample)
	}
}

func (webhookIntegrationController) Create(ctx *gin.Context) {
	r := new(types.RequestWebhookIntegrationCreate)
	BindJson(ctx, r)
	if ctx.IsAborted() {
		return
	}
	r.TenantId = ctx.GetString(middleware.TenantIDHeaderKey)
	r.CreateBy = tools.GetUser(ctx.GetHeader("Authorization"))
	Service(ctx, func() (interface{}, interface{}) {
		return services.WebhookIntegrationService.Create(r)
	})
}

func (webhookIntegrationController) Update(ctx *gin.Context) {
	r := new(types.RequestWebhookIntegrationUpdate)
	BindJson(ctx, r)
	if ctx.IsAborted() {
		return
	}
	r.TenantId = ctx.GetString(middleware.TenantIDHeaderKey)
	Service(ctx, func() (interface{}, interface{}) {
		return services.WebhookIntegrationService.Update(r)
	})
}

func (webhookIntegrationController) Delete(ctx *gin.Context) {
	r := new(types.RequestWebhookIntegrationQuery)
	BindJson(ctx, r)
	if ctx.IsAborted() {
		return
	}
	r.TenantId = ctx.GetString(middleware.TenantIDHeaderKey)
	Service(ctx, func() (interface{}, interface{}) {
		return services.WebhookIntegrationService.Delete(r)
	})
}

func (webhookIntegrationController) ChangeStatus(ctx *gin.Context) {
	r := new(types.RequestWebhookIntegrationStatus)
	BindJson(ctx, r)
	if ctx.IsAborted() {
		return
	}
	r.TenantId = ctx.GetString(middleware.TenantIDHeaderKey)
	Service(ctx, func() (interface{}, interface{}) {
		return services.WebhookIntegrationService.ChangeStatus(r)
	})
}

func (webhookIntegrationController) RotateToken(ctx *gin.Context) {
	r := new(types.RequestWebhookIntegrationQuery)
	BindJson(ctx, r)
	if ctx.IsAborted() {
		return
	}
	r.TenantId = ctx.GetString(middleware.TenantIDHeaderKey)
	Service(ctx, func() (interface{}, interface{}) {
		return services.WebhookIntegrationService.RotateToken(r)
	})
}

func (webhookIntegrationController) StartSample(ctx *gin.Context) {
	r := new(types.RequestWebhookIntegrationSampleStart)
	BindJson(ctx, r)
	if ctx.IsAborted() {
		return
	}
	r.TenantId = ctx.GetString(middleware.TenantIDHeaderKey)
	Service(ctx, func() (interface{}, interface{}) {
		return services.WebhookIntegrationService.StartSample(r)
	})
}

func (webhookIntegrationController) StopSample(ctx *gin.Context) {
	r := new(types.RequestWebhookIntegrationQuery)
	BindJson(ctx, r)
	if ctx.IsAborted() {
		return
	}
	r.TenantId = ctx.GetString(middleware.TenantIDHeaderKey)
	Service(ctx, func() (interface{}, interface{}) {
		return services.WebhookIntegrationService.StopSample(r)
	})
}

func (webhookIntegrationController) GetSample(ctx *gin.Context) {
	r := new(types.RequestWebhookIntegrationQuery)
	BindQuery(ctx, r)
	if ctx.IsAborted() {
		return
	}
	r.TenantId = ctx.GetString(middleware.TenantIDHeaderKey)
	Service(ctx, func() (interface{}, interface{}) {
		return services.WebhookIntegrationService.GetSample(r)
	})
}

func (webhookIntegrationController) List(ctx *gin.Context) {
	r := new(types.RequestWebhookIntegrationQuery)
	BindQuery(ctx, r)
	if ctx.IsAborted() {
		return
	}
	r.TenantId = ctx.GetString(middleware.TenantIDHeaderKey)
	Service(ctx, func() (interface{}, interface{}) {
		return services.WebhookIntegrationService.List(r)
	})
}

func (webhookIntegrationController) Get(ctx *gin.Context) {
	r := new(types.RequestWebhookIntegrationQuery)
	BindQuery(ctx, r)
	if ctx.IsAborted() {
		return
	}
	r.TenantId = ctx.GetString(middleware.TenantIDHeaderKey)
	Service(ctx, func() (interface{}, interface{}) {
		return services.WebhookIntegrationService.Get(r)
	})
}
