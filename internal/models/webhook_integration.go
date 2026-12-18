package models

const (
	WebhookSourceGeneric = "generic"
	WebhookSourceGrafana = "grafana"
)

type AlertWebhookIntegration struct {
	ID                string `json:"id" gorm:"column:id;primaryKey"`
	TenantId          string `json:"tenantId" gorm:"column:tenant_id;not null;uniqueIndex:idx_webhook_integration_tenant_name"`
	Name              string `json:"name" gorm:"column:name;size:128;not null;uniqueIndex:idx_webhook_integration_tenant_name"`
	Source            string `json:"source" gorm:"column:source;size:32;not null"`
	MappingTemplateId string `json:"mappingTemplateId" gorm:"column:mapping_template_id;size:64"`
	TokenHash         string `json:"-" gorm:"column:token_hash;size:64;not null;uniqueIndex"`
	FaultCenterId     string `json:"faultCenterId" gorm:"column:fault_center_id;not null"`
	DefaultSeverity   string `json:"defaultSeverity" gorm:"column:default_severity;size:8;not null"`
	Enabled           bool   `json:"enabled" gorm:"column:enabled;not null"`
	CreateBy          string `json:"createBy" gorm:"column:create_by"`
	CreateAt          int64  `json:"createAt" gorm:"column:create_at"`
	UpdateAt          int64  `json:"updateAt" gorm:"column:update_at"`
}

func (AlertWebhookIntegration) TableName() string {
	return "w8t_alert_webhook_integrations"
}
