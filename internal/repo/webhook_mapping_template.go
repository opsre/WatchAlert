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
		GetVisible(tenantId, id string) (models.AlertWebhookMappingTemplate, bool, error)
		GetCustom(tenantId, id string) (models.AlertWebhookMappingTemplate, bool, error)
		Create(item models.AlertWebhookMappingTemplate) error
		Update(item models.AlertWebhookMappingTemplate) error
		Delete(tenantId, id string) error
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
		Where("tenant_id = ? OR built_in = ?", tenantId, true)
	if query != "" {
		keyword := "%" + query + "%"
		db = db.Where("name LIKE ? OR id LIKE ? OR source_type LIKE ?", keyword, keyword, keyword)
	}
	if err := db.Order("built_in DESC, create_at ASC, name ASC").Find(&data).Error; err != nil {
		return nil, err
	}
	return data, nil
}

func (r AlertWebhookMappingTemplateRepo) GetVisible(tenantId, id string) (models.AlertWebhookMappingTemplate, bool, error) {
	var data models.AlertWebhookMappingTemplate
	if tenantId == "" || id == "" {
		return data, false, fmt.Errorf("租户ID和映射模板ID不能为空")
	}

	err := r.db.Model(&models.AlertWebhookMappingTemplate{}).
		Where("id = ? AND (tenant_id = ? OR built_in = ?)", id, tenantId, true).First(&data).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return data, false, nil
		}
		return data, false, err
	}
	return data, true, nil
}

func (r AlertWebhookMappingTemplateRepo) GetCustom(tenantId, id string) (models.AlertWebhookMappingTemplate, bool, error) {
	var data models.AlertWebhookMappingTemplate
	if tenantId == "" || id == "" {
		return data, false, fmt.Errorf("租户ID和映射模板ID不能为空")
	}

	err := r.db.Model(&models.AlertWebhookMappingTemplate{}).
		Where("tenant_id = ? AND id = ? AND built_in = ?", tenantId, id, false).First(&data).Error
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
			"built_in = ?":  false,
		},
		Updates: map[string]interface{}{
			"name":        item.Name,
			"description": item.Description,
			"source_type": item.SourceType,
			"config":      string(config),
			"update_at":   item.UpdateAt,
		},
	})
}

func (r AlertWebhookMappingTemplateRepo) Delete(tenantId, id string) error {
	result := r.db.Where("tenant_id = ? AND id = ? AND built_in = ?", tenantId, id, false).
		Delete(&models.AlertWebhookMappingTemplate{})
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected == 0 {
		return fmt.Errorf("自定义映射模板不存在")
	}
	return nil
}
