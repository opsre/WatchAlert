package v1

import (
	"watchAlert/api"
	"watchAlert/internal/middleware"

	"github.com/gin-gonic/gin"
)

func Router(engine *gin.Engine) {
	v1 := engine.Group("api")
	{
		system := v1.Group("system")
		{
			api.DashboardInfoController.API(v1)
			system.POST("register", api.UserController.Register)
			system.POST("login", api.UserController.Login)
			system.GET("checkUser", api.UserController.CheckUser)
			system.GET("userInfo", middleware.Auth(), api.UserController.GetUserInfo)
		}

		w8t := v1.Group("w8t")
		{
			api.UserController.API(w8t)
			api.UserPermissionsController.API(w8t)
			api.AlertEventController.API(w8t)
			api.UserRoleController.API(w8t)
			api.DashboardController.API(w8t)
			api.DatasourceController.API(w8t)
			api.RuleGroupController.API(w8t)
			api.RuleController.API(w8t)
			api.SilenceController.API(w8t)
			api.NoticeController.API(w8t)
			api.NoticeTemplateController.API(w8t)
			api.TenantController.API(w8t)
			api.RuleTmplGroupController.API(w8t)
			api.RuleTmplController.API(w8t)
			api.DutyController.API(w8t)
			api.DutyCalendarController.API(w8t)
			api.AuditLogController.API(w8t)
			api.ClientController.API(w8t)
			api.AWSCloudWatchController.API(w8t)
			api.AWSCloudWatchRDSController.API(w8t)
			api.SettingsController.API(w8t)
			api.KubernetesTypesController.API(w8t)
			api.SubscribeController.API(w8t)
			api.ProbingController.API(w8t)
			api.FaultCenterController.API(w8t)
			api.AiController.API(w8t)
			api.ApiKeyController.API(w8t)
			api.RecordingRuleGroupController.API(w8t)
			api.RecordingRuleController.API(w8t)
			api.PrometheusController.API(w8t)
			api.WebhookIntegrationController.API(w8t)
			api.WebhookMappingTemplateController.API(w8t)
			w8t.POST("webhook/ingest", middleware.WebhookAuth(), api.WebhookController.Ingest)
			w8t.POST("webhook/sample", middleware.WebhookAuth(), api.WebhookController.CaptureSample)
		}

		oidc := v1.Group("oidc")
		{
			oidc.GET("oidcInfo", api.SystemController.GetOidcInfo)
			oidc.GET("authorize", api.SystemController.Authorize)
			oidc.GET("callback", api.SystemController.CallBack)
			oidc.POST("callback", api.SystemController.CallBack)
			oidc.GET("token", api.SystemController.CookieConvertToken)
			oidc.POST("logout", api.SystemController.Logout)
		}
	}
}
