package repo

import (
	"encoding/json"
	"errors"
	"fmt"
	"watchAlert/internal/models"

	"gorm.io/gorm"
)

type (
	AlertWebhookMappingTemplateRepo struct {
		entryRepo
	}

	InterAlertWebhookMappingTemplateRepo interface {
		List(tenantId, query string) ([]models.AlertWebhookMappingTemplate, error)
		Get(tenantId, id string) (models.AlertWebhookMappingTemplate, bool, error)
		Create(item models.AlertWebhookMappingTemplate) error
		Update(item models.AlertWebhookMappingTemplate) error
		Delete(tenantId, id string) error
		CreateSample(item models.AlertWebhookIngestSample) error
		ListSamples(tenantId, faultCenterId, templateId string, limit int) ([]models.AlertWebhookIngestSample, error)
		TrimSamples(tenantId, faultCenterId, templateId string, keep int) error
		DeleteSamplesByTemplate(tenantId, templateId string) error
	}
)

func newAlertWebhookMappingTemplateInterface(db *gorm.DB, g InterGormDBCli) InterAlertWebhookMappingTemplateRepo {
	return &AlertWebhookMappingTemplateRepo{entryRepo{db: db, g: g}}
}

func (r AlertWebhookMappingTemplateRepo) List(tenantId, query string) ([]models.AlertWebhookMappingTemplate, error) {
	if tenantId == "" {
		return nil, fmt.Errorf("租户ID不能为空")
	}

	var data []models.AlertWebhookMappingTemplate
	db := r.db.Model(&models.AlertWebhookMappingTemplate{}).
		Where("tenant_id = ?", tenantId)
	if query != "" {
		keyword := "%" + query + "%"
		db = db.Where("name LIKE ? OR id LIKE ? OR source_type LIKE ?", keyword, keyword, keyword)
	}
	if err := db.Order("create_at ASC, name ASC").Find(&data).Error; err != nil {
		return nil, err
	}
	return data, nil
}

func (r AlertWebhookMappingTemplateRepo) Get(tenantId, id string) (models.AlertWebhookMappingTemplate, bool, error) {
	var data models.AlertWebhookMappingTemplate
	if tenantId == "" || id == "" {
		return data, false, fmt.Errorf("租户ID和映射模板ID不能为空")
	}

	err := r.db.Model(&models.AlertWebhookMappingTemplate{}).
		Where("tenant_id = ? AND id = ?", tenantId, id).First(&data).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return data, false, nil
		}
		return data, false, err
	}
	return data, true, nil
}

func (r AlertWebhookMappingTemplateRepo) Create(item models.AlertWebhookMappingTemplate) error {
	return r.g.Create(&models.AlertWebhookMappingTemplate{}, item)
}

func (r AlertWebhookMappingTemplateRepo) Update(item models.AlertWebhookMappingTemplate) error {
	config, err := json.Marshal(item.Config)
	if err != nil {
		return fmt.Errorf("映射模板配置序列化失败: %v", err)
	}
	return r.g.Updates(Updates{
		Table: &models.AlertWebhookMappingTemplate{},
		Where: map[string]interface{}{
			"tenant_id = ?": item.TenantId,
			"id = ?":        item.ID,
		},
		Updates: map[string]interface{}{
			"name":        item.Name,
			"description": item.Description,
			"source_type": item.SourceType,
			"configured":  item.Configured,
			"config":      string(config),
			"update_at":   item.UpdateAt,
		},
	})
}

func (r AlertWebhookMappingTemplateRepo) Delete(tenantId, id string) error {
	result := r.db.Where("tenant_id = ? AND id = ?", tenantId, id).
		Delete(&models.AlertWebhookMappingTemplate{})
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected == 0 {
		return fmt.Errorf("映射模板不存在")
	}
	return nil
}

func (r AlertWebhookMappingTemplateRepo) CreateSample(item models.AlertWebhookIngestSample) error {
	// 自增主键回填需要指针，否则 GORM 反射写入会 panic
	return r.db.Create(&item).Error
}

func (r AlertWebhookMappingTemplateRepo) ListSamples(tenantId, faultCenterId, templateId string, limit int) ([]models.AlertWebhookIngestSample, error) {
	if tenantId == "" || templateId == "" {
		return nil, fmt.Errorf("租户ID和映射模板ID不能为空")
	}
	if limit <= 0 {
		limit = 10
	}
	var data []models.AlertWebhookIngestSample
	db := r.db.Model(&models.AlertWebhookIngestSample{}).
		Where("tenant_id = ? AND template_id = ?", tenantId, templateId)
	if faultCenterId != "" {
		db = db.Where("fault_center_id = ?", faultCenterId)
	}
	if err := db.Order("id DESC").Limit(limit).Find(&data).Error; err != nil {
		return nil, err
	}
	return data, nil
}

func (r AlertWebhookMappingTemplateRepo) TrimSamples(tenantId, faultCenterId, templateId string, keep int) error {
	if keep <= 0 {
		keep = 10
	}
	var ids []int64
	db := r.db.Model(&models.AlertWebhookIngestSample{}).
		Where("tenant_id = ? AND fault_center_id = ? AND template_id = ?", tenantId, faultCenterId, templateId).
		Order("id DESC").Offset(keep).Limit(100).Pluck("id", &ids)
	if db.Error != nil {
		return db.Error
	}
	if len(ids) == 0 {
		return nil
	}
	return r.db.Where("id IN ?", ids).Delete(&models.AlertWebhookIngestSample{}).Error
}

func (r AlertWebhookMappingTemplateRepo) DeleteSamplesByTemplate(tenantId, templateId string) error {
	if tenantId == "" || templateId == "" {
		return fmt.Errorf("租户ID和映射模板ID不能为空")
	}
	return r.db.Where("tenant_id = ? AND template_id = ?", tenantId, templateId).
		Delete(&models.AlertWebhookIngestSample{}).Error
}
