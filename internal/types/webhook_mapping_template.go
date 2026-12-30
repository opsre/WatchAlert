package types

import (
	"encoding/json"
	"watchAlert/internal/models"
)

type RequestWebhookMappingTemplateQuery struct {
	TenantId string `form:"-" json:"-"`
	ID       string `form:"id" json:"id"`
	Query    string `form:"query" json:"query"`
}

type RequestWebhookMappingTemplateCreate struct {
	TenantId    string                      `json:"-"`
	Name        string                      `json:"name"`
	Description string                      `json:"description"`
	SourceType  string                      `json:"sourceType"`
	Config      models.WebhookMappingConfig `json:"config"`
	Draft       bool                        `json:"draft"`
	CreateBy    string                      `json:"-"`
}

type RequestWebhookMappingTemplateSamples struct {
	TenantId      string `form:"-" json:"-"`
	TemplateId    string `form:"templateId" json:"templateId"`
	FaultCenterId string `form:"faultCenterId" json:"faultCenterId"`
}

type ResponseWebhookIngestSample struct {
	ID         int64           `json:"id"`
	Payload    json.RawMessage `json:"payload"`
	ReceivedAt int64           `json:"receivedAt"`
}

type RequestWebhookMappingTemplateUpdate struct {
	TenantId    string                      `json:"-"`
	ID          string                      `json:"id"`
	Name        string                      `json:"name"`
	Description string                      `json:"description"`
	SourceType  string                      `json:"sourceType"`
	Config      models.WebhookMappingConfig `json:"config"`
}

type RequestWebhookMappingTemplateCopy struct {
	TenantId         string `json:"-"`
	SourceTemplateId string `json:"sourceTemplateId"`
	Name             string `json:"name"`
	Description      string `json:"description"`
	CreateBy         string `json:"-"`
}

type RequestWebhookMappingTemplatePreview struct {
	TenantId        string                       `json:"-"`
	TemplateId      string                       `json:"templateId"`
	Config          *models.WebhookMappingConfig `json:"config"`
	Sample          json.RawMessage              `json:"sample"`
	DefaultSeverity string                       `json:"defaultSeverity"`
}

type ResponseWebhookMappedAlert struct {
	Name        string            `json:"name"`
	Status      string            `json:"status"`
	Fingerprint string            `json:"fingerprint"`
	Severity    string            `json:"severity"`
	Labels      map[string]string `json:"labels"`
	Annotations map[string]string `json:"annotations"`
	StartsAt    int64             `json:"startsAt,omitempty"`
	EndsAt      int64             `json:"endsAt,omitempty"`
}

type ResponseWebhookMappingPreviewItem struct {
	Index int                         `json:"index"`
	Alert *ResponseWebhookMappedAlert `json:"alert,omitempty"`
	Error string                      `json:"error,omitempty"`
}

type ResponseWebhookMappingPreview struct {
	Valid  bool                                `json:"valid"`
	Alerts []ResponseWebhookMappingPreviewItem `json:"alerts"`
}
