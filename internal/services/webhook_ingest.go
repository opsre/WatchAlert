package services

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"sort"
	"strings"
	"time"
	"watchAlert/internal/models"
	"watchAlert/internal/types"
	"watchAlert/pkg/tools"

	"github.com/go-redis/redis"
	"github.com/zeromicro/go-zero/core/logc"
)

const (
	webhookMaxRequestBodyBytes = 1 << 20
	webhookMaxAlertsPerRequest = 100
	webhookMaxRequestsPerMin   = 60
	webhookLockWait            = 3 * time.Second
	webhookLockTTL             = 10 * time.Second
	webhookRecoveryCleanupWait = 5 * time.Second
	webhookMaxFutureSkew       = 5 * time.Minute
	webhookSampleMaxKeep       = 1
	webhookSampleMaxBytes      = 512 * 1024
)

type normalizedWebhookAlert struct {
	name          string
	status        string
	fingerprint   string
	severity      string
	sourceType    string
	labels        map[string]string
	annotationMap map[string]string
	annotations   string
	startsAt      int64
	endsAt        int64
}

// Ingest 处理 Webhook 上报：通过路径中的故障中心 ID 定位故障中心与 Webhook，
// 通过查询参数 t 指定本次上报使用的映射模板（必填）。
func (s webhookIntegrationService) Ingest(faultCenterId, templateId string, req interface{}) (interface{}, interface{}) {
	raw, ok := req.(json.RawMessage)
	if !ok {
		return nil, fmt.Errorf("webhook 请求体必须是 JSON")
	}
	faultCenterId = strings.TrimSpace(faultCenterId)
	if faultCenterId == "" {
		return nil, fmt.Errorf("故障中心ID不能为空")
	}
	faultCenter, err := s.ctx.DB.FaultCenter().Get("", faultCenterId, "")
	if err != nil {
		return nil, fmt.Errorf("目标故障中心不存在")
	}
	templateId = strings.TrimSpace(templateId)
	if templateId == "" {
		return nil, fmt.Errorf("上报地址缺少 t 参数，请使用映射模板的专属上报地址")
	}
	if err := s.allowWebhookRequest(faultCenter.ID); err != nil {
		return nil, err
	}
	template, err := s.getWebhookMappingTemplate(faultCenter.TenantId, templateId)
	if err != nil {
		return nil, err
	}
	if !template.Configured {
		// 模板尚未配置映射时只记录原始样例，不生成告警
		if err := s.recordWebhookSample(faultCenter.TenantId, faultCenter.ID, template.ID, raw); err != nil {
			return nil, err
		}
		return types.ResponseWebhookIngest{
			SampleRecorded: true,
			Message:        "映射模板尚未配置，已记录本次上报内容作为配置样例",
		}, nil
	}
	results, err := transformWebhookPayload(template.SourceType, "webhook-"+faultCenter.ID, "P2", template.Config, raw, time.Now())
	if err != nil {
		return nil, err
	}
	if err := webhookMappingResultsError(results); err != nil {
		return nil, err
	}
	s.logWebhookTruncatedAlerts(faultCenter, template, raw)

	now := time.Now()
	alerts := make([]normalizedWebhookAlert, 0, len(results))
	for _, result := range results {
		alerts = append(alerts, result.alert)
	}
	response := types.ResponseWebhookIngest{}
	for _, alert := range alerts {
		accepted, err := s.ingestWebhookAlert(faultCenter, template.ID, alert, now.Unix())
		if err != nil {
			return nil, err
		}
		if accepted {
			response.Accepted++
		} else {
			response.Ignored++
		}
	}
	return response, nil
}

// recordWebhookSample 记录原始上报内容，供前端配置映射时作为样例使用。
func (s webhookIntegrationService) recordWebhookSample(tenantId, faultCenterId, templateId string, raw []byte) error {
	if len(raw) == 0 {
		return fmt.Errorf("webhook 请求体不能为空")
	}
	if len(raw) > webhookSampleMaxBytes {
		return fmt.Errorf("样例 JSON 过大，不能超过 %d KB", webhookSampleMaxBytes/1024)
	}
	repo := s.ctx.DB.AlertWebhookMappingTemplate()
	err := repo.CreateSample(models.AlertWebhookIngestSample{
		TenantId:      tenantId,
		FaultCenterId: faultCenterId,
		TemplateId:    templateId,
		Payload:       string(raw),
		ReceivedAt:    time.Now().Unix(),
	})
	if err != nil {
		return err
	}
	return repo.TrimSamples(tenantId, faultCenterId, templateId, webhookSampleMaxKeep)
}

func (s webhookIntegrationService) logWebhookTruncatedAlerts(faultCenter models.FaultCenter, template models.AlertWebhookMappingTemplate, raw []byte) {
	var payload struct {
		TruncatedAlerts int64 `json:"truncatedAlerts"`
	}
	if err := json.Unmarshal(raw, &payload); err == nil && payload.TruncatedAlerts > 0 {
		logc.Infof(s.ctx.Ctx, "Webhook 存在截断告警: faultCenter=%s, template=%s, truncated=%d", faultCenter.ID, template.ID, payload.TruncatedAlerts)
	}
}

func validateWebhookStringMap(values map[string]string, maxEntries, maxValueLength int) error {
	if len(values) > maxEntries {
		return fmt.Errorf("字段数量不能超过 %d", maxEntries)
	}
	for key, value := range values {
		if strings.TrimSpace(key) == "" || len(key) > 128 {
			return fmt.Errorf("字段名长度必须为 1～128 个字符")
		}
		if len(value) > maxValueLength {
			return fmt.Errorf("字段 %s 的值不能超过 %d 个字符", key, maxValueLength)
		}
	}
	return nil
}

func formatWebhookAnnotations(values map[string]string) string {
	keys := make([]string, 0, len(values))
	for key := range values {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	parts := make([]string, 0, len(keys))
	for _, key := range keys {
		parts = append(parts, fmt.Sprintf("%s: %s", key, values[key]))
	}
	return strings.Join(parts, "\n")
}

func (s webhookIntegrationService) ingestWebhookAlert(faultCenter models.FaultCenter, templateId string, alert normalizedWebhookAlert, receivedAt int64) (bool, error) {
	unlock, err := s.lockWebhookAlert(faultCenter.ID, alert.fingerprint)
	if err != nil {
		return false, err
	}
	defer unlock()

	internalFingerprint := webhookEventFingerprint(faultCenter.ID, alert.fingerprint)
	current, err := s.ctx.Redis.Alert().GetEventFromCache(faultCenter.TenantId, faultCenter.ID, internalFingerprint)
	if err != nil && err != redis.Nil {
		return false, err
	}
	if alert.status == "firing" && current.Fingerprint != "" && (current.IsRecovered || current.Status == models.StateRecovered) {
		current, err = s.waitForRecoveredWebhookEvent(faultCenter, internalFingerprint)
		if err != nil {
			return false, err
		}
	}
	eventTime := alert.startsAt
	if alert.status == "resolved" {
		eventTime = alert.endsAt
	}
	if eventTime == 0 {
		eventTime = receivedAt
	}
	if current.Fingerprint != "" && current.SourceEventTime > 0 && eventTime < current.SourceEventTime {
		return false, nil
	}

	if alert.status == "resolved" {
		return s.resolveWebhookAlert(faultCenter, templateId, current, alert, internalFingerprint, eventTime, receivedAt)
	}
	return s.fireWebhookAlert(faultCenter, templateId, current, alert, internalFingerprint, eventTime, receivedAt)
}

func (s webhookIntegrationService) waitForRecoveredWebhookEvent(faultCenter models.FaultCenter, fingerprint string) (models.AlertCurEvent, error) {
	deadline := time.Now().Add(webhookRecoveryCleanupWait)
	for {
		if time.Now().After(deadline) {
			return models.AlertCurEvent{}, fmt.Errorf("上一事件正在恢复，请稍后重试")
		}
		time.Sleep(100 * time.Millisecond)
		current, err := s.ctx.Redis.Alert().GetEventFromCache(faultCenter.TenantId, faultCenter.ID, fingerprint)
		if err == redis.Nil {
			return models.AlertCurEvent{}, nil
		}
		if err != nil {
			return current, err
		}
		if !current.IsRecovered && current.Status != models.StateRecovered {
			return current, nil
		}
	}
}

func (s webhookIntegrationService) fireWebhookAlert(faultCenter models.FaultCenter, templateId string, current models.AlertCurEvent, alert normalizedWebhookAlert, fingerprint string, eventTime, receivedAt int64) (bool, error) {
	if current.Fingerprint != "" && (current.IsRecovered || current.Status == models.StateRecovered) {
		return false, fmt.Errorf("上一事件正在恢复，请稍后重试")
	}

	event := buildWebhookEvent(faultCenter, templateId, alert, fingerprint, eventTime, receivedAt)
	if current.Fingerprint == "" {
		event.Status = models.StateAlerting
		event.FirstTriggerTime = eventTime
	} else {
		event.EventId = current.EventId
		event.FirstTriggerTime = current.FirstTriggerTime
		event.LastSendTime = current.LastSendTime
		event.ConfirmState = current.ConfirmState
		event.Status = current.Status
		switch current.Status {
		case models.StatePreAlert, models.StatePendingRecovery:
			if err := event.TransitionStatus(models.StateAlerting); err != nil {
				return false, err
			}
		case models.StateAlerting, models.StateMuting, models.StateProcessing, models.StateSuppression:
			// 重复触发只更新事件内容，保留认领、静默和抑制状态。
		default:
			event.Status = models.StateAlerting
		}
	}
	event.FaultCenter = s.ctx.Redis.FaultCenter().GetFaultCenterInfo(models.BuildFaultCenterInfoCacheKey(event.TenantId, event.FaultCenterId))
	s.ctx.Redis.Alert().PushAlertEvent(&event)
	return true, nil
}

func (s webhookIntegrationService) resolveWebhookAlert(faultCenter models.FaultCenter, templateId string, current models.AlertCurEvent, alert normalizedWebhookAlert, fingerprint string, eventTime, receivedAt int64) (bool, error) {
	if current.Fingerprint == "" || current.IsRecovered || current.Status == models.StateRecovered {
		return false, nil
	}

	updated := buildWebhookEvent(faultCenter, templateId, alert, fingerprint, eventTime, receivedAt)
	updated.EventId = current.EventId
	updated.FirstTriggerTime = current.FirstTriggerTime
	updated.LastSendTime = current.LastSendTime
	updated.ConfirmState = current.ConfirmState
	updated.Status = current.Status
	updated.FaultCenter = s.ctx.Redis.FaultCenter().GetFaultCenterInfo(models.BuildFaultCenterInfoCacheKey(updated.TenantId, updated.FaultCenterId))
	if updated.Status != models.StatePendingRecovery {
		if err := updated.TransitionStatus(models.StatePendingRecovery); err != nil {
			return false, err
		}
	}
	if err := updated.TransitionStatus(models.StateRecovered); err != nil {
		return false, err
	}
	updated.RecoverTime = eventTime
	s.ctx.Redis.Alert().PushAlertEvent(&updated)
	return true, nil
}

func buildWebhookEvent(faultCenter models.FaultCenter, templateId string, alert normalizedWebhookAlert, fingerprint string, eventTime, receivedAt int64) models.AlertCurEvent {
	labels := make(map[string]interface{}, len(alert.labels)+3)
	for key, value := range alert.labels {
		labels[key] = value
	}
	labels["fingerprint"] = alert.fingerprint
	return models.AlertCurEvent{
		TenantId:         faultCenter.TenantId,
		EventId:          tools.RandEventID(),
		RuleId:           webhookRuleID(faultCenter.ID, alert.name),
		RuleName:         alert.name,
		DatasourceType:   alert.sourceType,
		DatasourceId:     templateId,
		Fingerprint:      fingerprint,
		Severity:         alert.severity,
		Labels:           labels,
		Annotations:      alert.annotations,
		FirstTriggerTime: eventTime,
		LastEvalTime:     receivedAt,
		FaultCenterId:    faultCenter.ID,
		SourceEventTime:  eventTime,
	}
}

func webhookEventFingerprint(faultCenterID, sourceFingerprint string) string {
	sum := sha256.Sum256([]byte(faultCenterID + ":" + sourceFingerprint))
	return hex.EncodeToString(sum[:])
}

func webhookRuleID(faultCenterID, name string) string {
	sum := sha256.Sum256([]byte(faultCenterID + ":" + name))
	return "webhook-" + hex.EncodeToString(sum[:])[:16]
}

func (s webhookIntegrationService) allowWebhookRequest(faultCenterID string) error {
	client := s.ctx.Redis.Redis()
	key := fmt.Sprintf("w8t:webhook:rate:%s", faultCenterID)
	count, err := client.Incr(key).Result()
	if err != nil {
		return err
	}
	if count == 1 {
		if err := client.Expire(key, time.Minute).Err(); err != nil {
			return err
		}
	}
	if count > webhookMaxRequestsPerMin {
		return fmt.Errorf("webhook 上报频率超限，请稍后重试")
	}
	return nil
}

func (s webhookIntegrationService) lockWebhookAlert(faultCenterID, fingerprint string) (func(), error) {
	client := s.ctx.Redis.Redis()
	key := fmt.Sprintf("w8t:webhook:lock:%s", webhookEventFingerprint(faultCenterID, fingerprint))
	owner := tools.RandId()
	deadline := time.Now().Add(webhookLockWait)
	for {
		locked, err := client.SetNX(key, owner, webhookLockTTL).Result()
		if err != nil {
			return nil, err
		}
		if locked {
			unlock := func() {
				const script = `if redis.call("get", KEYS[1]) == ARGV[1] then return redis.call("del", KEYS[1]) else return 0 end`
				_ = client.Eval(script, []string{key}, owner).Err()
			}
			return unlock, nil
		}
		if time.Now().After(deadline) {
			return nil, fmt.Errorf("相同指纹的告警正在处理，请稍后重试")
		}
		time.Sleep(50 * time.Millisecond)
	}
}
