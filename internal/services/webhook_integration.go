package services

import (
	"fmt"
	"strings"
	"time"
	"watchAlert/internal/ctx"
	"watchAlert/internal/models"
	"watchAlert/internal/types"
	"watchAlert/pkg/tools"
)

const webhookIntegrationNameMaxLength = 128

type (
	webhookIntegrationService struct {
		ctx *ctx.Context
	}

	InterWebhookIntegrationService interface {
		Create(req interface{}) (interface{}, interface{})
		Update(req interface{}) (interface{}, interface{})
		Delete(req interface{}) (interface{}, interface{})
		List(req interface{}) (interface{}, interface{})
		Get(req interface{}) (interface{}, interface{})
		ChangeStatus(req interface{}) (interface{}, interface{})
		RotateToken(req interface{}) (interface{}, interface{})
		Ingest(integration models.AlertWebhookIntegration, req interface{}) (interface{}, interface{})
	}
)

func newInterWebhookIntegrationService(ctx *ctx.Context) InterWebhookIntegrationService {
	return &webhookIntegrationService{ctx: ctx}
}

func (s webhookIntegrationService) Create(req interface{}) (interface{}, interface{}) {
	r := req.(*types.RequestWebhookIntegrationCreate)
	name, source, severity, err := validateWebhookIntegrationConfig(r.TenantId, r.Name, r.Source, r.DefaultSeverity)
	if err != nil {
		return nil, err
	}
	if err := s.validateWebhookFaultCenter(r.TenantId, r.FaultCenterId); err != nil {
		return nil, err
	}

	token, tokenHash, err := tools.GenerateWebhookToken()
	if err != nil {
		return nil, err
	}
	now := time.Now().Unix()
	enabled := true
	if r.Enabled != nil {
		enabled = *r.Enabled
	}
	item := models.AlertWebhookIntegration{
		ID:              "whi-" + tools.RandId(),
		TenantId:        r.TenantId,
		Name:            name,
		Source:          source,
		TokenHash:       tokenHash,
		FaultCenterId:   r.FaultCenterId,
		DefaultSeverity: severity,
		Enabled:         enabled,
		CreateBy:        r.CreateBy,
		CreateAt:        now,
		UpdateAt:        now,
	}
	if err := s.ctx.DB.AlertWebhookIntegration().Create(item); err != nil {
		return nil, err
	}
	return types.ResponseWebhookIntegrationToken{ID: item.ID, Token: token}, nil
}

func (s webhookIntegrationService) Update(req interface{}) (interface{}, interface{}) {
	r := req.(*types.RequestWebhookIntegrationUpdate)
	item, err := s.getWebhookIntegration(r.TenantId, r.ID)
	if err != nil {
		return nil, err
	}
	name, _, severity, err := validateWebhookIntegrationConfig(r.TenantId, r.Name, item.Source, r.DefaultSeverity)
	if err != nil {
		return nil, err
	}
	if err := s.validateWebhookFaultCenter(r.TenantId, r.FaultCenterId); err != nil {
		return nil, err
	}

	item.Name = name
	item.FaultCenterId = r.FaultCenterId
	item.DefaultSeverity = severity
	item.UpdateAt = time.Now().Unix()
	if err := s.ctx.DB.AlertWebhookIntegration().Update(item); err != nil {
		return nil, err
	}
	return nil, nil
}

func (s webhookIntegrationService) Delete(req interface{}) (interface{}, interface{}) {
	r := req.(*types.RequestWebhookIntegrationQuery)
	if _, err := s.getWebhookIntegration(r.TenantId, r.ID); err != nil {
		return nil, err
	}
	if err := s.ctx.DB.AlertWebhookIntegration().Delete(r.TenantId, r.ID); err != nil {
		return nil, err
	}
	return nil, nil
}

func (s webhookIntegrationService) List(req interface{}) (interface{}, interface{}) {
	r := req.(*types.RequestWebhookIntegrationQuery)
	items, err := s.ctx.DB.AlertWebhookIntegration().List(r.TenantId, strings.TrimSpace(r.Query))
	if err != nil {
		return nil, err
	}
	return items, nil
}

func (s webhookIntegrationService) Get(req interface{}) (interface{}, interface{}) {
	r := req.(*types.RequestWebhookIntegrationQuery)
	item, err := s.getWebhookIntegration(r.TenantId, r.ID)
	if err != nil {
		return nil, err
	}
	return item, nil
}

func (s webhookIntegrationService) ChangeStatus(req interface{}) (interface{}, interface{}) {
	r := req.(*types.RequestWebhookIntegrationStatus)
	if _, err := s.getWebhookIntegration(r.TenantId, r.ID); err != nil {
		return nil, err
	}
	if err := s.ctx.DB.AlertWebhookIntegration().SetEnabled(r.TenantId, r.ID, r.Enabled, time.Now().Unix()); err != nil {
		return nil, err
	}
	return nil, nil
}

func (s webhookIntegrationService) RotateToken(req interface{}) (interface{}, interface{}) {
	r := req.(*types.RequestWebhookIntegrationQuery)
	item, err := s.getWebhookIntegration(r.TenantId, r.ID)
	if err != nil {
		return nil, err
	}
	token, tokenHash, err := tools.GenerateWebhookToken()
	if err != nil {
		return nil, err
	}
	if err := s.ctx.DB.AlertWebhookIntegration().UpdateTokenHash(item.TenantId, item.ID, tokenHash, time.Now().Unix()); err != nil {
		return nil, err
	}
	return types.ResponseWebhookIntegrationToken{ID: item.ID, Token: token}, nil
}

func (s webhookIntegrationService) getWebhookIntegration(tenantId, id string) (models.AlertWebhookIntegration, error) {
	item, exists, err := s.ctx.DB.AlertWebhookIntegration().Get(tenantId, id)
	if err != nil {
		return item, err
	}
	if !exists {
		return item, fmt.Errorf("接入配置不存在")
	}
	return item, nil
}

func (s webhookIntegrationService) validateWebhookFaultCenter(tenantId, faultCenterId string) error {
	if strings.TrimSpace(tenantId) == "" || strings.TrimSpace(faultCenterId) == "" {
		return fmt.Errorf("租户ID和故障中心ID不能为空")
	}
	faultCenter, err := s.ctx.DB.FaultCenter().Get(tenantId, faultCenterId, "")
	if err != nil {
		return fmt.Errorf("目标故障中心不存在")
	}
	if faultCenter.TenantId != tenantId || faultCenter.ID != faultCenterId {
		return fmt.Errorf("目标故障中心不存在")
	}
	return nil
}

func validateWebhookIntegrationConfig(tenantId, name, source, severity string) (string, string, string, error) {
	if strings.TrimSpace(tenantId) == "" {
		return "", "", "", fmt.Errorf("租户ID不能为空")
	}
	name = strings.TrimSpace(name)
	if name == "" || len(name) > webhookIntegrationNameMaxLength {
		return "", "", "", fmt.Errorf("接入名称长度必须为 1～128 个字符")
	}
	source = strings.TrimSpace(source)
	if source == "" {
		source = models.WebhookSourceGeneric
	}
	if source != models.WebhookSourceGeneric {
		return "", "", "", fmt.Errorf("当前仅支持 generic 接入")
	}
	severity, err := normalizeWebhookSeverity(severity, "P2")
	if err != nil {
		return "", "", "", err
	}
	return name, source, severity, nil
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
