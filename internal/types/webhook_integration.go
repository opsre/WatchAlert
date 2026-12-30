package types

// ResponseWebhookIngest Webhook 上报结果
type ResponseWebhookIngest struct {
	Accepted       int    `json:"accepted"`
	Ignored        int    `json:"ignored"`
	SampleRecorded bool   `json:"sampleRecorded,omitempty"`
	Message        string `json:"message,omitempty"`
}
