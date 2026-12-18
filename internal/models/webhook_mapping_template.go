package models

const (
	WebhookMappingTemplateGenericV1ID = "wmt-builtin-generic-v1"
	WebhookMappingTemplateGrafanaID   = "wmt-builtin-grafana"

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
	ID             string               `json:"id" gorm:"column:id;primaryKey"`
	TenantId       string               `json:"tenantId" gorm:"column:tenant_id;not null;uniqueIndex:idx_webhook_mapping_template_tenant_name"`
	Name           string               `json:"name" gorm:"column:name;size:128;not null;uniqueIndex:idx_webhook_mapping_template_tenant_name"`
	Description    string               `json:"description" gorm:"column:description;size:512"`
	SourceType     string               `json:"sourceType" gorm:"column:source_type;size:32;not null"`
	BuiltIn        bool                 `json:"builtIn" gorm:"column:built_in;not null"`
	Config         WebhookMappingConfig `json:"config" gorm:"column:config;type:text;serializer:json;not null"`
	CreateBy       string               `json:"createBy" gorm:"column:create_by"`
	CreateAt       int64                `json:"createAt" gorm:"column:create_at"`
	UpdateAt       int64                `json:"updateAt" gorm:"column:update_at"`
	ReferenceCount int64                `json:"referenceCount" gorm:"-"`
}

func (AlertWebhookMappingTemplate) TableName() string {
	return "w8t_alert_webhook_mapping_templates"
}

func BuiltinWebhookMappingTemplates() []AlertWebhookMappingTemplate {
	return []AlertWebhookMappingTemplate{
		{
			ID:          WebhookMappingTemplateGenericV1ID,
			Name:        "Generic v1",
			Description: "通用 JSON 主动上报契约，要求 version=v1 和 alerts 数组",
			SourceType:  WebhookSourceGeneric,
			BuiltIn:     true,
			CreateBy:    "system",
			Config: WebhookMappingConfig{
				AlertListPath:  "alerts",
				RequiredValues: map[string]string{"version": "v1"},
				FieldMappings: WebhookMappingFieldMappings{
					Name:        "name",
					Status:      "status",
					Fingerprint: "fingerprint",
					Severity:    "severity",
					Labels:      "labels",
					Annotations: "annotations",
					StartsAt:    "startsAt",
					EndsAt:      "endsAt",
				},
				StatusMapping: map[string]string{
					"firing":   "firing",
					"resolved": "resolved",
				},
				SeverityMapping: map[string]string{
					"critical": "P0",
					"warning":  "P1",
					"info":     "P2",
				},
				TimeFormats: []string{WebhookTimeFormatRFC3339},
			},
		},
		{
			ID:          WebhookMappingTemplateGrafanaID,
			Name:        "Grafana 默认 Webhook",
			Description: "适配 Grafana Alerting 默认 Webhook JSON，无需自定义 Header 或 payload",
			SourceType:  WebhookSourceGrafana,
			BuiltIn:     true,
			CreateBy:    "system",
			Config: WebhookMappingConfig{
				AlertListPath: "alerts",
				FieldMappings: WebhookMappingFieldMappings{
					Name:        "labels.alertname",
					Status:      "status",
					Fingerprint: "fingerprint",
					Severity:    "labels.severity",
					Labels:      "labels",
					Annotations: "annotations",
					StartsAt:    "startsAt",
					EndsAt:      "endsAt",
				},
				StatusMapping: map[string]string{
					"firing":   "firing",
					"resolved": "resolved",
				},
				SeverityMapping: map[string]string{
					"critical": "P0",
					"warning":  "P1",
					"info":     "P2",
				},
				TimeFormats:  []string{WebhookTimeFormatRFC3339},
				NameFallback: WebhookNameFallbackIntegration,
				LabelMappings: map[string]string{
					"grafana_generator_url": "generatorURL",
					"grafana_dashboard_url": "dashboardURL",
					"grafana_panel_url":     "panelURL",
					"grafana_image_url":     "imageURL",
					"grafana_silence_url":   "silenceURL",
				},
				AnnotationMappings: map[string]string{
					"values":       "values",
					"generatorURL": "generatorURL",
					"dashboardURL": "dashboardURL",
					"panelURL":     "panelURL",
				},
			},
		},
	}
}
