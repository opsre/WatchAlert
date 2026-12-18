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

type (
	webhookMappingTemplateService struct {
		ctx *ctx.Context
	}

	InterWebhookMappingTemplateService interface {
		Create(req interface{}) (interface{}, interface{})
		Update(req interface{}) (interface{}, interface{})
		Delete(req interface{}) (interface{}, interface{})
		List(req interface{}) (interface{}, interface{})
		Get(req interface{}) (interface{}, interface{})
		Copy(req interface{}) (interface{}, interface{})
		Preview(req interface{}) (interface{}, interface{})
	}
)

func newInterWebhookMappingTemplateService(ctx *ctx.Context) InterWebhookMappingTemplateService {
	return &webhookMappingTemplateService{ctx: ctx}
}

func (s webhookMappingTemplateService) Create(req interface{}) (interface{}, interface{}) {
	r := req.(*types.RequestWebhookMappingTemplateCreate)
	name, description, sourceType, err := validateWebhookMappingTemplateMetadata(r.TenantId, r.Name, r.Description, r.SourceType)
	if err != nil {
		return nil, err
	}
	if err := validateWebhookMappingConfig(r.Config); err != nil {
		return nil, err
	}
	now := time.Now().Unix()
	item := models.AlertWebhookMappingTemplate{
		ID:          "wmt-" + tools.RandId(),
		TenantId:    r.TenantId,
		Name:        name,
		Description: description,
		SourceType:  sourceType,
		BuiltIn:     false,
		Config:      r.Config,
		CreateBy:    r.CreateBy,
		CreateAt:    now,
		UpdateAt:    now,
	}
	if err := s.ctx.DB.AlertWebhookMappingTemplate().Create(item); err != nil {
		return nil, err
	}
	return item, nil
}

func (s webhookMappingTemplateService) Update(req interface{}) (interface{}, interface{}) {
	r := req.(*types.RequestWebhookMappingTemplateUpdate)
	item, err := s.getCustomWebhookMappingTemplate(r.TenantId, r.ID)
	if err != nil {
		return nil, err
	}
	name, description, sourceType, err := validateWebhookMappingTemplateMetadata(r.TenantId, r.Name, r.Description, r.SourceType)
	if err != nil {
		return nil, err
	}
	if err := validateWebhookMappingConfig(r.Config); err != nil {
		return nil, err
	}
	item.Name = name
	item.Description = description
	item.SourceType = sourceType
	item.Config = r.Config
	item.UpdateAt = time.Now().Unix()
	if err := s.ctx.DB.AlertWebhookMappingTemplate().Update(item); err != nil {
		return nil, err
	}
	if err := s.setWebhookMappingTemplateReferenceCount(&item, r.TenantId); err != nil {
		return nil, err
	}
	return item, nil
}

func (s webhookMappingTemplateService) Delete(req interface{}) (interface{}, interface{}) {
	r := req.(*types.RequestWebhookMappingTemplateQuery)
	item, err := s.getCustomWebhookMappingTemplate(r.TenantId, r.ID)
	if err != nil {
		return nil, err
	}
	count, err := s.ctx.DB.AlertWebhookIntegration().CountByMappingTemplate(r.TenantId, item.ID)
	if err != nil {
		return nil, err
	}
	if count > 0 {
		return nil, fmt.Errorf("映射模板仍被 %d 个 Webhook 引用，请先更换相关 Webhook 的模板", count)
	}
	if err := s.ctx.DB.AlertWebhookMappingTemplate().Delete(r.TenantId, r.ID); err != nil {
		return nil, err
	}
	return nil, nil
}

func (s webhookMappingTemplateService) List(req interface{}) (interface{}, interface{}) {
	r := req.(*types.RequestWebhookMappingTemplateQuery)
	items, err := s.ctx.DB.AlertWebhookMappingTemplate().List(r.TenantId, strings.TrimSpace(r.Query))
	if err != nil {
		return nil, err
	}
	for i := range items {
		if err := s.setWebhookMappingTemplateReferenceCount(&items[i], r.TenantId); err != nil {
			return nil, err
		}
	}
	return items, nil
}

func (s webhookMappingTemplateService) Get(req interface{}) (interface{}, interface{}) {
	r := req.(*types.RequestWebhookMappingTemplateQuery)
	item, err := s.getVisibleWebhookMappingTemplate(r.TenantId, r.ID)
	if err != nil {
		return nil, err
	}
	if err := s.setWebhookMappingTemplateReferenceCount(&item, r.TenantId); err != nil {
		return nil, err
	}
	return item, nil
}

func (s webhookMappingTemplateService) Copy(req interface{}) (interface{}, interface{}) {
	r := req.(*types.RequestWebhookMappingTemplateCopy)
	source, err := s.getVisibleWebhookMappingTemplate(r.TenantId, r.SourceTemplateId)
	if err != nil {
		return nil, err
	}
	name := r.Name
	if strings.TrimSpace(name) == "" {
		name = source.Name + " - Copy"
	}
	description := r.Description
	if strings.TrimSpace(description) == "" {
		description = source.Description
	}
	name, description, sourceType, err := validateWebhookMappingTemplateMetadata(r.TenantId, name, description, source.SourceType)
	if err != nil {
		return nil, err
	}
	now := time.Now().Unix()
	item := models.AlertWebhookMappingTemplate{
		ID:          "wmt-" + tools.RandId(),
		TenantId:    r.TenantId,
		Name:        name,
		Description: description,
		SourceType:  sourceType,
		BuiltIn:     false,
		Config:      source.Config,
		CreateBy:    r.CreateBy,
		CreateAt:    now,
		UpdateAt:    now,
	}
	if err := s.ctx.DB.AlertWebhookMappingTemplate().Create(item); err != nil {
		return nil, err
	}
	return item, nil
}

func (s webhookMappingTemplateService) Preview(req interface{}) (interface{}, interface{}) {
	r := req.(*types.RequestWebhookMappingTemplatePreview)
	if len(r.Sample) == 0 {
		return nil, fmt.Errorf("样例 JSON 不能为空")
	}
	if r.TemplateId != "" && r.Config != nil {
		return nil, fmt.Errorf("templateId 和 config 不能同时指定")
	}
	config := r.Config
	sourceType := models.WebhookSourceCustom
	if r.TemplateId != "" {
		item, err := s.getVisibleWebhookMappingTemplate(r.TenantId, r.TemplateId)
		if err != nil {
			return nil, err
		}
		config = &item.Config
		sourceType = item.SourceType
	}
	if config == nil {
		return nil, fmt.Errorf("必须指定 templateId 或 config")
	}
	severity, err := normalizeWebhookSeverity(r.DefaultSeverity, "P2")
	if err != nil {
		return nil, err
	}
	results, err := transformWebhookPayload(sourceType, "Webhook 预览", severity, *config, r.Sample, time.Now())
	if err != nil {
		return nil, err
	}
	response := types.ResponseWebhookMappingPreview{
		Valid:  true,
		Alerts: make([]types.ResponseWebhookMappingPreviewItem, 0, len(results)),
	}
	for index, result := range results {
		item := types.ResponseWebhookMappingPreviewItem{Index: index}
		if result.err != nil {
			response.Valid = false
			item.Error = result.err.Error()
		} else {
			alert := responseWebhookMappedAlert(result.alert)
			item.Alert = &alert
		}
		response.Alerts = append(response.Alerts, item)
	}
	return response, nil
}

func (s webhookMappingTemplateService) getVisibleWebhookMappingTemplate(tenantId, id string) (models.AlertWebhookMappingTemplate, error) {
	item, exists, err := s.ctx.DB.AlertWebhookMappingTemplate().GetVisible(tenantId, id)
	if err != nil {
		return item, err
	}
	if !exists {
		return item, fmt.Errorf("映射模板不存在")
	}
	return item, nil
}

func (s webhookMappingTemplateService) getCustomWebhookMappingTemplate(tenantId, id string) (models.AlertWebhookMappingTemplate, error) {
	item, exists, err := s.ctx.DB.AlertWebhookMappingTemplate().GetCustom(tenantId, id)
	if err != nil {
		return item, err
	}
	if !exists {
		return item, fmt.Errorf("自定义映射模板不存在，内置模板只读")
	}
	return item, nil
}

func (s webhookMappingTemplateService) setWebhookMappingTemplateReferenceCount(item *models.AlertWebhookMappingTemplate, tenantId string) error {
	count, err := s.ctx.DB.AlertWebhookIntegration().CountByMappingTemplate(tenantId, item.ID)
	if err != nil {
		return err
	}
	item.ReferenceCount = count
	return nil
}

func validateWebhookMappingTemplateMetadata(tenantId, name, description, sourceType string) (string, string, string, error) {
	if strings.TrimSpace(tenantId) == "" {
		return "", "", "", fmt.Errorf("租户ID不能为空")
	}
	name = strings.TrimSpace(name)
	if name == "" || len(name) > 128 {
		return "", "", "", fmt.Errorf("模板名称长度必须为 1～128 个字符")
	}
	description = strings.TrimSpace(description)
	if len(description) > 512 {
		return "", "", "", fmt.Errorf("模板描述不能超过 512 个字符")
	}
	sourceType = strings.TrimSpace(sourceType)
	if sourceType == "" {
		sourceType = models.WebhookSourceCustom
	}
	if len(sourceType) > 32 {
		return "", "", "", fmt.Errorf("来源类型不能超过 32 个字符")
	}
	for _, char := range sourceType {
		if (char < 'a' || char > 'z') && (char < 'A' || char > 'Z') &&
			(char < '0' || char > '9') && char != '_' && char != '-' {
			return "", "", "", fmt.Errorf("来源类型仅支持字母、数字、下划线和连字符")
		}
	}
	return name, description, sourceType, nil
}

func responseWebhookMappedAlert(alert normalizedWebhookAlert) types.ResponseWebhookMappedAlert {
	return types.ResponseWebhookMappedAlert{
		Name:        alert.name,
		Status:      alert.status,
		Fingerprint: alert.fingerprint,
		Severity:    alert.severity,
		Labels:      alert.labels,
		Annotations: alert.annotationMap,
		StartsAt:    alert.startsAt,
		EndsAt:      alert.endsAt,
	}
}
