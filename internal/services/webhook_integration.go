package services

import (
	"fmt"
	"strings"
	"watchAlert/internal/ctx"
	"watchAlert/internal/models"
)

type (
	webhookIntegrationService struct {
		ctx *ctx.Context
	}

	InterWebhookIntegrationService interface {
		Ingest(faultCenterId, templateId string, req interface{}) (interface{}, interface{})
	}
)

func newInterWebhookIntegrationService(ctx *ctx.Context) InterWebhookIntegrationService {
	return &webhookIntegrationService{ctx: ctx}
}

func (s webhookIntegrationService) getWebhookMappingTemplate(tenantId, templateId string) (models.AlertWebhookMappingTemplate, error) {
	templateId = strings.TrimSpace(templateId)
	if templateId == "" {
		return models.AlertWebhookMappingTemplate{}, fmt.Errorf("映射模板ID不能为空，请通过上报地址 t 参数指定模板")
	}
	item, exists, err := s.ctx.DB.AlertWebhookMappingTemplate().Get(tenantId, templateId)
	if err != nil {
		return item, err
	}
	if !exists {
		return item, fmt.Errorf("映射模板不存在或不属于当前租户")
	}
	return item, nil
}

func normalizeWebhookSeverity(value, defaultValue string) (string, error) {
	value = strings.TrimSpace(value)
	if value == "" {
		return defaultValue, nil
	}
	switch strings.ToLower(value) {
	case "p0", "critical":
		return "P0", nil
	case "p1", "warning":
		return "P1", nil
	case "p2", "info":
		return "P2", nil
	default:
		return "", fmt.Errorf("不支持的告警等级: %s", value)
	}
}
