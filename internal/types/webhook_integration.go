package types

type RequestWebhookIntegrationCreate struct {
	TenantId        string `json:"-"`
	Name            string `json:"name"`
	Source          string `json:"source"`
	FaultCenterId   string `json:"faultCenterId"`
	DefaultSeverity string `json:"defaultSeverity"`
	Enabled         *bool  `json:"enabled"`
	CreateBy        string `json:"-"`
}

type RequestWebhookIntegrationUpdate struct {
	TenantId        string `json:"-"`
	ID              string `json:"id"`
	Name            string `json:"name"`
	FaultCenterId   string `json:"faultCenterId"`
	DefaultSeverity string `json:"defaultSeverity"`
}

type RequestWebhookIntegrationQuery struct {
	TenantId string `form:"-" json:"-"`
	ID       string `form:"id" json:"id"`
	Query    string `form:"query" json:"query"`
}

type RequestWebhookIntegrationStatus struct {
	TenantId string `json:"-"`
	ID       string `json:"id"`
	Enabled  bool   `json:"enabled"`
}

type ResponseWebhookIntegrationToken struct {
	ID    string `json:"id"`
	Token string `json:"token"`
}

type RequestWebhookIngest struct {
	Version string                `json:"version"`
	Alerts  []RequestWebhookAlert `json:"alerts"`
}

type RequestWebhookAlert struct {
	Name        string            `json:"name"`
	Status      string            `json:"status"`
	Fingerprint string            `json:"fingerprint"`
	Severity    string            `json:"severity"`
	Labels      map[string]string `json:"labels"`
	Annotations map[string]string `json:"annotations"`
	StartsAt    string            `json:"startsAt"`
	EndsAt      string            `json:"endsAt"`
}

type ResponseWebhookIngest struct {
	Accepted int `json:"accepted"`
	Ignored  int `json:"ignored"`
}
