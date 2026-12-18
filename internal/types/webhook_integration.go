package types

import "encoding/json"

type RequestWebhookIntegrationCreate struct {
	TenantId          string `json:"-"`
	Name              string `json:"name"`
	FaultCenterId     string `json:"faultCenterId"`
	MappingTemplateId string `json:"mappingTemplateId"`
	DefaultSeverity   string `json:"defaultSeverity"`
	Enabled           *bool  `json:"enabled"`
	CreateBy          string `json:"-"`
}

type RequestWebhookIntegrationUpdate struct {
	TenantId          string `json:"-"`
	ID                string `json:"id"`
	Name              string `json:"name"`
	FaultCenterId     string `json:"faultCenterId"`
	MappingTemplateId string `json:"mappingTemplateId"`
	DefaultSeverity   string `json:"defaultSeverity"`
}

type RequestWebhookIntegrationQuery struct {
	TenantId      string `form:"-" json:"-"`
	ID            string `form:"id" json:"id"`
	FaultCenterId string `form:"faultCenterId" json:"faultCenterId"`
	Query         string `form:"query" json:"query"`
}

type RequestWebhookIntegrationStatus struct {
	TenantId string `json:"-"`
	ID       string `json:"id"`
	Enabled  bool   `json:"enabled"`
}

type ResponseWebhookIntegrationToken struct {
	ID                string `json:"id"`
	Token             string `json:"token"`
	MappingTemplateId string `json:"mappingTemplateId"`
}

type RequestWebhookIntegrationSampleStart struct {
	TenantId   string `json:"-"`
	ID         string `json:"id"`
	TTLSeconds int    `json:"ttlSeconds"`
}

type ResponseWebhookIntegrationSampleStart struct {
	ID        string `json:"id"`
	ExpiresAt int64  `json:"expiresAt"`
}

type ResponseWebhookIntegrationSample struct {
	Found      bool            `json:"found"`
	Sample     json.RawMessage `json:"sample,omitempty"`
	CapturedAt int64           `json:"capturedAt,omitempty"`
}

type ResponseWebhookIngest struct {
	Accepted int `json:"accepted"`
	Ignored  int `json:"ignored"`
}
