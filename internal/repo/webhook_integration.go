package repo

import (
	"errors"
	"fmt"
	"watchAlert/internal/models"

	"gorm.io/gorm"
)

type (
	AlertWebhookIntegrationRepo struct {
		entryRepo
	}

	InterAlertWebhookIntegrationRepo interface {
		List(tenantId, faultCenterId, query string) ([]models.AlertWebhookIntegration, error)
		Get(tenantId, id string) (models.AlertWebhookIntegration, bool, error)
		GetByTokenHash(tokenHash string) (models.AlertWebhookIntegration, bool, error)
		Create(item models.AlertWebhookIntegration) error
		Update(item models.AlertWebhookIntegration) error
		UpdateTokenHash(tenantId, id, tokenHash string, updateAt int64) error
		SetEnabled(tenantId, id string, enabled bool, updateAt int64) error
		CountByMappingTemplate(tenantId, templateId string) (int64, error)
		Delete(tenantId, id string) error
	}
)

func newAlertWebhookIntegrationInterface(db *gorm.DB, g InterGormDBCli) InterAlertWebhookIntegrationRepo {
	return &AlertWebhookIntegrationRepo{entryRepo{db: db, g: g}}
}

func (r AlertWebhookIntegrationRepo) List(tenantId, faultCenterId, query string) ([]models.AlertWebhookIntegration, error) {
	if tenantId == "" {
		return nil, fmt.Errorf("租户ID不能为空")
	}

	var data []models.AlertWebhookIntegration
	db := r.db.Model(&models.AlertWebhookIntegration{}).Where("tenant_id = ?", tenantId)
	if faultCenterId != "" {
		db = db.Where("fault_center_id = ?", faultCenterId)
	}
	if query != "" {
		keyword := "%" + query + "%"
		db = db.Where("name LIKE ? OR id LIKE ?", keyword, keyword)
	}
	if err := db.Order("create_at DESC").Find(&data).Error; err != nil {
		return nil, err
	}
	return data, nil
}

func (r AlertWebhookIntegrationRepo) Get(tenantId, id string) (models.AlertWebhookIntegration, bool, error) {
	var data models.AlertWebhookIntegration
	if tenantId == "" || id == "" {
		return data, false, fmt.Errorf("租户ID和接入ID不能为空")
	}

	err := r.db.Model(&models.AlertWebhookIntegration{}).
		Where("tenant_id = ? AND id = ?", tenantId, id).First(&data).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return data, false, nil
		}
		return data, false, err
	}
	return data, true, nil
}

func (r AlertWebhookIntegrationRepo) GetByTokenHash(tokenHash string) (models.AlertWebhookIntegration, bool, error) {
	var data models.AlertWebhookIntegration
	if tokenHash == "" {
		return data, false, fmt.Errorf("token哈希不能为空")
	}

	err := r.db.Model(&models.AlertWebhookIntegration{}).
		Where("token_hash = ?", tokenHash).First(&data).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return data, false, nil
		}
		return data, false, err
	}
	return data, true, nil
}

func (r AlertWebhookIntegrationRepo) Create(item models.AlertWebhookIntegration) error {
	return r.g.Create(&models.AlertWebhookIntegration{}, item)
}

func (r AlertWebhookIntegrationRepo) Update(item models.AlertWebhookIntegration) error {
	return r.g.Updates(Updates{
		Table: &models.AlertWebhookIntegration{},
		Where: map[string]interface{}{
			"tenant_id = ?": item.TenantId,
			"id = ?":        item.ID,
		},
		Updates: map[string]interface{}{
			"name":                item.Name,
			"source":              item.Source,
			"mapping_template_id": item.MappingTemplateId,
			"fault_center_id":     item.FaultCenterId,
			"default_severity":    item.DefaultSeverity,
			"update_at":           item.UpdateAt,
		},
	})
}

func (r AlertWebhookIntegrationRepo) UpdateTokenHash(tenantId, id, tokenHash string, updateAt int64) error {
	return r.g.Updates(Updates{
		Table: &models.AlertWebhookIntegration{},
		Where: map[string]interface{}{
			"tenant_id = ?": tenantId,
			"id = ?":        id,
		},
		Updates: map[string]interface{}{"token_hash": tokenHash, "update_at": updateAt},
	})
}

func (r AlertWebhookIntegrationRepo) SetEnabled(tenantId, id string, enabled bool, updateAt int64) error {
	return r.g.Updates(Updates{
		Table: &models.AlertWebhookIntegration{},
		Where: map[string]interface{}{
			"tenant_id = ?": tenantId,
			"id = ?":        id,
		},
		Updates: map[string]interface{}{"enabled": enabled, "update_at": updateAt},
	})
}

func (r AlertWebhookIntegrationRepo) CountByMappingTemplate(tenantId, templateId string) (int64, error) {
	if tenantId == "" || templateId == "" {
		return 0, fmt.Errorf("租户ID和映射模板ID不能为空")
	}
	var count int64
	err := r.db.Model(&models.AlertWebhookIntegration{}).
		Where("tenant_id = ? AND mapping_template_id = ?", tenantId, templateId).Count(&count).Error
	return count, err
}

func (r AlertWebhookIntegrationRepo) Delete(tenantId, id string) error {
	_, exists, err := r.Get(tenantId, id)
	if err != nil {
		return err
	}
	if !exists {
		return fmt.Errorf("接入配置不存在")
	}
	return r.db.Where("tenant_id = ? AND id = ?", tenantId, id).
		Delete(&models.AlertWebhookIntegration{}).Error
}
