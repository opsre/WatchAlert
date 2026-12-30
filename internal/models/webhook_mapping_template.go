package models

const (
	WebhookSourceCustom = "custom"

	WebhookNameFallbackIntegration = "webhook"

	WebhookTimeFormatRFC3339   = "rfc3339"
	WebhookTimeFormatUnix      = "unix"
	WebhookTimeFormatUnixMilli = "unixMilli"
)

type WebhookMappingFieldMappings struct {
	Name        string `json:"name"`
	Status      string `json:"status"`
	Fingerprint string `json:"fingerprint"`
	Severity    string `json:"severity"`
	Labels      string `json:"labels"`
	Annotations string `json:"annotations"`
	StartsAt    string `json:"startsAt"`
	EndsAt      string `json:"endsAt"`
}

type WebhookMappingConfig struct {
	AlertListPath      string                      `json:"alertListPath"`
	RequiredValues     map[string]string           `json:"requiredValues,omitempty"`
	FieldMappings      WebhookMappingFieldMappings `json:"fieldMappings"`
	FingerprintFields  []string                    `json:"fingerprintFields,omitempty"`
	StatusMapping      map[string]string           `json:"statusMapping"`
	SeverityMapping    map[string]string           `json:"severityMapping,omitempty"`
	TimeFormats        []string                    `json:"timeFormats"`
	NameFallback       string                      `json:"nameFallback,omitempty"`
	LabelMappings      map[string]string           `json:"labelMappings,omitempty"`
	AnnotationMappings map[string]string           `json:"annotationMappings,omitempty"`
}

type AlertWebhookMappingTemplate struct {
	ID          string               `json:"id" gorm:"column:id;primaryKey"`
	TenantId    string               `json:"tenantId" gorm:"column:tenant_id;size:191;not null;uniqueIndex:idx_webhook_mapping_template_tenant_name"`
	Name        string               `json:"name" gorm:"column:name;size:128;not null;uniqueIndex:idx_webhook_mapping_template_tenant_name"`
	Description string               `json:"description" gorm:"column:description;size:512"`
	SourceType  string               `json:"sourceType" gorm:"column:source_type;size:32;not null"`
	Configured  bool                 `json:"configured" gorm:"column:configured;not null"`
	Config      WebhookMappingConfig `json:"config" gorm:"column:config;type:text;serializer:json;not null"`
	CreateBy    string               `json:"createBy" gorm:"column:create_by"`
	CreateAt    int64                `json:"createAt" gorm:"column:create_at"`
	UpdateAt    int64                `json:"updateAt" gorm:"column:update_at"`
}

func (AlertWebhookMappingTemplate) TableName() string {
	return "w8t_alert_webhook_mapping_templates"
}

// AlertWebhookIngestSample 记录模板尚未配置映射时收到的原始 Webhook 请求体，
// 供前端据此配置字段映射，避免用户猜测上报字段。
type AlertWebhookIngestSample struct {
	ID            int64  `json:"id" gorm:"column:id;primaryKey;autoIncrement"`
	TenantId      string `json:"tenantId" gorm:"column:tenant_id;size:191;not null;index:idx_webhook_sample_lookup,priority:1"`
	FaultCenterId string `json:"faultCenterId" gorm:"column:fault_center_id;size:191;not null;index:idx_webhook_sample_lookup,priority:2"`
	TemplateId    string `json:"templateId" gorm:"column:template_id;size:64;not null;index:idx_webhook_sample_lookup,priority:3"`
	Payload       string `json:"payload" gorm:"column:payload;type:text;not null"`
	ReceivedAt    int64  `json:"receivedAt" gorm:"column:received_at"`
}

func (AlertWebhookIngestSample) TableName() string {
	return "w8t_alert_webhook_ingest_samples"
}
