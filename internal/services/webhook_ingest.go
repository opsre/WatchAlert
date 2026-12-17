package services

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"sort"
	"strings"
	"time"
	"watchAlert/internal/models"
	"watchAlert/internal/types"
	"watchAlert/pkg/tools"

	"github.com/go-redis/redis"
)

const (
	webhookMaxAlertsPerRequest = 100
	webhookMaxRequestsPerMin   = 60
	webhookLockWait            = 3 * time.Second
	webhookLockTTL             = 10 * time.Second
	webhookRecoveryCleanupWait = 5 * time.Second
	webhookMaxFutureSkew       = 5 * time.Minute
)

type normalizedWebhookAlert struct {
	name        string
	status      string
	fingerprint string
	severity    string
	labels      map[string]string
	annotations string
	startsAt    int64
	endsAt      int64
}

func (s webhookIntegrationService) Ingest(integration models.AlertWebhookIntegration, req interface{}) (interface{}, interface{}) {
	if integration.Source != models.WebhookSourceGeneric {
		return nil, fmt.Errorf("不支持的 webhook 来源: %s", integration.Source)
	}
	r := req.(*types.RequestWebhookIngest)
	if r.Version != "v1" {
		return nil, fmt.Errorf("上报版本仅支持 v1")
	}
	if len(r.Alerts) == 0 || len(r.Alerts) > webhookMaxAlertsPerRequest {
		return nil, fmt.Errorf("alerts 数量必须为 1～100")
	}
	if err := s.allowWebhookRequest(integration.ID); err != nil {
		return nil, err
	}

	now := time.Now()
	alerts := make([]normalizedWebhookAlert, 0, len(r.Alerts))
	for _, item := range r.Alerts {
		alert, err := normalizeWebhookAlert(item, integration.DefaultSeverity, now)
		if err != nil {
			return nil, err
		}
		alerts = append(alerts, alert)
	}

	result := types.ResponseWebhookIngest{}
	for _, alert := range alerts {
		accepted, err := s.ingestWebhookAlert(integration, alert, now.Unix())
		if err != nil {
			return nil, err
		}
		if accepted {
			result.Accepted++
		} else {
			result.Ignored++
		}
	}
	return result, nil
}

func normalizeWebhookAlert(item types.RequestWebhookAlert, defaultSeverity string, now time.Time) (normalizedWebhookAlert, error) {
	var result normalizedWebhookAlert
	result.name = strings.TrimSpace(item.Name)
	result.status = strings.ToLower(strings.TrimSpace(item.Status))
	result.fingerprint = strings.TrimSpace(item.Fingerprint)
	if result.name == "" || len(result.name) > 256 {
		return result, fmt.Errorf("告警名称长度必须为 1～256 个字符")
	}
	if result.fingerprint == "" || len(result.fingerprint) > 256 {
		return result, fmt.Errorf("fingerprint 长度必须为 1～256 个字符")
	}
	if result.status != "firing" && result.status != "resolved" {
		return result, fmt.Errorf("告警 %s 的 status 仅支持 firing 或 resolved", result.name)
	}

	severity, err := normalizeWebhookSeverity(item.Severity, defaultSeverity)
	if err != nil {
		return result, err
	}
	result.severity = severity
	if err := validateWebhookStringMap(item.Labels, 50, 1024); err != nil {
		return result, fmt.Errorf("labels 校验失败: %v", err)
	}
	if err := validateWebhookStringMap(item.Annotations, 20, 4096); err != nil {
		return result, fmt.Errorf("annotations 校验失败: %v", err)
	}
	result.labels = item.Labels
	result.annotations = formatWebhookAnnotations(item.Annotations)

	result.startsAt, err = parseWebhookTimestamp(item.StartsAt, now)
	if err != nil {
		return result, fmt.Errorf("startsAt 格式错误: %v", err)
	}
	result.endsAt, err = parseWebhookTimestamp(item.EndsAt, now)
	if err != nil {
		return result, fmt.Errorf("endsAt 格式错误: %v", err)
	}
	if result.startsAt > 0 && result.endsAt > 0 && result.endsAt < result.startsAt {
		return result, fmt.Errorf("endsAt 不能早于 startsAt")
	}
	return result, nil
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

func parseWebhookTimestamp(value string, now time.Time) (int64, error) {
	value = strings.TrimSpace(value)
	if value == "" {
		return 0, nil
	}
	parsed, err := time.Parse(time.RFC3339, value)
	if err != nil {
		return 0, err
	}
	if parsed.After(now.Add(webhookMaxFutureSkew)) {
		return 0, fmt.Errorf("时间不能晚于当前时间 5 分钟以上")
	}
	return parsed.Unix(), nil
}

func (s webhookIntegrationService) ingestWebhookAlert(integration models.AlertWebhookIntegration, alert normalizedWebhookAlert, receivedAt int64) (bool, error) {
	unlock, err := s.lockWebhookAlert(integration.ID, alert.fingerprint)
	if err != nil {
		return false, err
	}
	defer unlock()

	internalFingerprint := webhookEventFingerprint(integration.ID, alert.fingerprint)
	current, err := s.ctx.Redis.Alert().GetEventFromCache(integration.TenantId, integration.FaultCenterId, internalFingerprint)
	if err != nil && err != redis.Nil {
		return false, err
	}
	if alert.status == "firing" && current.Fingerprint != "" && (current.IsRecovered || current.Status == models.StateRecovered) {
		current, err = s.waitForRecoveredWebhookEvent(integration, internalFingerprint)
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
		return s.resolveWebhookAlert(integration, current, alert, internalFingerprint, eventTime, receivedAt)
	}
	return s.fireWebhookAlert(integration, current, alert, internalFingerprint, eventTime, receivedAt)
}

func (s webhookIntegrationService) waitForRecoveredWebhookEvent(integration models.AlertWebhookIntegration, fingerprint string) (models.AlertCurEvent, error) {
	deadline := time.Now().Add(webhookRecoveryCleanupWait)
	for {
		if time.Now().After(deadline) {
			return models.AlertCurEvent{}, fmt.Errorf("上一事件正在恢复，请稍后重试")
		}
		time.Sleep(100 * time.Millisecond)
		current, err := s.ctx.Redis.Alert().GetEventFromCache(integration.TenantId, integration.FaultCenterId, fingerprint)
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

func (s webhookIntegrationService) fireWebhookAlert(integration models.AlertWebhookIntegration, current models.AlertCurEvent, alert normalizedWebhookAlert, fingerprint string, eventTime, receivedAt int64) (bool, error) {
	if current.Fingerprint != "" && (current.IsRecovered || current.Status == models.StateRecovered) {
		return false, fmt.Errorf("上一事件正在恢复，请稍后重试")
	}

	event := buildWebhookEvent(integration, alert, fingerprint, eventTime, receivedAt)
	if current.Fingerprint == "" {
		event.Status = models.StatePreAlert
		if err := event.TransitionStatus(models.StateAlerting); err != nil {
			return false, err
		}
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
			event.Status = models.StatePreAlert
			if err := event.TransitionStatus(models.StateAlerting); err != nil {
				return false, err
			}
		}
	}
	event.FaultCenter = s.ctx.Redis.FaultCenter().GetFaultCenterInfo(models.BuildFaultCenterInfoCacheKey(event.TenantId, event.FaultCenterId))
	s.ctx.Redis.Alert().PushAlertEvent(&event)
	return true, nil
}

func (s webhookIntegrationService) resolveWebhookAlert(integration models.AlertWebhookIntegration, current models.AlertCurEvent, alert normalizedWebhookAlert, fingerprint string, eventTime, receivedAt int64) (bool, error) {
	if current.Fingerprint == "" || current.IsRecovered || current.Status == models.StateRecovered {
		return false, nil
	}

	updated := buildWebhookEvent(integration, alert, fingerprint, eventTime, receivedAt)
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

func buildWebhookEvent(integration models.AlertWebhookIntegration, alert normalizedWebhookAlert, fingerprint string, eventTime, receivedAt int64) models.AlertCurEvent {
	labels := make(map[string]interface{}, len(alert.labels)+3)
	for key, value := range alert.labels {
		labels[key] = value
	}
	labels["fingerprint"] = alert.fingerprint
	labels["webhook_source"] = integration.Source
	labels["webhook_integration_id"] = integration.ID
	return models.AlertCurEvent{
		TenantId:         integration.TenantId,
		EventId:          tools.RandEventID(),
		RuleId:           webhookRuleID(integration.ID, alert.name),
		RuleName:         alert.name,
		DatasourceType:   "Webhook",
		DatasourceId:     integration.ID,
		Fingerprint:      fingerprint,
		Severity:         alert.severity,
		Labels:           labels,
		Annotations:      alert.annotations,
		FirstTriggerTime: eventTime,
		LastEvalTime:     receivedAt,
		FaultCenterId:    integration.FaultCenterId,
		SourceEventTime:  eventTime,
	}
}

func webhookEventFingerprint(integrationID, sourceFingerprint string) string {
	sum := sha256.Sum256([]byte(integrationID + ":" + sourceFingerprint))
	return hex.EncodeToString(sum[:])
}

func webhookRuleID(integrationID, name string) string {
	sum := sha256.Sum256([]byte(integrationID + ":" + name))
	return "webhook-" + hex.EncodeToString(sum[:])[:16]
}

func (s webhookIntegrationService) allowWebhookRequest(integrationID string) error {
	client := s.ctx.Redis.Redis()
	key := fmt.Sprintf("w8t:webhook:rate:%s", integrationID)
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

func (s webhookIntegrationService) lockWebhookAlert(integrationID, fingerprint string) (func(), error) {
	client := s.ctx.Redis.Redis()
	key := fmt.Sprintf("w8t:webhook:lock:%s", webhookEventFingerprint(integrationID, fingerprint))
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
