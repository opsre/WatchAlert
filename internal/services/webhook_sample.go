package services

import (
	"encoding/json"
	"fmt"
	"time"
	"watchAlert/internal/models"
	"watchAlert/internal/types"

	"github.com/go-redis/redis"
)

const (
	webhookSampleDefaultTTL        = 5 * time.Minute
	webhookSampleMaxTTL            = 10 * time.Minute
	webhookSampleMaxRequestsPerMin = 12
)

type webhookSampleRecord struct {
	CapturedAt int64           `json:"capturedAt"`
	Sample     json.RawMessage `json:"sample"`
}

func (s webhookIntegrationService) StartSample(req interface{}) (interface{}, interface{}) {
	r := req.(*types.RequestWebhookIntegrationSampleStart)
	item, err := s.getWebhookIntegration(r.TenantId, r.ID)
	if err != nil {
		return nil, err
	}
	if !item.Enabled {
		return nil, fmt.Errorf("请先启用 Webhook 再开启在线样例采集")
	}
	ttl := time.Duration(r.TTLSeconds) * time.Second
	if r.TTLSeconds == 0 {
		ttl = webhookSampleDefaultTTL
	}
	if ttl < time.Minute || ttl > webhookSampleMaxTTL {
		return nil, fmt.Errorf("样例采集有效期必须为 60～600 秒")
	}
	client := s.ctx.Redis.Redis()
	pipe := client.TxPipeline()
	pipe.Set(webhookSampleControlKey(item.ID), "1", ttl)
	pipe.Del(webhookSamplePayloadKey(item.ID))
	if _, err := pipe.Exec(); err != nil {
		return nil, err
	}
	return types.ResponseWebhookIntegrationSampleStart{ID: item.ID, ExpiresAt: time.Now().Add(ttl).Unix()}, nil
}

func (s webhookIntegrationService) StopSample(req interface{}) (interface{}, interface{}) {
	r := req.(*types.RequestWebhookIntegrationQuery)
	item, err := s.getWebhookIntegration(r.TenantId, r.ID)
	if err != nil {
		return nil, err
	}
	if err := s.ctx.Redis.Redis().Del(webhookSampleControlKey(item.ID), webhookSamplePayloadKey(item.ID)).Err(); err != nil {
		return nil, err
	}
	return nil, nil
}

func (s webhookIntegrationService) GetSample(req interface{}) (interface{}, interface{}) {
	r := req.(*types.RequestWebhookIntegrationQuery)
	item, err := s.getWebhookIntegration(r.TenantId, r.ID)
	if err != nil {
		return nil, err
	}
	encoded, err := s.ctx.Redis.Redis().Get(webhookSamplePayloadKey(item.ID)).Bytes()
	if err == redis.Nil {
		return types.ResponseWebhookIntegrationSample{Found: false}, nil
	}
	if err != nil {
		return nil, err
	}
	var record webhookSampleRecord
	if err := json.Unmarshal(encoded, &record); err != nil || len(record.Sample) == 0 {
		return nil, fmt.Errorf("样例数据无效，请重新采集")
	}
	return types.ResponseWebhookIntegrationSample{Found: true, Sample: record.Sample, CapturedAt: record.CapturedAt}, nil
}

func (s webhookIntegrationService) CaptureSample(integration models.AlertWebhookIntegration, req interface{}) (interface{}, interface{}) {
	raw, ok := req.(json.RawMessage)
	if !ok {
		return nil, fmt.Errorf("样例请求体必须是 JSON")
	}
	if err := s.allowWebhookSampleRequest(integration.ID); err != nil {
		return nil, err
	}
	if _, err := decodeWebhookPayload(raw); err != nil {
		return nil, err
	}
	client := s.ctx.Redis.Redis()
	controlKey := webhookSampleControlKey(integration.ID)
	if err := client.Get(controlKey).Err(); err == redis.Nil {
		return nil, fmt.Errorf("在线样例采集未开启或已过期")
	} else if err != nil {
		return nil, err
	}
	ttl, err := client.TTL(controlKey).Result()
	if err != nil {
		return nil, err
	}
	if ttl <= 0 {
		return nil, fmt.Errorf("在线样例采集未开启或已过期")
	}
	record := webhookSampleRecord{CapturedAt: time.Now().Unix(), Sample: raw}
	encoded, err := json.Marshal(record)
	if err != nil {
		return nil, err
	}
	if err := client.Set(webhookSamplePayloadKey(integration.ID), encoded, ttl).Err(); err != nil {
		return nil, err
	}
	return map[string]interface{}{"captured": true, "capturedAt": record.CapturedAt}, nil
}

func (s webhookIntegrationService) allowWebhookSampleRequest(integrationID string) error {
	client := s.ctx.Redis.Redis()
	key := fmt.Sprintf("w8t:webhook:sample-rate:%s", integrationID)
	count, err := client.Incr(key).Result()
	if err != nil {
		return err
	}
	if count == 1 {
		if err := client.Expire(key, time.Minute).Err(); err != nil {
			return err
		}
	}
	if count > webhookSampleMaxRequestsPerMin {
		return fmt.Errorf("样例采集频率超限，请稍后重试")
	}
	return nil
}

func webhookSampleControlKey(integrationID string) string {
	return fmt.Sprintf("w8t:webhook:sample-control:%s", integrationID)
}

func webhookSamplePayloadKey(integrationID string) string {
	return fmt.Sprintf("w8t:webhook:sample-payload:%s", integrationID)
}
